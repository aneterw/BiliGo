package bili

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math/rand"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var MixinKeyEncTab = []int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49,
	33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40,
	61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11,
}

var (
	keysMu    sync.Mutex
	imgKey    string
	subKey    string
	KeysReady bool
	keysAt    time.Time
)

const wbiKeyTTL = 10 * time.Minute

func GetWbiKeys() (string, string, error) {
	return GetWbiKeysWithCookies(nil)
}

// GetWbiKeysWithCookies returns the public WBI img/sub keys, cached for
// wbiKeyTTL. The keys are the same for all users (public image URLs), so
// the cache is shared regardless of the cookie set — this avoids a nav
// request per search.
func GetWbiKeysWithCookies(cookies map[string]string) (string, string, error) {
	keysMu.Lock()
	if KeysReady && time.Since(keysAt) < wbiKeyTTL {
		ik, sk := imgKey, subKey
		keysMu.Unlock()
		return ik, sk, nil
	}
	keysMu.Unlock()

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		client := NewClient()
		if cookies != nil {
			for name, value := range cookies {
				if !validCookieValue(value) {
					continue
				}
				client.SetCookie(&http.Cookie{Name: name, Value: value})
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		resp, err := client.R().SetContext(ctx).Get("https://api.bilibili.com/x/web-interface/nav")
		cancel()

		if err != nil {
			lastErr = fmt.Errorf("attempt %d: network error: %w", attempt, err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		var result struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    struct {
				WbiImg struct {
					ImgURL string `json:"img_url"`
					SubURL string `json:"sub_url"`
				} `json:"wbi_img"`
			} `json:"data"`
		}
		if err := parseJSON(resp.Body(), &result); err != nil {
			lastErr = fmt.Errorf("attempt %d: parse error: %w", attempt, err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		// Note: nav API returns code=-101 (not logged in) but STILL includes
		// wbi_img keys in the response for anonymous users. Only fail if
		// the keys are actually missing.
		imgKey = extractKey(result.Data.WbiImg.ImgURL)
		subKey = extractKey(result.Data.WbiImg.SubURL)
		if imgKey == "" || subKey == "" {
			lastErr = fmt.Errorf("attempt %d: no wbi keys in response (code=%d msg=%s)", attempt, result.Code, result.Message)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		keysMu.Lock()
		ik, sk := imgKey, subKey
		KeysReady = true
		keysAt = time.Now()
		keysMu.Unlock()
		return ik, sk, nil
	}

	return "", "", fmt.Errorf("failed to get WBI keys after 3 attempts: %w", lastErr)
}

// SetWbiKeysFromURLs accepts the nav block returned by the ticket endpoint and
// refreshes the cached WBI keys without an extra request.
func SetWbiKeysFromURLs(imgURL, subURL string) {
	ik, sk := extractKey(imgURL), extractKey(subURL)
	if ik == "" || sk == "" {
		return
	}
	keysMu.Lock()
	imgKey, subKey = ik, sk
	KeysReady = true
	keysAt = time.Now()
	keysMu.Unlock()
}

func extractKey(url string) string {
	parts := strings.Split(url, "/")
	fileName := parts[len(parts)-1]
	name := strings.Split(fileName, ".")[0]
	return name
}

func GetMixinKey(orig string) string {
	var builder strings.Builder
	for _, v := range MixinKeyEncTab {
		if v < len(orig) {
			builder.WriteByte(orig[v])
		}
	}
	return builder.String()[:32]
}

func WbiSign(params map[string]string) (map[string]string, error) {
	return WbiSignWithCookies(params, nil)
}

func WbiSignWithCookies(params map[string]string, cookies map[string]string) (map[string]string, error) {
	imgKey, subKey, err := GetWbiKeysWithCookies(cookies)
	if err != nil {
		return nil, err
	}

	mixinKey := GetMixinKey(imgKey + subKey)
	currTime := strconv.FormatInt(time.Now().Unix(), 10)

	params["wts"] = currTime

	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var builder strings.Builder
	for i, k := range keys {
		if i > 0 {
			builder.WriteString("&")
		}
		builder.WriteString(k)
		builder.WriteString("=")
		builder.WriteString(params[k])
	}
	query := builder.String()

	hash := md5.Sum([]byte(query + mixinKey))
	params["w_rid"] = hex.EncodeToString(hash[:])

	return params, nil
}

func init() {
	rand.Seed(time.Now().UnixNano())
}

func GetBuvid() string {
	const chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var builder strings.Builder
	builder.WriteString("XY")
	for i := 0; i < 32; i++ {
		builder.WriteByte(chars[rand.Intn(len(chars))])
	}
	builder.WriteString(fmt.Sprintf("%d", time.Now().UnixNano()/1e6%100000))
	return builder.String()
}
