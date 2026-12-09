package service

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"biligo/internal/bili"
	"biligo/internal/config"
)

type LoginService struct{}

type QRCodeData struct {
	URL       string `json:"url"`
	QrcodeKey string `json:"qrcode_key"`
}

func (LoginService) GetQRCode(ctx context.Context) (*QRCodeData, error) {
	result, err := bili.GetQRCode(ctx)
	if err != nil {
		log.Printf("[QR] Generate failed: %v", err)
		return nil, err
	}
	log.Printf("[QR] Generated: key=%s url=%s", result.Data.QrcodeKey, result.Data.URL)
	return &QRCodeData{
		URL:       result.Data.URL,
		QrcodeKey: result.Data.QrcodeKey,
	}, nil
}

func (LoginService) PollQRCode(ctx context.Context, qrcodeKey string) (map[string]string, error) {
	result, err := bili.PollQRCode(ctx, qrcodeKey)
	if err != nil {
		return nil, err
	}

	// The status code is the INNER data.code (0 success, 86038 expired,
	// 86090 scanned waiting confirm, 86101 waiting scan).
	switch result.Data.Code {
	case 0:
		// Success - save ALL cookies (Set-Cookie headers) to config
		cfg, err := config.Load()
		if err != nil {
			return nil, err
		}
		if cfg.CookiesAll == nil {
			cfg.CookiesAll = map[string]string{}
		}
		for _, c := range result.Data.CookieInfo.Cookies {
			cfg.CookiesAll[c.Name] = c.Value
			switch c.Name {
			case "SESSDATA":
				cfg.CookieSESSDATA = c.Value
			case "bili_jct":
				cfg.CookieBiliJCT = c.Value
			case "DedeUserID":
				cfg.CookieDedeID = c.Value
			case "buvid3":
				cfg.CookieBuvid3 = c.Value
			}
		}
		if err := cfg.Save(); err != nil {
			return nil, err
		}
		log.Printf("[Login] QR login success: %d cookies saved", len(result.Data.CookieInfo.Cookies))
		return bili.ExtractCookies(result), nil
	case 86038:
		return nil, fmt.Errorf("QR code expired, please regenerate")
	case 86090:
		return nil, fmt.Errorf("QR code scanned, waiting for confirmation on phone...")
	case 86101:
		return nil, fmt.Errorf("waiting for scan...")
	default:
		return nil, fmt.Errorf("poll status: code=%d msg=%s", result.Data.Code, result.Data.Message)
	}
}

func (LoginService) LoginWithQRCode(ctx context.Context) (map[string]string, error) {
	qrResult, err := bili.GetQRCode(ctx)
	if err != nil {
		return nil, err
	}

	log.Printf("QR Code generated: %s", qrResult.Data.URL)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	timeout := time.After(3 * time.Minute)

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeout:
			return nil, fmt.Errorf("QR code login timeout")
		case <-ticker.C:
			cookies, err := LoginService{}.PollQRCode(ctx, qrResult.Data.QrcodeKey)
			if err != nil {
				// Check if it's a temporary status
				if err.Error() == "waiting for scan..." || err.Error() == "QR code scanned, waiting for confirmation on phone..." {
					continue
				}
				if err.Error() == "QR code expired, please regenerate" {
					return nil, err
				}
				log.Printf("Poll error: %v", err)
				continue
			}
			return cookies, nil
		}
	}
}

func (LoginService) GetCookieStatus(ctx context.Context) (map[string]bool, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return map[string]bool{
		"has_sessdata":   cfg.CookieSESSDATA != "",
		"has_bili_jct":   cfg.CookieBiliJCT != "",
		"has_dedeuserid": cfg.CookieDedeID != "",
		"is_logged_in":   cfg.CookieSESSDATA != "" && cfg.CookieBiliJCT != "",
	}, nil
}

// AccountVerify is the result of asking B站 whether the saved login is still
// valid. Unlike GetCookieStatus (which only checks local fields), this makes
// a live API call.
type AccountVerify struct {
	Verified        bool   `json:"verified"`
	IsLoggedIn      bool   `json:"is_logged_in"`
	Username        string `json:"username"`
	Face            string `json:"face"`
	MID             int64  `json:"mid"`
	Message         string `json:"message"`
	SessdataExpires int64  `json:"sessdata_expires"`
	SessdataExpired bool   `json:"sessdata_expired"`
	NeedRelogin     bool   `json:"need_relogin"`
}

// TicketRefreshResult reports a bili_ticket refresh attempt.
type TicketRefreshResult struct {
	Status  string `json:"status"`
	Expires int64  `json:"expires"`
	Message string `json:"message"`
}

