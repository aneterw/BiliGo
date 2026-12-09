package bili

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"strconv"
)

// wbiAccInfo mirrors the actual fields of x/space/wbi/acc/info
// (name/fans/archive_count/official — NOT uname/follower/videos).
type wbiAccInfo struct {
	MID      int64  `json:"mid"`
	Name     string `json:"name"`
	Face     string `json:"face"`
	Sign     string `json:"sign"`
	Fans     int    `json:"fans"`
	Videos   int    `json:"archive_count"`
	Level    int    `json:"level"`
	Official struct {
		Role  int    `json:"role"`
		Title string `json:"title"`
	} `json:"official"`
}

func defaultFaceURL(mid int64) string {
	sum := md5.Sum([]byte(strconv.FormatInt(mid, 10)))
	return "https://i0.hdslb.com/fs-face/" + hex.EncodeToString(sum[:]) + "_146.jpg"
}

func GetUPInfo(ctx context.Context, mid int64) (*UPInfo, error) {
	return GetUPInfoWithCookies(ctx, mid, nil)
}

// GetUPFollowerWithCookies reads the public follower count. The space acc/info
// API no longer returns `fans`, so relation/stat is the reliable source.
func GetUPFollowerWithCookies(ctx context.Context, mid int64, cookies map[string]string) (int, error) {
	client := NewClientWithCookies(cookies)
	resp, err := client.R().SetContext(ctx).
		SetQueryParams(map[string]string{"vmid": strconv.FormatInt(mid, 10)}).
		Get("https://api.bilibili.com/x/relation/stat")
	if err != nil {
		return 0, err
	}
	var result struct {
		Code int `json:"code"`
		Data struct {
			Follower int `json:"follower"`
		} `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return 0, err
	}
	if result.Code != 0 {
		return 0, &BiliError{Code: result.Code, Message: "获取粉丝数失败"}
	}
	return result.Data.Follower, nil
}

// GetUPVideoCountWithCookies reads the public video count from the same WBI
// space search endpoint the channel grid uses (page.count is authoritative).
func GetUPVideoCountWithCookies(ctx context.Context, mid int64, cookies map[string]string) (int, error) {
	client := NewClientWithCookies(cookies)
	params := map[string]string{
		"mid": strconv.FormatInt(mid, 10), "pn": "1", "ps": "1",
		"order": "pubdate", "platform": "pc",
	}
	signed, err := WbiSignWithCookies(params, cookies)
	if err != nil {
		return 0, err
	}
	resp, err := client.R().SetContext(ctx).SetQueryParams(signed).
		Get("https://api.bilibili.com/x/space/wbi/arc/search")
	if err != nil {
		return 0, err
	}
	var result struct {
		Code int `json:"code"`
		Data struct {
			Page struct {
				Count int `json:"count"`
			} `json:"page"`
		} `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return 0, err
	}
	if result.Code != 0 {
		return 0, &BiliError{Code: result.Code, Message: "获取投稿数失败"}
	}
	return result.Data.Page.Count, nil
}

// GetUPInfoWithCookies fetches a UP's public info with the given cookie
// set; the space APIs are risk-controlled without a valid session.
func GetUPInfoWithCookies(ctx context.Context, mid int64, cookies map[string]string) (*UPInfo, error) {
	client := NewClientWithCookies(cookies)

	params := map[string]string{
		"mid": strconv.FormatInt(mid, 10),
	}

	signedParams, err := WbiSignWithCookies(params, cookies)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse("https://api.bilibili.com/x/space/wbi/acc/info")
	q := u.Query()
	for k, v := range signedParams {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	resp, err := client.R().SetContext(ctx).Get(u.String())
	if err != nil {
		return nil, err
	}

	var result struct {
		Code int        `json:"code"`
		Data wbiAccInfo `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}

	if result.Code != 0 {
		return nil, &BiliError{Code: result.Code, Message: "获取UP主信息失败"}
	}

	// Use the real avatar URL from B站. The generated fs-face URL was a
	// placeholder and never returned the UP's actual avatar.
	face := fixCoverURL(result.Data.Face)
	if face == "" {
		face = defaultFaceURL(result.Data.MID)
	}
	info := &UPInfo{
		MID:      result.Data.MID,
		Name:     result.Data.Name,
		Face:     face,
		Sign:     result.Data.Sign,
		Follower: result.Data.Fans,
		Videos:   result.Data.Videos,
		Level:    result.Data.Level,
		Official: result.Data.Official,
	}
	// acc/info no longer returns fans / archive_count on the current API.
	if info.Follower == 0 {
		if n, err := GetUPFollowerWithCookies(ctx, mid, cookies); err == nil {
			info.Follower = n
		}
	}
	if info.Videos == 0 {
		if n, err := GetUPVideoCountWithCookies(ctx, mid, cookies); err == nil {
			info.Videos = n
		}
	}
	return info, nil
}
