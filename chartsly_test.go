package chartsly_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HelloKashif/chartsly-go"
)

// server answers each request with handle, and gives a client pointed at it.
func server(t *testing.T, handle http.HandlerFunc) *chartsly.Client {
	t.Helper()
	ts := httptest.NewServer(handle)
	t.Cleanup(ts.Close)
	return chartsly.NewClient(chartsly.WithAPIKey("cs_test"), chartsly.WithBaseURL(ts.URL+"/api"), chartsly.WithPollInterval(time.Millisecond))
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestRenderSendsKeyAndBody(t *testing.T) {
	var got map[string]any
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/renders" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if a := r.Header.Get("Authorization"); a != "Bearer cs_test" {
			t.Errorf("authorization %q", a)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		reply(w, 201, map[string]any{"id": "rnd_1", "status": "done", "url": "https://x/y.png", "created_at": "2026-12-20T04:11:25.292247Z"})
	})
	r, err := c.Renders.Create(context.Background(), &chartsly.RenderRequest{Template: "open-graph-image", Modifications: chartsly.Modifications{"title": "Hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "rnd_1" || r.URL != "https://x/y.png" || r.CreatedAt.IsZero() {
		t.Fatalf("render %+v", r)
	}
	if got["template"] != "open-graph-image" || got["modifications"].(map[string]any)["title"] != "Hi" {
		t.Fatalf("body %v", got)
	}
	if _, has := got["wait"]; has {
		t.Fatalf("wait is left to the API's default: %v", got)
	}
}

func TestRenderWaitsForAQueuedRender(t *testing.T) {
	var polls atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST":
			reply(w, 202, map[string]any{"id": "rnd_2", "status": "queued"})
		case polls.Add(1) < 3:
			reply(w, 200, map[string]any{"id": "rnd_2", "status": "rendering"})
		default:
			reply(w, 200, map[string]any{"id": "rnd_2", "status": "done", "url": "https://x/2.png"})
		}
	})
	r, err := c.Renders.Create(context.Background(), &chartsly.RenderRequest{Template: "t"})
	if err != nil || r.URL != "https://x/2.png" || polls.Load() != 3 {
		t.Fatalf("render %+v, err %v, polls %d", r, err, polls.Load())
	}
}

func TestNoWaitSendsWaitFalseAndAnswersAtOnce(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b["wait"] != false {
			t.Errorf("wait %v", b["wait"])
		}
		reply(w, 202, map[string]any{"id": "rnd_3", "status": "queued"})
	})
	r, err := c.Renders.Create(context.Background(), &chartsly.RenderRequest{Template: "t", NoWait: true})
	if err != nil || r.Status != "queued" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestAFailedRenderRidesOnTheError(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, 422, map[string]any{"id": "rnd_4", "status": "failed", "error": map[string]any{"code": "invalid_spec", "message": "no", "layer": "title", "doc_url": "https://chartsly.com/docs/errors#invalid_spec"}})
	})
	_, err := c.Renders.Create(context.Background(), &chartsly.RenderRequest{Template: "t"})
	var e *chartsly.Error
	if !errors.As(err, &e) || e.Status != 422 || e.Code != "invalid_spec" || e.Layer != "title" || e.Render == nil || e.Render.ID != "rnd_4" {
		t.Fatalf("error %#v", err)
	}
}

func TestRetriesA503AfterRetryAfter(t *testing.T) {
	var n atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			reply(w, 503, map[string]any{"error": map[string]any{"code": "busy", "message": "busy"}})
			return
		}
		reply(w, 200, map[string]any{"id": "acc_1", "name": "Acme", "renders": 12})
	})
	a, err := c.Account.Get(context.Background())
	if err != nil || a.Name != "Acme" || n.Load() != 2 {
		t.Fatalf("%+v %v %d", a, err, n.Load())
	}
}

func TestAllWalksEveryPage(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "card" {
			t.Errorf("q %q", r.URL.Query().Get("q"))
		}
		if r.URL.Query().Get("cursor") == "" {
			reply(w, 200, map[string]any{"data": []any{map[string]any{"id": "1"}, map[string]any{"id": "2"}}, "next": "c2"})
			return
		}
		reply(w, 200, map[string]any{"data": []any{map[string]any{"id": "3"}}})
	})
	var ids []string
	for tpl, err := range c.Templates.All(context.Background(), &chartsly.ListParams{Q: "card"}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tpl.ID)
	}
	if len(ids) != 3 || ids[2] != "3" {
		t.Fatalf("ids %v", ids)
	}
}