// RefreshTicketIfNeeded renews the 3-day bili_ticket before it expires, the
// same way the B站 web page does. The new cookie is written back to config.
func (LoginService) RefreshTicketIfNeeded(ctx context.Context) (*TicketRefreshResult, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	if cfg.CookieSESSDATA == "" {
		return &TicketRefreshResult{Status: "no_login", Message: "尚未登入"}, nil
	}
	now := time.Now().Unix()
	exp := bili.BiliTicketExpiry(cfg.CookiesAll["bili_ticket"])
	if exp == 0 {
		exp, _ = strconv.ParseInt(cfg.CookiesAll["bili_ticket_expires"], 10, 64)
	}
	// Renew when less than 6 hours remain (or when the stored value is absent).
	if exp > now+6*3600 {
		return &TicketRefreshResult{Status: "still_valid", Expires: exp, Message: "票據仍有效"}, nil
	}
	t, err := bili.RefreshBiliTicket(ctx, buildCookies(cfg))
	if err != nil {
		return &TicketRefreshResult{Status: "failed", Message: err.Error()}, err
	}
	if cfg.CookiesAll == nil {
		cfg.CookiesAll = map[string]string{}
	}
	cfg.CookiesAll["bili_ticket"] = t.Ticket
	cfg.CookiesAll["bili_ticket_expires"] = strconv.FormatInt(t.Expires, 10)
	if err := cfg.Save(); err != nil {
		return nil, err
	}
	// The ticket response also carries fresh WBI keys.
	bili.SetWbiKeysFromURLs(t.ImgURL, t.SubURL)
	return &TicketRefreshResult{Status: "refreshed", Expires: t.Expires, Message: "票據已更新"}, nil
}

// RefreshTicket is the binding exposed to the UI for manual refresh/testing.
func (LoginService) RefreshTicket(ctx context.Context) (*TicketRefreshResult, error) {
	return LoginService{}.RefreshTicketIfNeeded(ctx)
}

func (LoginService) VerifyAccount(ctx context.Context) (*AccountVerify, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	if cfg.CookieSESSDATA == "" {
		return &AccountVerify{Verified: true, IsLoggedIn: false, NeedRelogin: true, Message: "尚未登入 B站"}, nil
	}
	// Refresh the short-lived ticket first so the live check is not rejected.
	_, _ = LoginService{}.RefreshTicketIfNeeded(ctx)
	cfg, _ = config.Load()
	status, err := bili.GetAccountStatusWithCookies(ctx, buildCookies(cfg))
	if err != nil {
		return nil, err
	}
	exp := bili.SessdataExpiry(cfg.CookieSESSDATA)
	expired := exp > 0 && exp <= time.Now().Unix()
	needRelogin := expired || !status.IsLoggedIn
	msg := "帳號有效"
	if needRelogin {
		if expired {
			msg = "SESSDATA 已過期，請重新掃碼登入"
		} else {
			msg = "Cookie 已失效，請重新掃碼登入"
		}
	}
	return &AccountVerify{
		Verified: true, IsLoggedIn: status.IsLoggedIn,
		Username: status.Username, Face: status.Face, MID: status.MID,
		Message: msg, SessdataExpires: exp, SessdataExpired: expired, NeedRelogin: needRelogin,
	}, nil
}

func (LoginService) ClearCookies(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.CookieSESSDATA = ""
	cfg.CookieBiliJCT = ""
	cfg.CookieDedeID = ""
	cfg.CookieBuvid3 = ""
	for _, name := range []string{"SESSDATA", "bili_jct", "DedeUserID"} {
		delete(cfg.CookiesAll, name)
	}
	return cfg.Save()
}

// ImportCookiesFile parses a Netscape-format cookies.txt (yt-dlp export)
// and saves ALL Bilibili cookies to config (risk control needs full set).
func (LoginService) ImportCookiesFile(ctx context.Context, path string) (map[string]int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("讀取檔案失敗: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	imported := map[string]int{
		"total":      0,
		"sessdata":   0,
		"bili_jct":   0,
		"dedeuserid": 0,
		"buvid3":     0,
	}

	if cfg.CookiesAll == nil {
		cfg.CookiesAll = map[string]string{}
	}

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Netscape format: domain \t flag \t path \t secure \t expiry \t name \t value
		// Cookie Editor (Chrome) prefixes HttpOnly cookie lines with "#HttpOnly_"
		// — strip that prefix BEFORE the generic "#" comment check, otherwise
		// the SESSDATA line (which is HttpOnly) is skipped as a comment.
		if strings.HasPrefix(line, "#HttpOnly_") {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		}
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 7 {
			// some exports use spaces; try whitespace split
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
		imported["total"]++
		cfg.CookiesAll[name] = value

		switch name {
		case "SESSDATA":
			cfg.CookieSESSDATA = value
			imported["sessdata"] = 1
		case "bili_jct":
			cfg.CookieBiliJCT = value
			imported["bili_jct"] = 1
		case "DedeUserID":
			cfg.CookieDedeID = value
			imported["dedeuserid"] = 1
		case "buvid3":
			cfg.CookieBuvid3 = value
			imported["buvid3"] = 1
		}
	}

	// Verify at least SESSDATA found
	if imported["sessdata"] == 0 {
		return imported, fmt.Errorf("檔案中找不到 SESSDATA，請確認是從 bilibili.com 匯出的 cookies.txt")
	}

	if err := cfg.Save(); err != nil {
		return nil, err
	}
	log.Printf("[Login] cookies.txt imported: %d cookies total", imported["total"])
	return imported, nil
}
