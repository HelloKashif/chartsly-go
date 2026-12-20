# chartsly-go

Charts and on-brand images from your data, in one call. The official [Chartsly](https://chartsly.com) client for Go 1.23+. Free, with 10,000 renders a month.

```sh
go get github.com/HelloKashif/chartsly-go
```

## Make an image

```go
import "github.com/HelloKashif/chartsly-go"

client := chartsly.NewClient() // reads CHARTSLY_API_KEY

render, err := client.Renders.Create(ctx, &chartsly.RenderRequest{
	Template: "open-graph-image", // a starter, or one of your templates
	Modifications: chartsly.Modifications{
		"title":  map[string]any{"text": "Launch week", "color": "#fde047"},
		"author": "The Chartsly team",
	},
})
fmt.Println(render.URL) // the finished PNG
```

Get a key at [chartsly.com/app/keys](https://chartsly.com/app/keys). `Renders.Download` gives the bytes too.

`Create` returns the render once its picture is ready. Set `NoWait: true` to get it back queued at once, then `Renders.Wait(ctx, id)` when you need it.

## Make a chart

```go
render, err := client.Renders.Create(ctx, &chartsly.RenderRequest{
	Chart: &chartsly.ChartInput{
		Type: "bar", Title: "Signups",
		Columns: []string{"Month", "Signups"},
		Rows:    [][]any{{"Jan", 120}, {"Feb", 180}, {"Mar", 260}},
		Options: map[string]any{"palette": []string{"#2563eb"}}, // any chart option
	},
})
```

Save a chart, publish it as a live embed, then send it new numbers:

```go
chart, _ := client.Charts.Create(ctx, &chartsly.ChartInput{Name: "Signups", Type: "line", Columns: []string{"Month", "Signups"}, Rows: [][]any{{"Jan", 120}}})
client.Charts.Publish(ctx, chart.ID, "")
client.Charts.SetData(ctx, chart.ID, &chartsly.ChartData{Data: "Month,Signups\nJan,120\nFeb,180"})
```

## Many images at once

```go
batch, _ := client.Batches.Create(ctx, &chartsly.BatchRequest{
	Template: "tpl_…",
	Items: []chartsly.BatchItem{
		{Modifications: chartsly.Modifications{"title": "Welcome, Ada"}},
		{Modifications: chartsly.Modifications{"title": "Welcome, Grace"}},
	},
})
batch, _ = client.Batches.Wait(ctx, batch.ID)
for render, err := range client.Batches.Renders(ctx, batch.ID) { /* render.URL */ }
```

## What it covers

`Account`, `Renders`, `Batches`, `Templates`, `Charts` and `Collections`. Each list has `List` for one page and `All` for every item (a Go 1.23 iterator). For a route without a helper, `client.Do(ctx, "GET", "/v1/…", query, body, &out)`.

A refusal is a `*chartsly.Error` with `Status`, `Code`, `Param`, `Layer` and `DocURL`; a failed render is on its `Render`. A 429 or 503 is tried again after its `Retry-After`. `WithAPIKey`, `WithBaseURL`, `WithHTTPClient`, `WithMaxRetries` and `WithPollInterval` change the defaults.

Runnable programs are in [`examples/`](examples). Docs: [chartsly.com/docs/sdks](https://chartsly.com/docs/sdks) · JavaScript: [`chartsly`](https://github.com/HelloKashif/chartsly-js) · Python: [`chartsly`](https://github.com/HelloKashif/chartsly-python) · Command line: [`@chartsly/cli`](https://github.com/HelloKashif/chartsly-cli)

MIT licensed.