func TestBatchWaitsAndWalksItsRenders(t *testing.T) {
	var gets atomic.Int32
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var b chartsly.BatchRequest
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b.Template != "tpl_1" || len(b.Items) != 2 {
				t.Errorf("batch %+v", b)
			}
			reply(w, 202, map[string]any{"id": "bat_1", "status": "running", "count": 2, "queued": 2})
			return
		}
		if r.URL.Query().Get("cursor") == "p2" {
			reply(w, 200, map[string]any{"id": "bat_1", "status": "done", "renders": []any{map[string]any{"id": "r2", "status": "done"}}})
			return
		}
		status := "running"
		if gets.Add(1) > 1 {
			status = "done"
		}
		reply(w, 200, map[string]any{"id": "bat_1", "status": status, "count": 2, "done": 2, "renders": []any{map[string]any{"id": "r1", "status": "done"}}, "next": "p2"})
	})
	ctx := context.Background()
	b, err := c.Batches.Create(ctx, &chartsly.BatchRequest{Template: "tpl_1", Items: []chartsly.BatchItem{{Modifications: chartsly.Modifications{"title": "A"}}, {Modifications: chartsly.Modifications{"title": "B"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if b, err = c.Batches.Wait(ctx, b.ID); err != nil || b.Done != 2 {
		t.Fatalf("%+v %v", b, err)
	}
	var ids []string
	for r, err := range c.Batches.Renders(ctx, "bat_1") {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	if len(ids) != 2 || ids[1] != "r2" {
		t.Fatalf("ids %v", ids)
	}
}

func TestChartOptionsSitBesideItsFields(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b["type"] != "bar" || b["stacked"] != true || len(b["rows"].([]any)) != 2 {
			t.Errorf("body %v", b)
		}
		reply(w, 201, map[string]any{"id": "cht_1", "name": "Signups", "type": "bar", "stacked": true})
	})
	ch, err := c.Charts.Create(context.Background(), &chartsly.ChartInput{
		Name: "Signups", Type: "bar", Columns: []string{"Month", "Signups"},
		Rows: [][]any{{"Jan", 120}, {"Feb", 180}}, Options: map[string]any{"stacked": true},
	})
	if err != nil || ch.ID != "cht_1" {
		t.Fatalf("%+v %v", ch, err)
	}
	var raw map[string]any
	if json.Unmarshal(ch.Raw, &raw) != nil || raw["stacked"] != true {
		t.Fatalf("raw %s", ch.Raw)
	}
}

func TestNoKeySaysWhereToGetOne(t *testing.T) {
	t.Setenv("CHARTSLY_API_KEY", "")
	_, err := chartsly.NewClient().Account.Get(context.Background())
	var e *chartsly.Error
	if !errors.As(err, &e) || e.Code != "unauthenticated" {
		t.Fatalf("%v", err)
	}
}

func TestReadsTheKeyAndAddressFromTheEnvironment(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cs_env" || r.URL.Path != "/v1/account" {
			t.Errorf("%s %s", r.Header.Get("Authorization"), r.URL.Path)
		}
		reply(w, 200, map[string]any{"name": "Env"})
	}))
	defer ts.Close()
	t.Setenv("CHARTSLY_API_KEY", "cs_env")
	t.Setenv("CHARTSLY_API_URL", ts.URL+"/")
	if a, err := chartsly.NewClient().Account.Get(context.Background()); err != nil || a.Name != "Env" {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestCollectionReadsItsTemplates(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, 201, map[string]any{"id": "col_1", "name": "Launch", "page_size": nil, "layers": []any{},
			"templates": []any{map[string]any{"id": "tpl_1", "name": "OG", "width": 1200, "height": 630}}})
	})
	col, err := c.Collections.Create(context.Background(), &chartsly.CollectionInput{Name: "Launch", Templates: []string{"tpl_1"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Templates) != 1 || col.Templates[0].ID != "tpl_1" || col.Templates[0].Width != 1200 {
		t.Fatalf("collection %+v", col)
	}
}
