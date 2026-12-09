package service

import (
	"context"
	"strings"
	"sync"

	"biligo/internal/bili"
	"biligo/internal/config"
	"biligo/internal/storage"
)

type SubscriptionService struct{}

func (SubscriptionService) GetSubscriptions(ctx context.Context) ([]storage.Subscription, error) {
	subs, err := storage.GetSubscriptions()
	if err != nil {
		return nil, err
	}
	// Old entries saved a generated fs-face placeholder instead of the real
	// avatar. Refresh those silently so both local and official lists show
	// the actual B站 avatar.
	cfg, _ := config.Load()
	cookies := buildCookies(cfg)
	for i := range subs {
		if subs[i].Face != "" && !strings.Contains(subs[i].Face, "/fs-face/") {
			continue
		}
		info, err := bili.GetUPInfoWithCookies(ctx, subs[i].MID, cookies)
		if err != nil || info.Face == "" {
			continue
		}
		_ = storage.UpdateSubscriptionInfo(subs[i].MID, *info)
		subs[i].Face = info.Face
	}
	return subs, nil
}

func (SubscriptionService) AddSubscription(ctx context.Context, mid int64) error {
	return storage.AddSubscription(mid)
}

func (SubscriptionService) RemoveSubscription(ctx context.Context, mid int64) error {
	return storage.RemoveSubscription(mid)
}

func (SubscriptionService) SyncSubscription(ctx context.Context, mid int64) ([]bili.VideoResult, error) {
	return storage.SyncSubscription(mid)
}

func (SubscriptionService) SyncAllSubscriptions(ctx context.Context) (map[int64][]bili.VideoResult, error) {
	return storage.SyncAllSubscriptions()
}

// GetBiliSubscriptions returns the UPs the logged-in B站 account actually
// follows (the "官方" category), fetched live via the relation API.
func (SubscriptionService) GetBiliSubscriptions(ctx context.Context) ([]bili.UPInfo, error) {
	cfg, _ := config.Load()
	cookies := buildCookies(cfg)
	// B站 caps followings at 50 items per request regardless of ps. Page
	// through until the reported total is reached (bound the loop for safety).
	const pageSize = 50
	list := make([]bili.UPInfo, 0, 64)
	for page := 1; page <= 20; page++ {
		part, total, err := bili.GetBiliFollowingWithCookies(ctx, cookies, page, pageSize)
		if err != nil {
			if len(list) > 0 {
				break
			}
			return nil, err
		}
		if len(part) == 0 {
			break
		}
		list = append(list, part...)
		if len(list) >= total {
			break
		}
	}
	// followings API gives mid/name/face but no follower count. Fill it from
	// the lightweight relation/stat endpoint, with bounded concurrency.
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i := range list {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int) {
			defer wg.Done()
			defer func() { <-sem }()
			if n, err := bili.GetUPFollowerWithCookies(ctx, list[idx].MID, cookies); err == nil {
				list[idx].Follower = n
			}
		}(i)
	}
	wg.Wait()
	return list, nil
}
