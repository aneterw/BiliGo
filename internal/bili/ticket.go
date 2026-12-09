package bili

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// B站 web 端用同樣的 HMAC 簽章定時簽發 3 天有效的 bili_ticket；
// 瀏覽器會自動更新，桌面 App 必須自己做，否則容易被風控攔截。
const biliTicketSecret = "XgwSnGZ1p"

type BiliTicket struct {
	Ticket    string
	CreatedAt int64
	Expires   int64
	ImgURL    string
	SubURL    string
}

// RefreshBiliTicket signs and requests a fresh web ticket.
func RefreshBiliTicket(ctx context.Context, cookies map[string]string) (*BiliTicket, error) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(biliTicketSecret))
	_, _ = mac.Write([]byte("ts" + ts))
	hexsign := hex.EncodeToString(mac.Sum(nil))

	client := NewClientWithCookies(cookies)
	resp, err := client.R().SetContext(ctx).
		SetHeader("Referer", "https://www.bilibili.com/").
		SetQueryParams(map[string]string{
			"key_id":      "ec02",
			"hexsign":     hexsign,
			"context[ts]": ts,
			"csrf":        cookies["bili_jct"],
		}).
		Post("https://api.bilibili.com/bapis/bilibili.api.ticket.v1.Ticket/GenWebTicket")
	if err != nil {
		return nil, err
	}
	if isHTMLResponse(resp.Body()) || resp.StatusCode() == 412 {
		return nil, fmt.Errorf("B站風控攔截（HTTP %d），無法更新 bili_ticket", resp.StatusCode())
	}

	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Ticket    string `json:"ticket"`
			CreatedAt int64  `json:"created_at"`
			TTL       int64  `json:"ttl"`
			Nav       struct {
				Img string `json:"img"`
				Sub string `json:"sub"`
			} `json:"nav"`
		} `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}
	if result.Code != 0 || result.Data.Ticket == "" {
		return nil, &BiliError{Code: result.Code, Message: result.Message}
	}
	expires := result.Data.CreatedAt + result.Data.TTL
	if expires <= 0 {
		expires = time.Now().Add(72 * time.Hour).Unix()
	}
	return &BiliTicket{
		Ticket: result.Data.Ticket, CreatedAt: result.Data.CreatedAt,
		Expires: expires,
		ImgURL:  result.Data.Nav.Img, SubURL: result.Data.Nav.Sub,
	}, nil
}

// BiliTicketExpiry decodes the JWT `exp` claim. Returns 0 when unreadable.
func BiliTicketExpiry(ticket string) int64 {
	parts := strings.Split(ticket, ".")
	if len(parts) < 2 {
		return 0
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return 0
	}
	return claims.Exp
}

// SessdataExpiry decodes the second comma-separated field of SESSDATA.
func SessdataExpiry(sessdata string) int64 {
	s := sessdata
	if decoded, err := decodeURIComponent(s); err == nil {
		s = decoded
	}
	parts := strings.Split(s, ",")
	if len(parts) < 2 {
		return 0
	}
	ts, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0
	}
	return ts
}

func decodeURIComponent(s string) (string, error) {
	// Only %XX escapes are needed; keep this local instead of importing net/url
	// and allocating a URL parse for a plain cookie value.
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi := hexDigit(s[i+1])
			lo := hexDigit(s[i+2])
			if hi >= 0 && lo >= 0 {
				b.WriteByte(byte(hi<<4 | lo))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String(), nil
}

func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}
