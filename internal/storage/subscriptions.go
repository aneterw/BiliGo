package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"biligo/internal/bili"
	"biligo/internal/config"
)

type Subscription struct {
	MID       int64     `json:"mid"`
	Name      string    `json:"name"`
	Face      string    `json:"face"`
	Sign      string    `json:"sign"`
	Follower  int       `json:"follower"`
	Videos    int       `json:"videos"`
	Level     int       `json:"level"`
	Official  string    `json:"official"`
	SubscribedAt time.Time `json:"subscribed_at"`
	LastSync  time.Time `json:"last_sync"`
	NewVideos int       `json:"new_videos"`
}

var (
	subscriptions []Subscription
	subMutex      sync.RWMutex
	subLoaded     bool
)

const subscriptionsFile = "subscriptions.json"

func loadSubscriptions() error {
	subMutex.Lock()
	defer subMutex.Unlock()

	if subLoaded {
		return nil
	}

	path, err := subscriptionsPath()
	if err != nil {
		return err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			subscriptions = nil
			subLoaded = true
			return nil
		}
		return err
	}

	return json.Unmarshal(data, &subscriptions)
}

// saveSubscriptions serializes the in-memory list and writes it to disk.
// The caller MUST hold subMutex (the write lock); it must NOT take RLock
// here, because the RWMutex is not re-entrant (a write-lock holder that
// requests a read lock deadlocks).
func saveSubscriptions() error {
	data, err := json.MarshalIndent(subscriptions, "", "  ")
	if err != nil {
		return err
	}
	path, _ := subscriptionsPath()
	return os.WriteFile(path, data, 0644)
}

func subscriptionsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, "BiliGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(appDir, subscriptionsFile), nil
}

func GetSubscriptions() ([]Subscription, error) {
	if err := loadSubscriptions(); err != nil {
		return nil, err
	}
	subMutex.RLock()
	defer subMutex.RUnlock()
	result := make([]Subscription, len(subscriptions))
	copy(result, subscriptions)
	return result, nil
}

// configCookies builds the full cookie set for B站 API calls that need a
// login session (space APIs are risk-controlled without it).
func configCookies() map[string]string {
	cfg, err := config.Load()
	if err != nil {
		return nil
	}
	cookies := make(map[string]string)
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
	return cookies
}

func AddSubscription(mid int64) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	for _, sub := range subscriptions {
		if sub.MID == mid {
			return nil
		}
	}

	info, err := bili.GetUPInfoWithCookies(context.Background(), mid, configCookies())
	if err != nil {
		return err
	}

	sub := Subscription{
		MID:          mid,
		Name:         info.Name,
		Face:         info.Face,
		Sign:         info.Sign,
		Follower:     info.Follower,
		Videos:       info.Videos,
		Level:        info.Level,
		Official:     info.Official.Title,
		SubscribedAt: time.Now(),
	}
	subscriptions = append(subscriptions, sub)
	return saveSubscriptions()
}

func RemoveSubscription(mid int64) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	for i, sub := range subscriptions {
		if sub.MID == mid {
			subscriptions = append(subscriptions[:i], subscriptions[i+1:]...)
			break
		}
	}
	return saveSubscriptions()
}

func UpdateSubscriptionInfo(mid int64, info bili.UPInfo) error {
	if err := loadSubscriptions(); err != nil {
		return err
	}
	subMutex.Lock()
	defer subMutex.Unlock()

	for i, sub := range subscriptions {
		if sub.MID == mid {
			subscriptions[i].Name = info.Name
			subscriptions[i].Face = info.Face
			subscriptions[i].Sign = info.Sign
			subscriptions[i].Follower = info.Follower
			subscriptions[i].Videos = info.Videos
			subscriptions[i].Level = info.Level
			subscriptions[i].Official = info.Official.Title
			break
		}
	}
	return saveSubscriptions()
}

func SyncSubscription(mid int64) ([]bili.VideoResult, error) {
	if err := loadSubscriptions(); err != nil {
		return nil, err
	}

	subMutex.Lock()
	var sub *Subscription
	for i := range subscriptions {
		if subscriptions[i].MID == mid {
			sub = &subscriptions[i]
			break
		}
	}
	subMutex.Unlock()

	if sub == nil {
		return nil, nil
	}

	videos, err := bili.GetUPVideosWithCookies(context.Background(), mid, 1, 50, configCookies())
	if err != nil {
		return nil, err
	}

	subMutex.Lock()
	sub.LastSync = time.Now()
	sub.NewVideos = len(videos)
	err2 := saveSubscriptions()
	subMutex.Unlock()

	return videos, err2
}

func SyncAllSubscriptions() (map[int64][]bili.VideoResult, error) {
	subs, err := GetSubscriptions()
	if err != nil {
		return nil, err
	}

	result := make(map[int64][]bili.VideoResult)
	for _, sub := range subs {
		videos, err := SyncSubscription(sub.MID)
		if err == nil && len(videos) > 0 {
			result[sub.MID] = videos
		}
	}
	return result, nil
}

func GetBiliSubscriptions() ([]Subscription, error) {
	return GetSubscriptions()
}