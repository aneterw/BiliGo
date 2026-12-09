package service

import (
	"context"
	"os"

	"github.com/egoist/mygo"

	"biligo/internal/config"
)

type SettingsService struct{}

func (SettingsService) GetConfig(ctx context.Context) (*config.Config, error) {
	return config.Load()
}

func (SettingsService) SaveConfig(ctx context.Context, cfg *config.Config) error {
	// Merge over the existing config so cookie fields set by login/import
	// (cookie_sessdata, cookies_all, ...) are not clobbered when the UI
	// saves only the settings form fields.
	existing, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.PlayerPath == "" {
		cfg.PlayerPath = existing.PlayerPath
	}
	// Partial saves (e.g. the theme-only helper) send no hwdec/vo_renderer; keep the
	// stored choice instead of resetting it to the default.
	if cfg.Hwdec == "" {
		cfg.Hwdec = existing.Hwdec
	}
	if cfg.VORenderer == "" {
		cfg.VORenderer = existing.VORenderer
	}
	cfg.CookieSESSDATA = existing.CookieSESSDATA
	cfg.CookieBiliJCT = existing.CookieBiliJCT
	cfg.CookieDedeID = existing.CookieDedeID
	cfg.CookieBuvid3 = existing.CookieBuvid3
	cfg.CookiesAll = existing.CookiesAll
	return cfg.Save()
}

func (SettingsService) ResetConfig(ctx context.Context) error {
	cfg := config.Default()
	return cfg.Save()
}

func (SettingsService) GetThemes(ctx context.Context) ([]string, error) {
	return []string{"dark", "light", "auto"}, nil
}

func (SettingsService) GetThemeCSS(ctx context.Context, theme string) (string, error) {
	// This will be handled by the theme package
	return "", nil
}

func (SettingsService) ApplyTheme(ctx context.Context, theme string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Theme = theme
	return cfg.Save()
}

func (SettingsService) GetStrings(ctx context.Context, lang string) (map[string]string, error) {
	// This will be handled by the i18n package
	return nil, nil
}

func (SettingsService) SetLanguage(ctx context.Context, lang string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Language = lang
	return cfg.Save()
}

type ValidationResult struct {
	Valid   bool   `json:"valid"`
	Message string `json:"message"`
}

func (SettingsService) ValidatePath(ctx context.Context, path string) (ValidationResult, error) {
	if path == "" {
		return ValidationResult{Valid: false, Message: "路徑為空"}, nil
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return ValidationResult{Valid: false, Message: "路徑不存在"}, nil
	}
	return ValidationResult{Valid: true, Message: "路徑有效"}, nil
}

func (SettingsService) ValidateSettingsPaths(ctx context.Context, cfg *config.Config) (map[string]any, error) {
	if cfg == nil {
		var err error
		cfg, err = config.Load()
		if err != nil {
			return nil, err
		}
	}

	result := make(map[string]any)

	if cfg.PlayerPath != "" {
		res, _ := SettingsService{}.ValidatePath(ctx, cfg.PlayerPath)
		result["player"] = map[string]any{"valid": res.Valid, "message": res.Message}
	} else {
		result["player"] = map[string]any{"valid": true, "message": "使用內建播放器"}
	}

	return result, nil
}

func (SettingsService) BrowseFile(ctx context.Context, title string, fileTypes []string) (string, error) {
	// Native dialog - for files
	return browseDialog(title, false)
}

func (SettingsService) BrowseFolder(ctx context.Context, title string) (string, error) {
	// Native dialog - for directories
	return browseDialog(title, true)
}

func browseDialog(title string, directory bool) (string, error) {
	opts := mygo.OpenDialogOptions{
		Title:     title,
		Directory: directory,
	}
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}