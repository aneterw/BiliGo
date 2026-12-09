package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type WatchHistoryItem struct {
	BVID        string    `json:"bvid"`
	CID         int64     `json:"cid"`
	Title       string    `json:"title"`
	Cover       string    `json:"cover"`
	UPName      string    `json:"up_name"`
	UPMid       int64     `json:"up_mid"`
	Progress    float64   `json:"progress"`
	Duration    float64   `json:"duration"`
	WatchedAt   time.Time `json:"watched_at"`
	Page        int       `json:"page"`
	TotalPages  int       `json:"total_pages"`
}

type KeywordHistoryItem struct {
	Keyword   string    `json:"keyword"`
	SearchedAt time.Time `json:"searched_at"`
}

var (
	watchHistory    []WatchHistoryItem
	keywordHistory  []KeywordHistoryItem
	historyMutex    sync.RWMutex
	historyLoaded   bool
)

const (
	watchHistoryFile   = "watch_history.json"
	keywordHistoryFile = "keyword_history.json"
	// The watch history is capped at 60 entries; when the cap is exceeded the
	// oldest item is dropped (first-in / first-out, newest stays on top).
	maxWatchHistory    = 60
	maxKeywordHistory  = 100
)

func historyPath(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, "BiliGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(appDir, name), nil
}

func loadHistory() error {
	historyMutex.Lock()
	defer historyMutex.Unlock()

	if historyLoaded {
		return nil
	}

	watchPath, _ := historyPath(watchHistoryFile)
	if data, err := os.ReadFile(watchPath); err == nil {
		json.Unmarshal(data, &watchHistory)
	}

	keywordPath, _ := historyPath(keywordHistoryFile)
	if data, err := os.ReadFile(keywordPath); err == nil {
		json.Unmarshal(data, &keywordHistory)
	}

	historyLoaded = true
	return nil
}

// saveWatchHistory serializes the in-memory watch list and writes it to disk.
// The caller MUST hold historyMutex (the write lock); it must NOT take
// RLock here, since RWMutex is not re-entrant (a write-lock holder that
// requests a read lock deadlocks).
func saveWatchHistory() error {
	data, err := json.MarshalIndent(watchHistory, "", "  ")
	if err != nil {
		return err
	}
	path, _ := historyPath(watchHistoryFile)
	return os.WriteFile(path, data, 0644)
}

// saveKeywordHistory serializes the in-memory keyword list and writes it to
// disk. The caller MUST hold historyMutex (the write lock); see the note
// on saveWatchHistory about the non-re-entrant RWMutex.
func saveKeywordHistory() error {
	data, err := json.MarshalIndent(keywordHistory, "", "  ")
	if err != nil {
		return err
	}
	path, _ := historyPath(keywordHistoryFile)
	return os.WriteFile(path, data, 0644)
}

func GetWatchHistory() ([]WatchHistoryItem, error) {
	if err := loadHistory(); err != nil {
		return nil, err
	}
	historyMutex.RLock()
	defer historyMutex.RUnlock()
	result := make([]WatchHistoryItem, len(watchHistory))
	copy(result, watchHistory)
	return result, nil
}

func AddWatchHistory(item WatchHistoryItem) error {
	if err := loadHistory(); err != nil {
		return err
	}
	historyMutex.Lock()
	defer historyMutex.Unlock()

	item.WatchedAt = time.Now()

	for i, existing := range watchHistory {
		if existing.BVID == item.BVID && existing.Page == item.Page {
			watchHistory = append(watchHistory[:i], watchHistory[i+1:]...)
			break
		}
	}

	watchHistory = append([]WatchHistoryItem{item}, watchHistory...)
	if len(watchHistory) > maxWatchHistory {
		watchHistory = watchHistory[:maxWatchHistory]
	}
	return saveWatchHistory()
}

func RemoveWatchHistory(bvid string, page int) error {
	if err := loadHistory(); err != nil {
		return err
	}
	historyMutex.Lock()
	defer historyMutex.Unlock()

	for i, item := range watchHistory {
		if item.BVID == bvid && item.Page == page {
			watchHistory = append(watchHistory[:i], watchHistory[i+1:]...)
			break
		}
	}
	return saveWatchHistory()
}

func ClearWatchHistory() error {
	historyMutex.Lock()
	defer historyMutex.Unlock()
	watchHistory = nil
	return saveWatchHistory()
}

func GetKeywordHistory() ([]KeywordHistoryItem, error) {
	if err := loadHistory(); err != nil {
		return nil, err
	}
	historyMutex.RLock()
	defer historyMutex.RUnlock()
	result := make([]KeywordHistoryItem, len(keywordHistory))
	copy(result, keywordHistory)
	return result, nil
}

func AddKeywordHistory(keyword string) error {
	if err := loadHistory(); err != nil {
		return err
	}
	historyMutex.Lock()
	defer historyMutex.Unlock()

	for i, item := range keywordHistory {
		if item.Keyword == keyword {
			keywordHistory = append(keywordHistory[:i], keywordHistory[i+1:]...)
			break
		}
	}

	keywordHistory = append([]KeywordHistoryItem{{Keyword: keyword, SearchedAt: time.Now()}}, keywordHistory...)
	if len(keywordHistory) > maxKeywordHistory {
		keywordHistory = keywordHistory[:maxKeywordHistory]
	}
	return saveKeywordHistory()
}

func RemoveKeywordHistory(keyword string) error {
	if err := loadHistory(); err != nil {
		return err
	}
	historyMutex.Lock()
	defer historyMutex.Unlock()

	for i, item := range keywordHistory {
		if item.Keyword == keyword {
			keywordHistory = append(keywordHistory[:i], keywordHistory[i+1:]...)
			break
		}
	}
	return saveKeywordHistory()
}

func ClearKeywordHistory() error {
	historyMutex.Lock()
	defer historyMutex.Unlock()
	keywordHistory = nil
	return saveKeywordHistory()
}

func GetLastResults() ([]WatchHistoryItem, error) {
	if err := loadHistory(); err != nil {
		return nil, err
	}
	historyMutex.RLock()
	defer historyMutex.RUnlock()

	result := make([]WatchHistoryItem, len(watchHistory))
	copy(result, watchHistory)

	sort.Slice(result, func(i, j int) bool {
		return result[i].WatchedAt.After(result[j].WatchedAt)
	})

	if len(result) > 20 {
		result = result[:20]
	}
	return result, nil
}

func ClearLastResults() error {
	return ClearWatchHistory()
}