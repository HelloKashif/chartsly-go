// Renders one template for every name in a list, in one request, and prints each picture.
//
//	CHARTSLY_API_KEY=cs_… go run ./examples/batch <template-id>
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/HelloKashif/chartsly-go"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: go run ./examples/batch <template-id>")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	client := chartsly.NewClient()

	var items []chartsly.BatchItem
	for _, name := range []string{"Ada", "Grace", "Linus"} {
		items = append(items, chartsly.BatchItem{Modifications: chartsly.Modifications{"title": "Welcome, " + name}, Metadata: name})
	}
	batch, err := client.Batches.Create(ctx, &chartsly.BatchRequest{Template: os.Args[1], Items: items})
	if err != nil {
		log.Fatal(err)
	}
	if batch, err = client.Batches.Wait(ctx, batch.ID); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d done, %d failed\n", batch.Done, batch.Failed)
	for render, err := range client.Batches.Renders(ctx, batch.ID) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(render.Metadata), render.Status, render.URL)
	}
}
