package service

import (
	"context"

	"biligo/internal/config"
	"biligo/internal/i18n"
)

type LifecycleService struct{}

func (LifecycleService) OnShown(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return i18n.Init(cfg.Language)
}

func (LifecycleService) OnClosing(ctx context.Context) error {
	// Save any pending state
	return nil
}