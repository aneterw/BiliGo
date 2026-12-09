package bili

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
)

func newSessionCookieJar() *cookiejar.Jar {
	jar, _ := cookiejar.New(nil)
	return jar
}

// VideoResult is the FRONTEND-facing shape (ui/app.js):
// cover / up_name / view / danmaku / pub_date.
type VideoResult struct {
	BVID        string `json:"bvid"`
	AID         int64  `json:"aid"`
	Title       string `json:"title"`
	Cover       string `json:"cover"`
	UPName      string `json:"up_name"`
	UPMid       int64  `json:"up_mid"`
	Duration    string `json:"duration"`
	View        int    `json:"view"`
	Danmaku     int    `json:"danmaku"`
	Favorites   int    `json:"favorites"`
	PubDate     int64  `json:"pub_date"`
	Description string `json:"description"`
}

// rawSearchVideo mirrors bilibili's search API fields (author/mid/play/...).
type rawSearchVideo struct {
	BVID        string `json:"bvid"`
	AID         int64  `json:"aid"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Mid         int64  `json:"mid"`
	Play        int    `json:"play"`
	VideoReview int    `json:"video_review"`
	Favorites   int    `json:"favorites"`
	Pubdate     int64  `json:"pubdate"`
	Duration    string `json:"duration"`
	Pic         string `json:"pic"`
	Description string `json:"description"`
	// Filters: exclude live rooms and paid/premium-only content.
	Type             string `json:"type"`
	IsPay            int    `json:"is_pay"`
	IsChargeVideo    int    `json:"is_charge_video"`
	BadgePay         bool   `json:"badgepay"`
	IsStill          int    `json:"is_still"`
	IsLiveRoomInline int    `json:"is_live_room_inline"`
	LiveStatus       int    `json:"live_status"`
	Roomid           int64  `json:"roomid"`
}

// isLiveOrPaid reports whether a search result is a live room or paid /
// premium-only / locked content, which the app excludes from the list.
func (r rawSearchVideo) isLiveOrPaid() bool {
	if r.Type == "live" || r.Type == "live_cf" || r.LiveStatus > 0 || r.IsLiveRoomInline == 1 {
		return true
	}
	if r.IsPay == 1 || r.IsChargeVideo == 1 || r.BadgePay {
		return true
	}
	if r.IsStill == 1 { // 未公开 / locked
		return true
	}
	return false
}

func toVideoResults(raws []rawSearchVideo) []VideoResult {
	out := make([]VideoResult, 0, len(raws))
	for _, r := range raws {
		// Exclude live rooms and paid / premium-only / locked content so they
		// don't show up (and can't be "played") in the list.
		if r.isLiveOrPaid() {
			continue
		}
		out = append(out, VideoResult{
			BVID: r.BVID, AID: r.AID, Title: stripHTML(r.Title), Cover: r.Pic,
			UPName: r.Author, UPMid: r.Mid, Duration: r.Duration,
			View: r.Play, Danmaku: r.VideoReview, Favorites: r.Favorites, PubDate: r.Pubdate,
			Description: stripHTML(r.Description),
		})
	}
	return out
}

// stripHTML removes HTML tags (e.g. B站's <em class="keyword"> highlight
// markup) from a string and unescapes basic entities, so titles display as
// clean text instead of raw tags.
func stripHTML(s string) string {
	var b strings.Builder
	inTag := false
	for _, c := range s {
		switch {
		case c == '<':
			inTag = true
		case c == '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(c)
			}
		}
	}
	out := b.String()
	for rep, sub := range map[string]string{
		"&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": "\"",
		"&#39;": "'", "&nbsp;": " ",
	} {
		out = strings.ReplaceAll(out, rep, sub)
	}
	return out
}

// rawVlistVideo mirrors bilibili's UP-space vlist fields (length instead of
// duration, senddate as fallback timestamp).
type rawVlistVideo struct {
	BVID        string `json:"bvid"`
	AID         int64  `json:"aid"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Mid         int64  `json:"mid"`
	Length      string `json:"length"`
	Play        int    `json:"play"`
	VideoReview int    `json:"video_review"`
	Favorites   int    `json:"favorites"`
	Pubdate     int64  `json:"pubdate"`
	Senddate    int64  `json:"senddate"`
	Created     int64  `json:"created"`
	Pic         string `json:"pic"`
	Description string `json:"description"`
}

