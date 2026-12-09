package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"biligo/internal/bili"
	"biligo/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Println("config load fail:", err)
		os.Exit(1)
	}

	if p, err := config.ConfigPath(); err == nil {
		if raw, err := os.ReadFile(p); err == nil {
			fmt.Printf("=== %s ===\n%s\n\n", p, string(raw))
		}
	}

	cookies := map[string]string{}
	for k, v := range cfg.CookiesAll {
		if v != "" {
			cookies[k] = v
		}
	}
	if cfg.CookieSESSDATA != "" {
		cookies["SESSDATA"] = cfg.CookieSESSDATA
	}
	if cfg.CookieBiliJCT != "" {
		cookies["bili_jct"] = cfg.CookieBiliJCT
	}
	if cfg.CookieDedeID != "" {
		cookies["DedeUserID"] = cfg.CookieDedeID
	}
	if cfg.CookieBuvid3 != "" {
		cookies["buvid3"] = cfg.CookieBuvid3
	}

	fmt.Printf("Stored cookies: %d\n", len(cookies))
	if len(cookies) == 0 {
		fmt.Println("!! Config has NO cookies at all -> QR login did not persist")
	}
	for k, v := range cookies {
		fmt.Printf("  %-12s len=%d head=%s\n", k, len(v), head(v, 8))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	if len(cookies) > 0 {
		res, err := bili.SearchVideosWithCookies(ctx, "人工智慧", 1, 30, cookies)
		if err != nil {
			fmt.Println("Search (with cookies) error:", err)
		} else {
			fmt.Printf("Search (with cookies) OK: %d results\n", len(res))
			for i, r := range res {
				if i >= 5 {
					break
				}
				fmt.Printf("  %d. %s | %s | %s\n", i+1, r.Title, r.UPName, r.BVID)
			}
		}
		if info, err := fetchUserInfo(ctx, cookies); err != nil {
			fmt.Println("User info error:", err)
		} else {
			fmt.Printf("User info: %s\n", mustJSON(info))
		}
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel2()
	res2, err := bili.SearchVideosWithCookies(ctx2, "人工智慧", 1, 30, nil)
	if err != nil {
		fmt.Println("Search (no cookies) error:", err)
	} else {
		fmt.Printf("Search (no cookies) OK: %d results\n", len(res2))
		for i, r := range res2 {
			if i >= 3 {
				break
			}
			fmt.Printf("  %d. %s | %s | %s\n", i+1, r.Title, r.UPName, r.BVID)
		}
	}
}

func head(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func fetchUserInfo(ctx context.Context, cookies map[string]string) (map[string]any, error) {
	client := bili.NewClientWithCookies(cookies)
	resp, err := client.R().SetContext(ctx).Get("https://api.bilibili.com/x/web-interface/nav")
	if err != nil {
		return nil, err
	}
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			IsLogin bool   `json:"isLogin"`
			UID     int64  `json:"mid"`
			Uname   string `json:"uname"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body(), &out); err != nil {
		return nil, fmt.Errorf("parse: %v, body[:120]=%s", err, snippet(resp.Body(), 120))
	}
	if out.Code != 0 {
		return nil, fmt.Errorf("api code=%d msg=%s", out.Code, out.Message)
	}
	return map[string]any{"logged_in": out.Data.IsLogin, "uid": out.Data.UID, "uname": out.Data.Uname}, nil
}

func snippet(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
