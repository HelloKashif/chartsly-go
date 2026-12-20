package chartsly

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"net/url"
	"time"
)

// BatchItem is one render of a batch: its own modifications and metadata.
type BatchItem struct {
	Modifications Modifications `json:"modifications,omitempty"`
	Metadata      any           `json:"metadata,omitempty"`
}

// BatchRequest renders one template many times, up to 1,000 items, in the background.
type BatchRequest struct {
	Template   string      `json:"template"`
	Items      []BatchItem `json:"items"`
	Format     string      `json:"format,omitempty"`
	Scale      int         `json:"scale,omitempty"`
	WebhookURL string      `json:"webhook_url,omitempty"`
	Metadata   any         `json:"metadata,omitempty"`
}

// Batch is how far a batch is, and a page of its renders (Next is the cursor of the page after).
type Batch struct {
	ID         string          `json:"id"`
	Status     string          `json:"status"` // running or done
	Template   string          `json:"template,omitempty"`
	Format     string          `json:"format,omitempty"`
	Scale      int             `json:"scale,omitempty"`
	Count      int             `json:"count"`
	Done       int             `json:"done"`
	Failed     int             `json:"failed"`
	Queued     int             `json:"queued"`
	WebhookURL string          `json:"webhook_url,omitempty"`
	Metadata   json.RawMessage `json:"metadata,omitempty"`
	Renders    []Render        `json:"renders,omitempty"`
	Next       string          `json:"next,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
	ExpiresAt  *time.Time      `json:"expires_at,omitempty"`
}

// BatchesService renders a template many times in one request.
type BatchesService struct{ c *Client }

// Create starts a batch. It answers at once; Wait for it, or give a WebhookURL.
func (s *BatchesService) Create(ctx context.Context, req *BatchRequest) (*Batch, error) {
	var b Batch
	if err := s.c.Do(ctx, http.MethodPost, "/v1/batches", nil, req, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// Get reads a batch's progress and the page of its renders after cursor ("" for the first).
func (s *BatchesService) Get(ctx context.Context, id, cursor string) (*Batch, error) {
	q := url.Values{}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var b Batch
	if err := s.c.Do(ctx, http.MethodGet, "/v1/batches/"+esc(id), q, nil, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

// Wait asks for a batch until its last render is done or failed, and returns it.
func (s *BatchesService) Wait(ctx context.Context, id string) (*Batch, error) {
	for {
		b, err := s.Get(ctx, id, "")
		if err != nil {
			return nil, err
		}
		if b.Status == "done" {
			return b, nil
		}
		if err := sleep(ctx, s.c.pollEvery); err != nil {
			return nil, err
		}
	}
}

// Renders walks every render of a batch, in the order its items were given.
func (s *BatchesService) Renders(ctx context.Context, id string) iter.Seq2[Render, error] {
	return func(yield func(Render, error) bool) {
		cursor := ""
		for {
			b, err := s.Get(ctx, id, cursor)
			if err != nil {
				yield(Render{}, err)
				return
			}
			for _, r := range b.Renders {
				if !yield(r, nil) {
					return
				}
			}
			if b.Next == "" {
				return
			}
			cursor = b.Next
		}
	}
}
