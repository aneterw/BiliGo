package bili

import (
	"context"
	"fmt"
	"log"
	"time"
)

type QRCodeResult struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		URL       string `json:"url"`
		QrcodeKey string `json:"qrcode_key"`
	} `json:"data"`
}

type QRCodePollResult struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Code         int    `json:"code"`
		Message      string `json:"message"`
		URL          string `json:"url"`
		RefreshToken string `json:"refresh_token"`
		Timestamp    int64  `json:"timestamp"`
		CookieInfo   struct {
			Cookies []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"cookies"`
		} `json:"cookie_info"`
	} `json:"data"`
}

func GetQRCode(ctx context.Context) (*QRCodeResult, error) {
	client := NewClient()
	
	resp, err := client.R().SetContext(ctx).Get("https://passport.bilibili.com/x/passport-login/web/qrcode/generate")
	if err != nil {
		return nil, err
	}
	
	var result QRCodeResult
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}
	
	if result.Code != 0 {
		return nil, &BiliError{Code: result.Code, Message: result.Message}
	}
	
	return &result, nil
}

func PollQRCode(ctx context.Context, qrcodeKey string) (*QRCodePollResult, error) {
	client := NewClient()

	params := map[string]string{
		"qrcode_key": qrcodeKey,
	}

	resp, err := client.R().SetContext(ctx).SetQueryParams(params).Get("https://passport.bilibili.com/x/passport-login/web/qrcode/poll")
	if err != nil {
		return nil, err
	}

	var result QRCodePollResult
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}

	// IMPORTANT: B站回傳登入 Cookie 是透過 Set-Cookie HTTP headers，
	// 不在 JSON body。從 headers 抽取並放進 result.Data.CookieInfo。
	if len(resp.Cookies()) > 0 {
		for _, c := range resp.Cookies() {
			log.Printf("[QR] Set-Cookie received: %s (len=%d)", c.Name, len(c.Value))
			result.Data.CookieInfo.Cookies = append(result.Data.CookieInfo.Cookies, struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			}{Name: c.Name, Value: c.Value})
		}
	}

	log.Printf("[QR] Poll: outer code=%d msg=%s | inner code=%d msg=%s | cookies=%d",
		result.Code, result.Message, result.Data.Code, result.Data.Message, len(result.Data.CookieInfo.Cookies))

	return &result, nil
}

func ExtractCookies(result *QRCodePollResult) map[string]string {
	cookies := make(map[string]string)
	for _, c := range result.Data.CookieInfo.Cookies {
		cookies[c.Name] = c.Value
	}
	return cookies
}

func LoginWithQRCode(ctx context.Context) (map[string]string, error) {
	// Generate QR code
	qrResult, err := GetQRCode(ctx)
	if err != nil {
		return nil, err
	}
	
	fmt.Printf("QR Code URL: %s\n", qrResult.Data.URL)
	fmt.Printf("Qrcode Key: %s\n", qrResult.Data.QrcodeKey)
	
	// Poll for login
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
			pollResult, err := PollQRCode(ctx, qrResult.Data.QrcodeKey)
			if err != nil {
				continue
			}
			
			// Code meanings:
			// 0: success
			// 86038: QR code expired
			// 86090: QR code scanned, waiting for confirmation
			// 86101: QR code not scanned yet
			// 86000: other error
			
			switch pollResult.Data.Code {
			case 0:
				// Success
				return ExtractCookies(pollResult), nil
			case 86038:
				return nil, fmt.Errorf("QR code expired, please regenerate")
			case 86090:
				fmt.Println("QR code scanned, waiting for confirmation on phone...")
			case 86101:
				// Waiting for scan
			default:
				fmt.Printf("Poll status: code=%d msg=%s\n", pollResult.Data.Code, pollResult.Data.Message)
			}
		}
	}
}