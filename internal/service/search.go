package service

import (
	"context"
	"log"

	"biligo/internal/bili"
	"biligo/internal/config"
	"biligo/internal/storage"
)

type SearchService struct{}

func (SearchService) Search(ctx context.Context, keyword string, page int) (*bili.SearchPage, error) {
	log.Printf("[Search] called: keyword=%q page=%d", keyword, page)
	if page <= 0 {
		page = 1
	}
	cfg, err := config.Load()
	if err != nil {
		log.Printf("[Search] config load error: %v", err)
	}
	cookies := buildCookies(cfg)
	log.Printf("[Search] using %d cookies (sessdata set: %v)", len(cookies), cfg.CookieSESSDATA != "")
	res, err := bili.SearchVideosPaged(ctx, keyword, page, 30, cookies)
	if err != nil {
		log.Printf("[Search] FAILED: %v", err)
		return nil, err
	}
	log.Printf("[Search] OK: %d results, %d/%d pages", len(res.Results), res.Page, res.TotalPages)
	// Remember the keyword for the search-box history dropdown.
	_ = storage.AddKeywordHistory(keyword)
	return res, nil
}

func (SearchService) Ping(ctx context.Context) (string, error) {
	return "pong", nil
}

func (SearchService) BuildID(ctx context.Context) (string, error) {
	return BuildID, nil
}

func (SearchService) SearchUP(ctx context.Context, keyword string, page int) ([]bili.UPInfo, error) {
	if page <= 0 {
		page = 1
	}
	cfg, _ := config.Load()
	cookies := buildCookies(cfg)
	return bili.SearchUPWithCookies(ctx, keyword, page, 40, cookies)
}

func (SearchService) GetUPVideos(ctx context.Context, mid int64, page int) ([]bili.VideoResult, error) {
	if page <= 0 {
		page = 1
	}
	cfg, _ := config.Load()
	cookies := buildCookies(cfg)
	return bili.GetUPVideosWithCookies(ctx, mid, page, 40, cookies)
}

func (SearchService) GetUPVideosPaged(ctx context.Context, mid int64, page int) (*bili.UPVideoPage, error) {
	if page <= 0 {
		page = 1
	}
	cfg, _ := config.Load()
	cookies := buildCookies(cfg)
	return bili.GetUPVideosPaged(ctx, mid, page, 40, cookies)
}

func (SearchService) GetUPInfo(ctx context.Context, mid int64) (*bili.UPInfo, error) {
	cfg, _ := config.Load()
	cookies := buildCookies(cfg)
	return bili.GetUPInfoWithCookies(ctx, mid, cookies)
}

func (SearchService) GetLastResults(ctx context.Context) ([]storage.WatchHistoryItem, error) {
	return storage.GetLastResults()
}

func (SearchService) ClearLastResults(ctx context.Context) error {
	return storage.ClearLastResults()
}

func buildCookies(cfg *config.Config) map[string]string {
	cookies := make(map[string]string)
	// Full cookie set first (buvid4 etc. needed by risk control)
	for k, v := range cfg.CookiesAll {
		if v != "" {
			cookies[k] = v
		}
	}
	// Individual fields override/complete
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
	return cookies
}