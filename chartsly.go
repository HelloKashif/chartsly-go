// Package chartsly is the official Go client for the Chartsly API: charts and on-brand images
// from your data, in one call.
//
//	client := chartsly.NewClient() // reads CHARTSLY_API_KEY
//	render, err := client.Renders.Create(ctx, &chartsly.RenderRequest{
//		Template:      "open-graph-image",
//		Modifications: chartsly.Modifications{"title": "Launch week"},
//	})
//
// Get a key at https://chartsly.com/app/keys. Docs: https://chartsly.com/docs/sdks.
package chartsly

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Version is this module's version, sent in the User-Agent header.
const Version = "0.1.0"

// DefaultBaseURL is where the API is unless CHARTSLY_API_URL or WithBaseURL says otherwise.
const DefaultBaseURL = "https://chartsly.com/api"

// Client calls the Chartsly API. Make one with NewClient and share it: it is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	http       *http.Client
	maxRetries int
	pollEvery  time.Duration

	Account     *AccountService
	Renders     *RendersService
	Batches     *BatchesService
	Templates   *TemplatesService
	Charts      *ChartsService
	Collections *CollectionsService
}

// Option changes a Client made by NewClient.
type Option func(*Client)

// WithAPIKey sets the API key (cs_…). Without it the client reads CHARTSLY_API_KEY.
func WithAPIKey(key string) Option { return func(c *Client) { c.apiKey = key } }

// WithBaseURL points the client at another address, such as a test server.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") } }

// WithHTTPClient replaces the http.Client, for a proxy or a timeout of your own.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithMaxRetries sets how often a 429 or 503 is tried again after its Retry-After. Default 2.
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithPollInterval sets how often a wait for a render or a batch asks again. Default 1s.
func WithPollInterval(d time.Duration) Option { return func(c *Client) { c.pollEvery = d } }

// NewClient makes a client. With no options it reads CHARTSLY_API_KEY and CHARTSLY_API_URL.
func NewClient(opts ...Option) *Client {
	c := &Client{
		apiKey:     os.Getenv("CHARTSLY_API_KEY"),
		baseURL:    DefaultBaseURL,
		http:       &http.Client{Timeout: 120 * time.Second}, // a render waits for its picture
		maxRetries: 2,
		pollEvery:  time.Second,
	}
	if u := os.Getenv("CHARTSLY_API_URL"); u != "" {
		c.baseURL = strings.TrimRight(u, "/")
	}
	for _, o := range opts {
		o(c)
	}
	c.Account = &AccountService{c}
	c.Renders = &RendersService{c}
	c.Batches = &BatchesService{c}
	c.Templates = &TemplatesService{c}
	c.Charts = &ChartsService{c}
	c.Collections = &CollectionsService{c}
	return c
}

// BaseURL is the address the client calls.
func (c *Client) BaseURL() string { return c.baseURL }

// Error is what the API refused: its HTTP status, code, the field or layer it names, and the
// page that explains it. A failed render rides along in Render.
type Error struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
	Param   string `json:"param,omitempty"`
	Layer   string `json:"layer,omitempty"`
	DocURL  string `json:"doc_url,omitempty"`
	// Render is the failed render, when a render is what failed.
	Render *Render `json:"-"`
}

func (e *Error) Error() string {
	where := ""
	if e.Layer != "" {
		where = " (layer " + e.Layer + ")"
	} else if e.Param != "" {
		where = " (" + e.Param + ")"
	}
	return fmt.Sprintf("chartsly: %s%s [%d %s]", e.Message, where, e.Status, e.Code)
}

// Do makes one call to the API and decodes its JSON answer into out (when out is not nil). The
// services are this with the paths filled in; use it for a route without a helper.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	if c.apiKey == "" {
		return &Error{Status: 401, Code: "unauthenticated", Message: "Set CHARTSLY_API_KEY or use WithAPIKey. Make a key at https://chartsly.com/app/keys."}
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 0; ; attempt++ {
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, reader)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "chartsly-go/"+Version)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.http.Do(req)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		if (res.StatusCode == 429 || res.StatusCode == 503) && attempt < c.maxRetries {
			if err := sleep(ctx, retryAfter(res.Header.Get("Retry-After"), attempt)); err != nil {
				return err
			}
			continue
		}
		if res.StatusCode >= 400 {
			return decodeError(res.StatusCode, data)
		}
		if out == nil || res.StatusCode == 204 || len(data) == 0 {
			return nil
		}
		return json.Unmarshal(data, out)
	}
}

func decodeError(status int, data []byte) error {
	e := &Error{Status: status, Code: "unknown"}
	var body struct {
		Error  *Error `json:"error"`
		Status string `json:"status"`
	}
	if json.Unmarshal(data, &body) != nil {
		e.Code, e.Message = "invalid_response", truncate(string(data), 200)
		return e
	}
	if body.Error != nil {
		body.Error.Status = status
		e = body.Error
	}
	if e.Message == "" {
		e.Message = fmt.Sprintf("Chartsly answered %d", status)
	}
	if body.Status == "failed" {
		var r Render
		if json.Unmarshal(data, &r) == nil {
			e.Render = &r
		}
	}
	return e
}

// Download reads a picture's bytes, such as a render's URL.
func (c *Client) Download(ctx context.Context, pictureURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pictureURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		return nil, &Error{Status: res.StatusCode, Code: "download_failed", Message: fmt.Sprintf("The picture could not be read (%d).", res.StatusCode)}
	}
	return io.ReadAll(res.Body)
}

func retryAfter(header string, attempt int) time.Duration {
	if s, err := strconv.ParseFloat(header, 64); err == nil && s >= 0 {
		if s > 30 {
			s = 30
		}
		return time.Duration(s * float64(time.Second))
	}
	return time.Duration(1<<attempt) * time.Second
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func esc(id string) string { return url.PathEscape(id) }

// Page is one page of a list. Next is the cursor of the page after it; empty on the last.
type Page[T any] struct {
	Data []T    `json:"data"`
	Next string `json:"next,omitempty"`
}

// ListParams narrows a list. Cursor is the Next of the page before.
type ListParams struct {
	Q      string
	Cursor string
}

func (p *ListParams) values() url.Values {
	v := url.Values{}
	if p == nil {
		return v
	}
	if p.Q != "" {
		v.Set("q", p.Q)
	}
	if p.Cursor != "" {
		v.Set("cursor", p.Cursor)
	}
	return v
}

// all walks every page of a list, calling yield for each item until it returns false.
func all[T any](ctx context.Context, c *Client, path string, q url.Values, yield func(T, error) bool) {
	if q == nil {
		q = url.Values{}
	}
	for {
		var page Page[T]
		if err := c.Do(ctx, http.MethodGet, path, q, nil, &page); err != nil {
			var zero T
			yield(zero, err)
			return
		}
		for _, item := range page.Data {
			if !yield(item, nil) {
				return
			}
		}
		if page.Next == "" {
			return
		}
		q.Set("cursor", page.Next)
	}
}

// call makes one call and decodes its answer as a T.
func call[T any](ctx context.Context, c *Client, method, path string, query url.Values, body any) (*T, error) {
	var v T
	if err := c.Do(ctx, method, path, query, body, &v); err != nil {
		return nil, err
	}
	return &v, nil
}