func toVideoResultsVlist(raws []rawVlistVideo) []VideoResult {
	out := make([]VideoResult, 0, len(raws))
	for _, r := range raws {
		dur := r.Length
		pub := r.Pubdate
		if pub == 0 {
			pub = r.Senddate
		}
		if pub == 0 {
			// The current arc/search response uses `created`, not pubdate.
			pub = r.Created
		}
		out = append(out, VideoResult{
			BVID: r.BVID, AID: r.AID, Title: stripHTML(r.Title), Cover: r.Pic,
			UPName: r.Author, UPMid: r.Mid, Duration: dur,
			View: r.Play, Danmaku: r.VideoReview, Favorites: r.Favorites, PubDate: pub,
			Description: stripHTML(r.Description),
		})
	}
	return out
}

// enrichFavorites fills the favorite count for a UP's video page so its cards
// show the same metadata as keyword-search cards. arc/search no longer returns
// `favorites`, so each bvid is read from the lightweight view endpoint.
// Requests are bounded and run concurrently; failures leave the count at 0.
func enrichFavorites(ctx context.Context, videos []VideoResult, cookies map[string]string) {
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i := range videos {
		if videos[i].BVID == "" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int) {
			defer wg.Done()
			defer func() { <-sem }()
			client := NewClientWithCookies(cookies)
			resp, err := client.R().SetContext(ctx).
				SetQueryParams(map[string]string{"bvid": videos[idx].BVID}).
				Get("https://api.bilibili.com/x/web-interface/view")
			if err != nil || isHTMLResponse(resp.Body()) {
				return
			}
			var result struct {
				Code int `json:"code"`
				Data struct {
					Stat struct {
						Favorite int `json:"favorite"`
					} `json:"stat"`
				} `json:"data"`
			}
			if err := parseJSON(resp.Body(), &result); err == nil && result.Code == 0 {
				videos[idx].Favorites = result.Data.Stat.Favorite
			}
		}(i)
	}
	wg.Wait()
}

type SearchResult struct {
	Code    int              `json:"code"`
	Message string           `json:"message"`
	Data    SearchResultData `json:"data"`
}

type SearchResultData struct {
	NumResults int              `json:"numResults"`
	Page       int              `json:"page"`
	PageSize   int              `json:"pagesize"`
	NumPages   int              `json:"numPages"`
	Result     []rawSearchVideo `json:"result"`
}

type UPSearchResult struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		List []rawUPSearch `json:"list"`
		Page struct {
			Count int `json:"count"`
			Num   int `json:"num"`
			Size  int `json:"size"`
		} `json:"page"`
	} `json:"data"`
}

// UPInfo is the FRONTEND-facing shape (ui/app.js): name/follower/videos.
type UPInfo struct {
	MID      int64  `json:"mid"`
	Name     string `json:"name"`
	Face     string `json:"face"`
	Sign     string `json:"sign"`
	Follower int    `json:"follower"`
	Videos   int    `json:"videos"`
	Level    int    `json:"level"`
	Official struct {
		Role  int    `json:"role"`
		Title string `json:"title"`
	} `json:"official"`
}

// rawBiliFollow mirrors x/relation/followings (the logged-in user's own
// B站 subscription list, i.e. the "官方" category). The face URL sits at the
// top level in this API, not under up_info.
type rawBiliFollow struct {
	MID    int64  `json:"mid"`
	Uname  string `json:"uname"`
	Face   string `json:"face"`
	Sign   string `json:"sign"`
	Usub   int    `json:"usub"`
	UpInfo struct {
		Face string `json:"face"`
	} `json:"up_info"`
}

// AccountStatus is the logged-in identity reported by x/web-interface/nav.
type AccountStatus struct {
	IsLoggedIn bool   `json:"is_logged_in"`
	MID        int64  `json:"mid"`
	Username   string `json:"username"`
	Face       string `json:"face"`
}

