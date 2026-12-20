// Draws a starter template with your own title and saves the picture.
//
//	CHARTSLY_API_KEY=cs_… go run ./examples/render
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/HelloKashif/chartsly-go"
)

func main() {
	client := chartsly.NewClient() // reads CHARTSLY_API_KEY
	render, png, err := client.Renders.Download(context.Background(), &chartsly.RenderRequest{
		Template: "open-graph-image",
		Modifications: chartsly.Modifications{
			"title":  map[string]any{"text": "Launch week", "color": "#fde047"},
			"author": "The Chartsly team",
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("og.png", png, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("og.png", render.URL)
}
