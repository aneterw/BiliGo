package main

import (
	"fmt"
	"os"
	"strings"

	"biligo/internal/config"
)

func main() {
	data, err := os.ReadFile(`C:\Users\Aneter-MiniPC\cookies.txt`)
	if err != nil {
		fmt.Println("read fail:", err)
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Println("config load fail:", err)
		os.Exit(1)
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		// Cookie Editor (Chrome) prefixes HttpOnly cookie lines with "#HttpOnly_"
		// and the domain may be a subdomain like "search.bilibili.com".
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#HttpOnly_") {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		} else if strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 7 {
			parts = strings.Fields(line)
			if len(parts) < 7 {
				continue
			}
		}
		// Keep any *.bilibili.com domain cookie (main + subdomains)
		if !strings.Contains(parts[0], "bilibili.com") {
			continue
		}
		name := parts[5]
		value := strings.Trim(strings.TrimSpace(parts[6]), `"`)
		if cfg.CookiesAll == nil {
			cfg.CookiesAll = map[string]string{}
		}
		cfg.CookiesAll[name] = value
		switch name {
		case "SESSDATA":
			cfg.CookieSESSDATA = value
		case "bili_jct":
			cfg.CookieBiliJCT = value
		case "DedeUserID":
			cfg.CookieDedeID = value
		case "buvid3":
			cfg.CookieBuvid3 = value
		}
	}

	if err := cfg.Save(); err != nil {
		fmt.Println("save fail:", err)
		os.Exit(1)
	}
	fmt.Printf("Imported: SESSDATA(%d) bili_jct(%d) DedeUserID(%s) buvid3(%d)\n",
		len(cfg.CookieSESSDATA), len(cfg.CookieBiliJCT), cfg.CookieDedeID, len(cfg.CookieBuvid3))
}