// GetAccountStatusWithCookies checks with B站 whether the saved cookies are
// still alive (nav returns isLogin=false + code=-101 when SESSDATA expired).
func GetAccountStatusWithCookies(ctx context.Context, cookies map[string]string) (*AccountStatus, error) {
	client := NewClientWithCookies(cookies)
	resp, err := client.R().SetContext(ctx).Get("https://api.bilibili.com/x/web-interface/nav")
	if err != nil {
		return nil, err
	}
	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			IsLogin bool   `json:"isLogin"`
			MID     int64  `json:"mid"`
			Uname   string `json:"uname"`
			Face    string `json:"face"`
		} `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}
	return &AccountStatus{
		IsLoggedIn: result.Data.IsLogin,
		MID:        result.Data.MID,
		Username:   result.Data.Uname,
		Face:       result.Data.Face,
	}, nil
}

// GetBiliFollowingWithCookies fetches the UPs the logged-in user actually
// follows on B站 (the "官方" subscription category). The correct endpoint is
// x/relation/followings (plural) with the user's own vmid; using the wrong
// path or vmid=0 makes B站 return an HTML risk-control page.
func GetBiliFollowingWithCookies(ctx context.Context, cookies map[string]string, page, pageSize int) ([]UPInfo, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	client := NewClientWithCookies(cookies)

	// The followings list needs the account's own mid. Fetch it from nav
	// (which also verifies the cookie is still valid).
	acct, err := GetAccountStatusWithCookies(ctx, cookies)
	if err != nil {
		return nil, 0, err
	}
	if !acct.IsLoggedIn || acct.MID == 0 {
		return nil, 0, fmt.Errorf("B站帳號未登入或 Cookie 已失效，請重新登入")
	}

	u := fmt.Sprintf("https://api.bilibili.com/x/relation/followings?vmid=%d&pn=%d&ps=%d&order_type=", acct.MID, page, pageSize)
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		resp, err := client.R().SetContext(ctx).
			SetHeader("Referer", fmt.Sprintf("https://space.bilibili.com/%d/following", acct.MID)).
			Get(u)
		if err != nil {
			lastErr = err
		} else if isHTMLResponse(resp.Body()) || resp.StatusCode() == 412 {
			lastErr = fmt.Errorf("B站風控攔截（HTTP %d），請稍後再試", resp.StatusCode())
		} else {
			var result struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
				Data    struct {
					Total int             `json:"total"`
					List  []rawBiliFollow `json:"list"`
				} `json:"data"`
			}
			if err := parseJSON(resp.Body(), &result); err != nil {
				lastErr = err
			} else if result.Code != 0 {
				lastErr = &BiliError{Code: result.Code, Message: result.Message}
				// -101/-352/-799 are authentication / risk-control errors —
				// retrying with the same cookie cannot help.
				if result.Code == -101 || result.Code == -352 || result.Code == -799 {
					return nil, 0, lastErr
				}
			} else {
				out := make([]UPInfo, 0, len(result.Data.List))
				for _, it := range result.Data.List {
					face := it.Face
					if face == "" {
						face = it.UpInfo.Face
					}
					out = append(out, UPInfo{MID: it.MID, Name: it.Uname, Face: fixCoverURL(face), Sign: it.Sign, Follower: it.Usub})
				}
				return out, result.Data.Total, nil
			}
		}
		time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
	}
	return nil, 0, fmt.Errorf("取得官方訂閱失敗: %w", lastErr)
}

// rawUPSearch mirrors bilibili's bili_user search fields (uname/fans/...).
type rawUPSearch struct {
	MID      int64  `json:"mid"`
	Uname    string `json:"uname"`
	Sign     string `json:"sign"`
	Fans     int    `json:"fans"`
	Official struct {
		Type  int    `json:"type"`
		Title string `json:"title"`
	} `json:"official_verify"`
}

func SearchVideos(ctx context.Context, keyword string, page int, pageSize int) ([]VideoResult, error) {
	return SearchVideosWithCookies(ctx, keyword, page, pageSize, nil)
}

// SearchPage is one page of search results plus the pagination metadata the
// frontend needs to render a pager.
type SearchPage struct {
	Results    []VideoResult `json:"results"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
	Total      int           `json:"total"`
	TotalPages int           `json:"total_pages"`
}

