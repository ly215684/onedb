package api

import (
	"context"

	"github.com/ly215684/onedb/internal/model"
	"github.com/ly215684/onedb/internal/store"
)

// SettingsService 提供设置读写。
type SettingsService struct {
	store *store.Store
}

// Load 读取设置。
func (s *SettingsService) Load(ctx context.Context) (model.AppSettings, error) {
	return s.store.LoadSettings(), nil
}

// Save 保存设置。
func (s *SettingsService) Save(ctx context.Context, settings model.AppSettings) (bool, error) {
	if err := s.store.SaveSettings(settings); err != nil {
		return false, err
	}
	return true, nil
}