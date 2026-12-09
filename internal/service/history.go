package service

import (
	"context"

	"biligo/internal/storage"
)

type HistoryService struct{}

func (HistoryService) GetWatchHistory(ctx context.Context) ([]storage.WatchHistoryItem, error) {
	return storage.GetWatchHistory()
}

func (HistoryService) AddWatchHistory(ctx context.Context, item storage.WatchHistoryItem) error {
	return storage.AddWatchHistory(item)
}

func (HistoryService) RemoveWatchHistory(ctx context.Context, bvid string, page int) error {
	return storage.RemoveWatchHistory(bvid, page)
}

func (HistoryService) ClearWatchHistory(ctx context.Context) error {
	return storage.ClearWatchHistory()
}

func (HistoryService) GetKeywordHistory(ctx context.Context) ([]storage.KeywordHistoryItem, error) {
	return storage.GetKeywordHistory()
}

func (HistoryService) AddKeywordHistory(ctx context.Context, keyword string) error {
	return storage.AddKeywordHistory(keyword)
}

func (HistoryService) RemoveKeywordHistory(ctx context.Context, keyword string) error {
	return storage.RemoveKeywordHistory(keyword)
}

func (HistoryService) ClearKeywordHistory(ctx context.Context) error {
	return storage.ClearKeywordHistory()
}