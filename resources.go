package chartsly

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"time"
)

// Account is the team the key works for, and this month's renders.
type Account struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Month    string          `json:"month,omitempty"`
	Renders  int             `json:"renders"`
	ResetsOn string          `json:"resets_on,omitempty"`
	Limits   json.RawMessage `json:"limits,omitempty"`
}

// AccountService reads the key's team.
type AccountService struct{ c *Client }

// Get reads the key's team and its renders this month.
func (s *AccountService) Get(ctx context.Context) (*Account, error) {
	var a Account
	if err := s.c.Do(ctx, http.MethodGet, "/v1/account", nil, nil, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// Template is a design whose named layers a render changes.
type Template struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Width      int             `json:"width"`
	Height     int             `json:"height"`
	Background string          `json:"background,omitempty"`
	Format     string          `json:"format,omitempty"`
	LengthMS   int             `json:"length_ms,omitempty"`
	Loop       string          `json:"loop,omitempty"`
	Slides     int             `json:"slides,omitempty"`
	Layers     []TemplateLayer `json:"layers,omitempty"`
	Sizes      json.RawMessage `json:"sizes,omitempty"`
	Versions   json.RawMessage `json:"versions,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	EditedAt   *time.Time      `json:"edited_at,omitempty"`
}

// TemplateLayer is a layer a render may change, and the properties it takes.
type TemplateLayer struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Properties []any  `json:"properties,omitempty"`
}

// TemplateInput makes or changes a template. Zero fields are left out.
type TemplateInput struct {
	Name       string `json:"name,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	Background string `json:"background,omitempty"`
	Format     string `json:"format,omitempty"`
	LengthMS   int    `json:"length_ms,omitempty"`
	Loop       string `json:"loop,omitempty"`
}

// TemplatesService lists and changes the team's templates.
type TemplatesService struct{ c *Client }

// List reads one page of templates.
func (s *TemplatesService) List(ctx context.Context, p *ListParams) (*Page[Template], error) {
	return call[Page[Template]](ctx, s.c, http.MethodGet, "/v1/templates", p.values(), nil)
}

// All walks every template.
func (s *TemplatesService) All(ctx context.Context, p *ListParams) iter.Seq2[Template, error] {
	return func(yield func(Template, error) bool) { all(ctx, s.c, "/v1/templates", p.values(), yield) }
}

// Get reads one template, with its layers.
func (s *TemplatesService) Get(ctx context.Context, id string) (*Template, error) {
	return call[Template](ctx, s.c, http.MethodGet, "/v1/templates/"+esc(id), nil, nil)
}

// Create makes an empty template.
func (s *TemplatesService) Create(ctx context.Context, in *TemplateInput) (*Template, error) {
	return call[Template](ctx, s.c, http.MethodPost, "/v1/templates", nil, in)
}

// Update changes a template's settings.
func (s *TemplatesService) Update(ctx context.Context, id string, in *TemplateInput) (*Template, error) {
	return call[Template](ctx, s.c, http.MethodPatch, "/v1/templates/"+esc(id), nil, in)
}

// Duplicate copies a template.
func (s *TemplatesService) Duplicate(ctx context.Context, id string) (*Template, error) {
	return call[Template](ctx, s.c, http.MethodPost, "/v1/templates/"+esc(id)+"/duplicate", nil, nil)
}

// Delete deletes a template.
func (s *TemplatesService) Delete(ctx context.Context, id string) error {
	return s.c.Do(ctx, http.MethodDelete, "/v1/templates/"+esc(id), nil, nil, nil)
}

// ChartInput is a chart: its type, columns and rows, and any other chart option in Options
// (https://chartsly.com/docs/api/chart-options), such as "stacked" or "palette".
type ChartInput struct {
	Name    string   `json:"name,omitempty"`
	Type    string   `json:"type,omitempty"`
	Title   string   `json:"title,omitempty"`
	Columns []string `json:"columns,omitempty"`
	Rows    [][]any  `json:"rows,omitempty"`
	Width   int      `json:"width,omitempty"`
	Height  int      `json:"height,omitempty"`
	// Options are the chart's other options by their API names.
	Options map[string]any `json:"-"`
}

func (c *ChartInput) MarshalJSON() ([]byte, error) {
	type plain ChartInput
	base, err := json.Marshal((*plain)(c))
	if err != nil || len(c.Options) == 0 {
		return base, err
	}
	merged := map[string]any{}
	for k, v := range c.Options {
		merged[k] = v
	}
	var fields map[string]any
	if err := json.Unmarshal(base, &fields); err != nil {
		return nil, err
	}
	for k, v := range fields {
		merged[k] = v
	}
	return json.Marshal(merged)
}

// Chart is a saved chart. Every option the API answers is in Raw.
type Chart struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	Title       string            `json:"title,omitempty"`
	Status      string            `json:"status,omitempty"`
	Width       int               `json:"width,omitempty"`
	Height      int               `json:"height,omitempty"`
	Columns     []string          `json:"columns,omitempty"`
	Rows        json.RawMessage   `json:"rows,omitempty"`
	URLs        map[string]string `json:"urls,omitempty"`
	PublishedAt *time.Time        `json:"published_at,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	EditedAt    *time.Time        `json:"edited_at,omitempty"`
	Raw         json.RawMessage   `json:"-"`
}

func (c *Chart) UnmarshalJSON(b []byte) error {
	type plain Chart
	if err := json.Unmarshal(b, (*plain)(c)); err != nil {
		return err
	}
	c.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// ChartData replaces a chart's data: CSV text in Data, or Columns and Rows.
type ChartData struct {
	Data    string   `json:"data,omitempty"`
	Header  *bool    `json:"header,omitempty"`
	Columns []string `json:"columns,omitempty"`
	Rows    [][]any  `json:"rows,omitempty"`
}

// ChartsService lists, changes and publishes the team's saved charts.
type ChartsService struct{ c *Client }

// List reads one page of charts.
func (s *ChartsService) List(ctx context.Context, p *ListParams) (*Page[Chart], error) {
	return call[Page[Chart]](ctx, s.c, http.MethodGet, "/v1/charts", p.values(), nil)
}

// All walks every chart.
func (s *ChartsService) All(ctx context.Context, p *ListParams) iter.Seq2[Chart, error] {
	return func(yield func(Chart, error) bool) { all(ctx, s.c, "/v1/charts", p.values(), yield) }
}

// Get reads one chart.
func (s *ChartsService) Get(ctx context.Context, id string) (*Chart, error) {
	return call[Chart](ctx, s.c, http.MethodGet, "/v1/charts/"+esc(id), nil, nil)
}

// Create saves a chart.
func (s *ChartsService) Create(ctx context.Context, in *ChartInput) (*Chart, error) {
	return call[Chart](ctx, s.c, http.MethodPost, "/v1/charts", nil, in)
}

// Update changes a chart's options.
func (s *ChartsService) Update(ctx context.Context, id string, in *ChartInput) (*Chart, error) {
	return call[Chart](ctx, s.c, http.MethodPatch, "/v1/charts/"+esc(id), nil, in)
}

// SetData replaces a chart's data; a published chart shows it at once.
func (s *ChartsService) SetData(ctx context.Context, id string, data *ChartData) (*Chart, error) {
	return call[Chart](ctx, s.c, http.MethodPut, "/v1/charts/"+esc(id)+"/data", nil, data)
}

// Duplicate copies a chart.
func (s *ChartsService) Duplicate(ctx context.Context, id string) (*Chart, error) {
	return call[Chart](ctx, s.c, http.MethodPost, "/v1/charts/"+esc(id)+"/duplicate", nil, nil)
}

// Publish makes a chart a live embed, at slug when given.
func (s *ChartsService) Publish(ctx context.Context, id, slug string) (*Chart, error) {
	body := map[string]string{}
	if slug != "" {
		body["slug"] = slug
	}
	return call[Chart](ctx, s.c, http.MethodPost, "/v1/charts/"+esc(id)+"/publish", nil, body)
}

// Unpublish takes a chart's embed down.
func (s *ChartsService) Unpublish(ctx context.Context, id string) (*Chart, error) {
	return call[Chart](ctx, s.c, http.MethodDelete, "/v1/charts/"+esc(id)+"/publish", nil, nil)
}

// Delete deletes a chart.
func (s *ChartsService) Delete(ctx context.Context, id string) error {
	return s.c.Do(ctx, http.MethodDelete, "/v1/charts/"+esc(id), nil, nil, nil)
}

// Collection is a set of templates rendered together with the same modifications.
type Collection struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Templates []CollectionTemplate `json:"templates"`
	Output    string               `json:"output,omitempty"` // images or pdf
	PageSize  string               `json:"page_size,omitempty"`
	Layers    json.RawMessage      `json:"layers,omitempty"`
	CreatedAt time.Time            `json:"created_at"`
	EditedAt  *time.Time           `json:"edited_at,omitempty"`
}

// CollectionTemplate is one template of a collection, in the order its renders are listed.
type CollectionTemplate struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// CollectionInput makes or changes a collection.
type CollectionInput struct {
	Name      string   `json:"name,omitempty"`
	Templates []string `json:"templates,omitempty"`
	Output    string   `json:"output,omitempty"`
	PageSize  string   `json:"page_size,omitempty"`
}

// CollectionsService lists and changes collections. Render one with RenderRequest.Collection.
type CollectionsService struct{ c *Client }

// List reads one page of collections.
func (s *CollectionsService) List(ctx context.Context, p *ListParams) (*Page[Collection], error) {
	return call[Page[Collection]](ctx, s.c, http.MethodGet, "/v1/collections", p.values(), nil)
}

// All walks every collection.
func (s *CollectionsService) All(ctx context.Context, p *ListParams) iter.Seq2[Collection, error] {
	return func(yield func(Collection, error) bool) { all(ctx, s.c, "/v1/collections", p.values(), yield) }
}

// Get reads one collection.
func (s *CollectionsService) Get(ctx context.Context, id string) (*Collection, error) {
	return call[Collection](ctx, s.c, http.MethodGet, "/v1/collections/"+esc(id), nil, nil)
}

// Create makes a collection.
func (s *CollectionsService) Create(ctx context.Context, in *CollectionInput) (*Collection, error) {
	return call[Collection](ctx, s.c, http.MethodPost, "/v1/collections", nil, in)
}

// Update changes a collection.
func (s *CollectionsService) Update(ctx context.Context, id string, in *CollectionInput) (*Collection, error) {
	return call[Collection](ctx, s.c, http.MethodPatch, "/v1/collections/"+esc(id), nil, in)
}

// Delete deletes a collection.
func (s *CollectionsService) Delete(ctx context.Context, id string) error {
	return s.c.Do(ctx, http.MethodDelete, "/v1/collections/"+esc(id), nil, nil, nil)
}
