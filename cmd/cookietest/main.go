package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"biligo/internal/bili"
)

func main() {
	data, err := os.ReadFile(`C:\Users\Aneter-MiniPC\cookies.txt`)
	if err != nil {
		fmt.Println("read fail:", err)
		return
	}

	cookies := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 7 {
			continue
		}
		cookies[parts[5]] = parts[6]
	}
	fmt.Println("Cookies loaded:", len(cookies), "| SESSDATA len:", len(cookies["SESSDATA"]), "| bili_jct len:", len(cookies["bili_jct"]))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	results, err := bili.SearchVideosWithCookies(ctx, "人工智能", 1, 30, cookies)
	if err != nil {
		fmt.Println("Search error:", err)
		return
	}
	fmt.Printf("Search OK: %d results\n", len(results))
	for i, r := range results {
		if i >= 5 {
			break
		}
		fmt.Printf("  %d. %s | %s | %s\n", i+1, r.BVID, r.Title, r.UPName)
	}
}
