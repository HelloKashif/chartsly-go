// Draws a bar chart from rows, then saves it as a live chart and sends it new numbers.
//
//	CHARTSLY_API_KEY=cs_… go run ./examples/chart
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/HelloKashif/chartsly-go"
)

func main() {
	ctx := context.Background()
	client := chartsly.NewClient()

	render, err := client.Renders.Create(ctx, &chartsly.RenderRequest{
		Chart: &chartsly.ChartInput{
			Type: "bar", Title: "Signups",
			Columns: []string{"Month", "Signups"},
			Rows:    [][]any{{"Jan", 120}, {"Feb", 180}, {"Mar", 260}},
		},
		Format: "png",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("chart:", render.URL)

	chart, err := client.Charts.Create(ctx, &chartsly.ChartInput{
		Name: "Signups", Type: "line",
		Columns: []string{"Month", "Signups"}, Rows: [][]any{{"Jan", 120}},
	})
	if err != nil {
		log.Fatal(err)
	}
	if _, err := client.Charts.Publish(ctx, chart.ID, ""); err != nil {
		log.Fatal(err)
	}
	chart, err = client.Charts.SetData(ctx, chart.ID, &chartsly.ChartData{Data: "Month,Signups\nJan,120\nFeb,180"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("live chart:", chart.URLs)
}
