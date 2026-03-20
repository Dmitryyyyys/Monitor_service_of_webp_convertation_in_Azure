package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
)

type Stats struct {
	Total     int
	JpgTotal  int
	WebpTotal int
	Matched   int
	Missing   int
}

func main() {
	connStr := os.Getenv("AZURE_STORAGE_CONNECTION_STRING")
	containerName := os.Getenv("AZURE_STORAGE_CONTAINER")
	pollSeconds := 15 * time.Second

	if v := os.Getenv("POLL_SECONDS"); v != "" {
		if d, err := time.ParseDuration(v + "s"); err == nil {
			pollSeconds = d
		}
	}

	if connStr == "" {
		log.Fatal("AZURE_STORAGE_CONNECTION_STRING is required")
	}

	if containerName == "" {
		log.Fatal("AZURE_STORAGE_CONTAINER is required")
	}

	client, err := azblob.NewClientFromConnectionString(connStr, nil)
	if err != nil {
		log.Fatalf("failed to create blob client: %v", err)
	}

	ctx := context.Background()
	started := time.Now()
	initialWebp := -1

	for {
		stats, err := collectStats(ctx, client, containerName)
		if err != nil {
			log.Printf("collect stats error: %v", err)
			time.Sleep(pollSeconds)
			continue
		}

		if initialWebp < 0 {
			initialWebp = stats.WebpTotal
		}

		elapsed := time.Since(started).Seconds()
		if elapsed < 1 {
			elapsed = 1
		}

		createdSinceStart := stats.WebpTotal - initialWebp
		perMinute := float64(createdSinceStart) / elapsed * 60

		fmt.Print("\033[2J\033[H")
		fmt.Printf("Time:                    %s\n", time.Now().Format("2006-01-02 15:04:05"))
		fmt.Printf("Container:               %s\n", containerName)
		fmt.Printf("Polling every:           %s\n", pollSeconds)
		fmt.Println()
		fmt.Printf("Total blobs:             %d\n", stats.Total)
		fmt.Printf("Total JPG/JPEG:          %d\n", stats.JpgTotal)
		fmt.Printf("Total WEBP:              %d\n", stats.WebpTotal)
		fmt.Printf("JPG with WEBP pair:      %d\n", stats.Matched)
		fmt.Printf("JPG without WEBP pair:   %d\n", stats.Missing)
		fmt.Printf("WEBP added since start:  %d\n", createdSinceStart)
		fmt.Printf("WEBP per minute:         %.2f\n", perMinute)
		fmt.Printf("Elapsed:                 %s\n", time.Since(started).Truncate(time.Second))

		time.Sleep(pollSeconds)
	}
}

func collectStats(ctx context.Context, client *azblob.Client, containerName string) (Stats, error) {
	stats := Stats{}
	jpgSet := make(map[string]struct{})
	webpSet := make(map[string]struct{})

	pager := client.NewListBlobsFlatPager(containerName, nil)

	for pager.More() {
		resp, err := pager.NextPage(ctx)
		if err != nil {
			return stats, err
		}

		for _, item := range resp.Segment.BlobItems {
			if item.Name == nil {
				continue
			}

			name := strings.ToLower(*item.Name)
			stats.Total++

			switch {
			case strings.HasSuffix(name, ".webp"):
				stats.WebpTotal++
				webpSet[name] = struct{}{}

			case strings.HasSuffix(name, ".jpg"), strings.HasSuffix(name, ".jpeg"):
				stats.JpgTotal++
				jpgSet[name] = struct{}{}
			}
		}
	}

	for jpg := range jpgSet {
		expected := jpg
		if strings.HasSuffix(jpg, ".jpeg") {
			expected = strings.TrimSuffix(jpg, ".jpeg") + ".webp"
		} else if strings.HasSuffix(jpg, ".jpg") {
			expected = strings.TrimSuffix(jpg, ".jpg") + ".webp"
		}

		if _, ok := webpSet[expected]; ok {
			stats.Matched++
		} else {
			stats.Missing++
		}
	}

	return stats, nil
}
