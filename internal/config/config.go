package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Config struct {
	PlayerPath     string `json:"player_path"`
	PlayerArgs     string `json:"player_args"`
	UseInternal    bool   `json:"use_internal"`
	PlaybackMode   string `json:"playback_mode"`
	MpvPath        string `json:"mpv_path"`
	CookieSESSDATA string `json:"cookie_sessdata"`
	CookieBiliJCT  string `json:"cookie_bili_jct"`
	CookieDedeID   string `json:"cookie_dedeuserid"`
	CookieBuvid3   string `json:"cookie_buvid3"`
	// CookiesAll stores the complete cookie set (name->value) as JSON,
	// imported from cookies.txt or QR login. Search API needs the full
	// set (buvid4 etc.) to pass risk control.
	CookiesAll    map[string]string `json:"cookies_all,omitempty"`
	Theme         string            `json:"theme"`
	Language      string            `json:"language"`
	PreferQuality int               `json:"prefer_quality"`
	PreferCodec   string            `json:"prefer_codec"`
	AllowAkam     bool              `json:"allow_akam"`
	AutoPlay      bool              `json:"auto_play"`
	Volume        float64           `json:"volume"`
	// Hwdec is the internal player's GPU hardware-decoding mode
	// (d3d11va-copy / d3d11va / auto-safe / auto / nvdec / no).
	Hwdec string `json:"hwdec"`
	// VORenderer is the mpv video output backend: "gpu" (legacy) or "gpu-next".
	VORenderer string `json:"vo_renderer"`
}

var defaultConfig = Config{
	PlayerPath:    "",
	PlayerArgs:    "",
	UseInternal:   true,
	PlaybackMode:  "internal",
	Theme:         "dark",
	Language:      "zh-TW",
	PreferQuality: 120,
	PreferCodec:   "av01",
	AllowAkam:     false,
	AutoPlay:      true,
	Volume:        100,
	// Millest GPU hwdec first: D3D11 with copy-back is the most compatible
	// rung; users step up (d3d11va → auto-safe → auto) to find their limit.
	Hwdec: "d3d11va-copy",
	// Default to legacy gpu context for maximum compatibility.
	// gpu-next enables zero-copy hwdec (d3d11va) and newer features,
	// but requires Win10 1903+ and recent drivers.
	VORenderer: "gpu",
}

const configFileName = "biligo_config.json"

// Cookie auto-refresh and settings saves can happen concurrently; serialize
// file access so a partial write never corrupts the saved credentials.
var configMu sync.Mutex

func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	appDir := filepath.Join(dir, "BiliGo")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return "", err
	}
	return filepath.Join(appDir, configFileName), nil
}

func Load() (*Config, error) {
	configMu.Lock()
	defer configMu.Unlock()
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &defaultConfig, nil
		}
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return &defaultConfig, nil
	}

	if cfg.Language == "" {
		cfg.Language = defaultConfig.Language
	}
	if cfg.Theme == "" {
		cfg.Theme = defaultConfig.Theme
	}
	if cfg.PreferQuality == 0 {
		cfg.PreferQuality = defaultConfig.PreferQuality
	}
	if cfg.PreferCodec == "" {
		cfg.PreferCodec = defaultConfig.PreferCodec
	}
	if cfg.PlaybackMode == "" {
		cfg.PlaybackMode = defaultConfig.PlaybackMode
	}
	if cfg.Hwdec == "" {
		cfg.Hwdec = defaultConfig.Hwdec
	}
	if cfg.VORenderer == "" {
		cfg.VORenderer = defaultConfig.VORenderer
	}
	// A saved 0 volume (from older builds) made every video open muted.
	// Treat non-positive values as "unset" and restore the audible default.
	if cfg.Volume <= 0 {
		cfg.Volume = defaultConfig.Volume
	}
	if cfg.Volume > 130 {
		cfg.Volume = 130
	}

	return &cfg, nil
}

func (c *Config) Save() error {
	configMu.Lock()
	defer configMu.Unlock()
	path, err := ConfigPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

func Default() *Config {
	return &defaultConfig
}
