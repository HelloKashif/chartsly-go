package chartsly

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"net/url"
	"time"
)

// Modifications change a template's layers by name: a bare value sets the layer's main property
// ("title": "Hi"), a map sets several ("title": map[string]any{"text": "Hi", "color": "#fde047"}),
// and nil clears one. See https://chartsly.com/docs/api/layers.
type Modifications map[string]any

// RenderRequest draws a template, a saved chart or an inline chart. Send one of Template, Chart
// and Collection.
type RenderRequest struct {
	// Template is the ID of a template or a saved chart, or a starter's slug such as "open-graph-image".
	Template string `json:"template,omitempty"`
	// Version renders a saved version of Template, from 1.
	Version int `json:"version,omitempty"`
	// Chart is an inline chart: its type, columns, rows and any chart option.
	Chart *ChartInput `json:"chart,omitempty"`
	// Collection renders each template of a collection with the same modifications, in the background.
	Collection    string        `json:"collection,omitempty"`
	Modifications Modifications `json:"modifications,omitempty"`
	// Format: png, jpeg, webp, svg, pdf, gif, mp4, avif, webp_anim or apng. Default: the template's own.
	Format string `json:"format,omitempty"`
	// Scale is pixels of the image for each pixel of the template, 1 to 4.
	Scale int `json:"scale,omitempty"`
	// FPS is frames a second of a moving picture, 1 to 60.
	FPS int `json:"fps,omitempty"`
	// Width and Height size an inline chart; a template has its own size.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// NoWait answers at once with a queued render instead of waiting for the picture.
	NoWait bool `json:"-"`
	// WebhookURL is an https URL told when the render is done or failed.
	WebhookURL string `json:"webhook_url,omitempty"`
	// Metadata is any JSON of yours, kept on the render.
	Metadata any `json:"metadata,omitempty"`
	// Data holds values for the template's formulas, by name.
	Data map[string]any `json:"data,omitempty"`
}

func (r *RenderRequest) MarshalJSON() ([]byte, error) {
	type plain RenderRequest
	body := struct {
		*plain
		Wait *bool `json:"wait,omitempty"`
	}{plain: (*plain)(r)}
	if r.NoWait {
		f := false
		body.Wait = &f
	}
	return json.Marshal(body)
}

// Render is one picture: queued, rendering, done or failed. URL is the finished file.
type Render struct {
	ID            string          `json:"id"`
	Status        string          `json:"status"`
	URL           string          `json:"url,omitempty"`
	PosterURL     string          `json:"poster_url,omitempty"`
	Template      string          `json:"template,omitempty"`
	Version       int             `json:"version,omitempty"`
	Collection    string          `json:"collection,omitempty"`
	Batch         string          `json:"batch,omitempty"`
	Format        string          `json:"format,omitempty"`
	Width         int             `json:"width,omitempty"`
	Height        int             `json:"height,omitempty"`
	Scale         int             `json:"scale,omitempty"`
	Source        string          `json:"source,omitempty"`
	Alt           string          `json:"alt,omitempty"`
	Modifications json.RawMessage `json:"modifications,omitempty"`
	Metadata      json.RawMessage `json:"metadata,omitempty"`
	// Renders are the renders of a collection's templates.
	Renders    json.RawMessage `json:"renders,omitempty"`
	Error      *Error          `json:"error,omitempty"`
	DurationMS int             `json:"duration_ms,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
	ExpiresAt  *time.Time      `json:"expires_at,omitempty"`
}

// Finished says whether the render is done or failed.
func (r *Render) Finished() bool { return r.Status == "done" || r.Status == "failed" }

// RendersService draws pictures and reads them back.
type RendersService struct{ c *Client }

// Create draws a picture and returns it finished, unless req.NoWait is set. A render the API
// answers before it is done (a collection, or a long animation) is waited for with Wait.
func (s *RendersService) Create(ctx context.Context, req *RenderRequest) (*Render, error) {
	var r Render
	if err := s.c.Do(ctx, http.MethodPost, "/v1/renders", nil, req, &r); err != nil {
		return nil, err
	}
	if req.NoWait || r.Finished() {
		return &r, nil
	}
	return s.Wait(ctx, r.ID)
}

// Get reads one render.
func (s *RendersService) Get(ctx context.Context, id string) (*Render, error) {
	var r Render
	if err := s.c.Do(ctx, http.MethodGet, "/v1/renders/"+esc(id), nil, nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Wait asks for a render until it is done, and returns it. A failed render is an *Error whose
// Render is the render. Bound the wait with ctx.
func (s *RendersService) Wait(ctx context.Context, id string) (*Render, error) {
	for {
		r, err := s.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if r.Status == "failed" {
			e := &Error{Status: 422, Code: "render_failed", Message: "The render failed.", Render: r}
			if r.Error != nil {
				e.Code, e.Message, e.Param, e.Layer, e.DocURL = r.Error.Code, r.Error.Message, r.Error.Param, r.Error.Layer, r.Error.DocURL
			}
			return nil, e
		}
		if r.Status == "done" {
			return r, nil
		}
		if err := sleep(ctx, s.c.pollEvery); err != nil {
			return nil, err
		}
	}
}

// RenderListParams narrows a list of renders.
type RenderListParams struct {
	// Status: queued, rendering, done or failed.
	Status string
	// Template keeps the renders of one template, image or chart.
	Template string
	Cursor   string
}

func (p *RenderListParams) values() url.Values {
	v := url.Values{}
	if p == nil {
		return v
	}
	for k, x := range map[string]string{"status": p.Status, "template": p.Template, "cursor": p.Cursor} {
		if x != "" {
			v.Set(k, x)
		}
	}
	return v
}

// List reads one page of renders, newest first.
func (s *RendersService) List(ctx context.Context, p *RenderListParams) (*Page[Render], error) {
	var page Page[Render]
	if err := s.c.Do(ctx, http.MethodGet, "/v1/renders", p.values(), nil, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

// All walks every render, page after page.
func (s *RendersService) All(ctx context.Context, p *RenderListParams) iter.Seq2[Render, error] {
	return func(yield func(Render, error) bool) { all(ctx, s.c, "/v1/renders", p.values(), yield) }
}

// Download draws a picture and reads its bytes.
func (s *RendersService) Download(ctx context.Context, req *RenderRequest) (*Render, []byte, error) {
	r, err := s.Create(ctx, &RenderRequest{
		Template: req.Template, Version: req.Version, Chart: req.Chart, Modifications: req.Modifications,
		Format: req.Format, Scale: req.Scale, FPS: req.FPS, Width: req.Width, Height: req.Height,
		WebhookURL: req.WebhookURL, Metadata: req.Metadata, Data: req.Data,
	})
	if err != nil {
		return nil, nil, err
	}
	b, err := s.c.Download(ctx, r.URL)
	return r, b, err
}