// SearchVideosPaged fetches one page of results plus total count / total
// pages, so the UI can show a pager and jump to any page.
func SearchVideosPaged(ctx context.Context, keyword string, page, pageSize int, cookies map[string]string) (*SearchPage, error) {
	client := NewClientWithCookies(cookies)
	// Collect anti-bot cookies only when the cookie set lacks them.
	if cookies["buvid3"] == "" || cookies["buvid4"] == "" {
		EnsureSession(client)
	}

	params := map[string]string{
		"search_type": "video",
		"keyword":     keyword,
		"page":        strconv.Itoa(page),
		"page_size":   strconv.Itoa(pageSize),
		"order":       "totalrank",
		"duration":    "0",
		"tids":        "0",
		"platform":    "pc",
		"highlight":   "1",
	}

	signedParams, err := WbiSignWithCookies(params, cookies)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse("https://api.bilibili.com/x/web-interface/wbi/search/type")
	q := u.Query()
	for k, v := range signedParams {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		resp, err := client.R().SetContext(ctx).Get(u.String())
		if err != nil {
			lastErr = fmt.Errorf("attempt %d: network error: %w", attempt, err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		var result SearchResult
		if err := parseJSON(resp.Body(), &result); err != nil {
			lastErr = fmt.Errorf("attempt %d: parse error: %w", attempt, err)
			log.Printf("SearchVideos attempt %d parse error: %v, body: %s", attempt, err, string(resp.Body()))
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		log.Printf("SearchVideos attempt %d: code=%d, msg=%s, results=%d, numResults=%d, bodyLen=%d", attempt, result.Code, result.Message, len(result.Data.Result), result.Data.NumResults, len(resp.Body()))

		// Risk control detection: code=0 but data only contains v_voucher
		if result.Code == 0 && len(result.Data.Result) == 0 && strings.Contains(string(resp.Body()), "v_voucher") {
			return nil, fmt.Errorf("B站風控攔截（需要登入 Cookie）：請先在設定中登入帳號（QR 掃碼或匯入 cookies.txt）")
		}

		if result.Code != 0 {
			lastErr = fmt.Errorf("attempt %d: API error code=%d msg=%s", attempt, result.Code, result.Message)
			if result.Code == -400 || result.Code == -403 {
				return nil, &BiliError{Code: result.Code, Message: result.Message}
			}
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		results := toVideoResults(result.Data.Result)
		for i := range results {
			results[i].Cover = fixCoverURL(results[i].Cover)
		}

		total := result.Data.NumResults
		totalPages := result.Data.NumPages
		if totalPages <= 0 && total > 0 && pageSize > 0 {
			totalPages = (total + pageSize - 1) / pageSize
		}
		if totalPages < 1 {
			totalPages = 1
		}
		return &SearchPage{
			Results:    results,
			Page:       page,
			PageSize:   pageSize,
			Total:      total,
			TotalPages: totalPages,
		}, nil
	}

	return nil, fmt.Errorf("search failed after 3 attempts: %w", lastErr)
}

// SearchVideosWithCookies is kept for callers that only want the results.
func SearchVideosWithCookies(ctx context.Context, keyword string, page, pageSize int, cookies map[string]string) ([]VideoResult, error) {
	p, err := SearchVideosPaged(ctx, keyword, page, pageSize, cookies)
	if err != nil {
		return nil, err
	}
	return p.Results, nil
}

func fixCoverURL(url string) string {
	if url == "" {
		return url
	}
	if strings.HasPrefix(url, "//") {
		return "https:" + url
	}
	return url
}

func SearchUP(ctx context.Context, keyword string, page int, pageSize int) ([]UPInfo, error) {
	return SearchUPWithCookies(ctx, keyword, page, pageSize, nil)
}

func SearchUPWithCookies(ctx context.Context, keyword string, page int, pageSize int, cookies map[string]string) ([]UPInfo, error) {
	client := NewClientWithCookies(cookies)

	params := map[string]string{
		"keyword":   keyword,
		"page":      strconv.Itoa(page),
		"page_size": strconv.Itoa(pageSize),
		"platform":  "pc",
	}

	signedParams, err := WbiSignWithCookies(params, cookies)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse("https://api.bilibili.com/x/web-interface/wbi/search/type")
	q := u.Query()
	for k, v := range signedParams {
		q.Set(k, v)
	}
	q.Set("search_type", "bili_user")
	u.RawQuery = q.Encode()

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		resp, err := client.R().SetContext(ctx).Get(u.String())
		if err != nil {
			lastErr = fmt.Errorf("attempt %d: network error: %w", attempt, err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		var result UPSearchResult
		if err := parseJSON(resp.Body(), &result); err != nil {
			lastErr = fmt.Errorf("attempt %d: parse error: %w", attempt, err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		if result.Code != 0 {
			lastErr = fmt.Errorf("attempt %d: API error code=%d msg=%s", attempt, result.Code, result.Message)
			if result.Code == -400 || result.Code == -403 {
				return nil, &BiliError{Code: result.Code, Message: result.Message}
			}
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		list := make([]UPInfo, 0, len(result.Data.List))
		for _, r := range result.Data.List {
			list = append(list, UPInfo{
				MID:      r.MID,
				Name:     r.Uname,
				Sign:     r.Sign,
				Follower: r.Fans,
				Official: struct {
					Role  int    `json:"role"`
					Title string `json:"title"`
				}{Role: r.Official.Type, Title: r.Official.Title},
			})
		}
		for i := range list {
			list[i].Face = defaultFaceURL(list[i].MID)
			list[i].Face = fixCoverURL(list[i].Face)
		}
		return list, nil
	}

	return nil, fmt.Errorf("search UP failed after 3 attempts: %w", lastErr)
}

func GetUPVideos(ctx context.Context, mid int64, page int, pageSize int) ([]VideoResult, error) {
	return GetUPVideosWithCookies(ctx, mid, page, pageSize, nil)
}

// UPVideoPage is one page of a UP's videos plus pagination metadata.
type UPVideoPage struct {
	Results    []VideoResult `json:"results"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
	Total      int           `json:"total"`
	TotalPages int           `json:"total_pages"`
}

// GetUPVideosPaged fetches one page of a UP's videos plus the total count /
// total pages from the space API, for the channel view's pager.
func GetUPVideosPaged(ctx context.Context, mid int64, page, pageSize int, cookies map[string]string) (*UPVideoPage, error) {
	client := NewClientWithCookies(cookies)

	params := map[string]string{
		"mid":      strconv.FormatInt(mid, 10),
		"pn":       strconv.Itoa(page),
		"ps":       strconv.Itoa(pageSize),
		"order":    "pubdate",
		"platform": "pc",
	}

	signedParams, err := WbiSignWithCookies(params, cookies)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse("https://api.bilibili.com/x/space/wbi/arc/search")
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
		Code int `json:"code"`
		Data struct {
			List struct {
				Vlist []rawVlistVideo `json:"vlist"`
			} `json:"list"`
			Page struct {
				Count int `json:"count"`
			} `json:"page"`
		} `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}

	if result.Code != 0 {
		return nil, &BiliError{Code: result.Code, Message: "获取UP主视频失败"}
	}

	vlist := toVideoResultsVlist(result.Data.List.Vlist)
	for i := range vlist {
		vlist[i].Cover = fixCoverURL(vlist[i].Cover)
	}
	enrichFavorites(ctx, vlist, cookies)

	total := result.Data.Page.Count
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	return &UPVideoPage{
		Results:    vlist,
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

func GetUPVideosWithCookies(ctx context.Context, mid int64, page int, pageSize int, cookies map[string]string) ([]VideoResult, error) {
	p, err := GetUPVideosPaged(ctx, mid, page, pageSize, cookies)
	if err != nil {
		return nil, err
	}
	return p.Results, nil
}

type BiliError struct {
	Code    int
	Message string
}

func (e *BiliError) Error() string {
	return e.Message
}

func NewClient() *resty.Client {
	client := resty.New()
	// B站 WAF rejects incomplete UA strings with an HTML 412 page; use a full
	// desktop Chrome UA (plus Accept/Referer) on every request.
	client.SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	client.SetHeader("Accept", "application/json, text/plain, */*")
	client.SetHeader("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	client.SetHeader("Referer", "https://www.bilibili.com/")
	client.SetHeader("Origin", "https://www.bilibili.com")
	return client
}

func NewClientWithCookies(cookies map[string]string) *resty.Client {
	client := NewClient()
	// Use a cookie jar so session cookies (buvid3/buvid4/b_nut) persist
	client.SetCookieJar(newSessionCookieJar())
	for name, value := range cookies {
		if !validCookieValue(value) {
			continue
		}
		client.SetCookie(&http.Cookie{Name: name, Value: value, Domain: ".bilibili.com", Path: "/"})
	}
	return client
}

// validCookieValue reports whether v holds only RFC 6265 cookie-octets
// (0x21–0x7E except DQUOTE and BACKSLASH). net/http logs a warning and
// drops invalid bytes, so we skip such cookies (e.g. bmg_af_sc, whose
// JSON value contains quotes) instead.
func validCookieValue(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c < 0x21 || c > 0x7E || c == '"' || c == '\\' {
			return false
		}
	}
	return true
}

// EnsureSession visits bilibili.com once to obtain anti-bot cookies
// (buvid3/buvid4/b_nut) required by the search API's risk control.
func EnsureSession(client *resty.Client) {
	_, _ = client.R().Get("https://www.bilibili.com/")
}
