package bili

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type VideoInfo struct {
	BVID       string   `json:"bvid"`
	AID        int64    `json:"aid"`
	CID        int64    `json:"cid"`
	Title      string   `json:"title"`
	Cover      string   `json:"pic"`
	Desc       string   `json:"desc"`
	Duration   int      `json:"duration"`
	Owner      UPInfo   `json:"owner"`
	Pages      []Page   `json:"pages"`
	Subtitle   Subtitle `json:"subtitle"`
}

type Page struct {
	CID       int64  `json:"cid"`
	Page      int    `json:"page"`
	From      string `json:"from"`
	Part      string `json:"part"`
	Duration  int    `json:"duration"`
	Vid       string `json:"vid"`
	WebLink   string `json:"weblink"`
	Dimension struct {
		Width  int `json:"width"`
		Height int `json:"height"`
		Rotate int `json:"rotate"`
	} `json:"dimension"`
}

type Subtitle struct {
	List []SubtitleItem `json:"list"`
}

type SubtitleItem struct {
	LAN     string `json:"lan"`
	LANDoc  string `json:"lan_doc"`
	IsLock  bool   `json:"is_lock"`
	ID      int    `json:"id"`
	SubtitleURL string `json:"subtitle_url"`
}

type PlayURLResult struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    PlayURLData `json:"data"`
}

type PlayURLData struct {
	Quality    int         `json:"quality"`
	Format     string      `json:"format"`
	Timelength int         `json:"timelength"`
	AcceptDesc []string    `json:"accept_description"`
	AcceptQn   []int       `json:"accept_quality"`
	Dash       DashData    `json:"dash"`
	DURL       []DURLData  `json:"durl"`
	SupportFormats []SupportFormat `json:"support_formats"`
	HighFormat *SupportFormat `json:"high_format,omitempty"`
}

type DashData struct {
	Duration  float64   `json:"duration"`
	MinBuffer float64   `json:"minBufferTime"`
	MinBufferMs float64 `json:"min_buffer_time"`
	Video     []Stream  `json:"video"`
	Audio     []Stream  `json:"audio"`
	Dolby     DolbyInfo `json:"dolby"`
	Flac      FlacInfo  `json:"flac"`
}

type DolbyInfo struct {
	Type int `json:"type"`
}

type FlacInfo struct {
	Display bool `json:"display"`
}

type Stream struct {
	ID            int      `json:"id"`
	BaseURL       string   `json:"base_url"`
	BaseUrl       string   `json:"baseUrl"`
	BackupURL     []string `json:"backup_url"`
	BackupUrl     []string `json:"backupUrl"`
	Bandwidth     int      `json:"bandwidth"`
	Codecs        string   `json:"codecs"`
	Width         int      `json:"width"`
	Height        int      `json:"height"`
	FrameRate     string   `json:"frame_rate"`
	Sar           string   `json:"sar"`
	Size          int64    `json:"size"`
	Codeid        int      `json:"codeid"`
	Original      bool     `json:"original"`
}

type DURLData struct {
	Order      int      `json:"order"`
	Length     int      `json:"length"`
	Size       int64    `json:"size"`
	Ahead      string   `json:"ahead"`
	Vhead      string   `json:"vhead"`
	URL        string   `json:"url"`
	BackupURL  []string `json:"backup_url"`
	BackupUrl  []string `json:"backupUrl"`
}

type SupportFormat struct {
	Quality     int    `json:"quality"`
	Format      string `json:"format"`
	NewDesc     string `json:"new_description"`
	DisplayDesc string `json:"display_desc"`
	SupDesc     string `json:"sup_desc"`
	Codecs      []string `json:"codecs"`
}

type SelectedStream struct {
	Quality       int
	Format        string
	VideoURL      string
	AudioURL      string
	VideoBackup   []string
	AudioBackup   []string
	Width         int
	Height        int
	Codecs        string
	Bandwidth     int
	IsAkam        bool
	IsDash        bool
	FrameRate     string
}

func GetVideoInfo(ctx context.Context, bvid string) (*VideoInfo, error) {
	return GetVideoInfoWithCookies(ctx, bvid, 0, nil)
}

// videoRefParams builds the API query param for a video by bvid (preferred) or
// by numeric aid (fallback when bvid is empty — some search results carry no
// bvid, only aid).
func videoRefParams(bvid string, aid int64) map[string]string {
	if bvid != "" {
		return map[string]string{"bvid": bvid}
	}
	if aid > 0 {
		return map[string]string{"aid": strconv.FormatInt(aid, 10)}
	}
	return map[string]string{"bvid": bvid}
}

// GetVideoInfoWithCookies fetches video info (cid, pages) with the given
// cookie set; B站 increasingly requires a valid buvid/login session.
func GetVideoInfoWithCookies(ctx context.Context, bvid string, aid int64, cookies map[string]string) (*VideoInfo, error) {
	client := NewClientWithCookies(cookies)

	params := videoRefParams(bvid, aid)

	signedParams, err := WbiSignWithCookies(params, cookies)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse("https://api.bilibili.com/x/web-interface/wbi/view")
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
		Code int       `json:"code"`
		Data VideoInfo `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}

	if result.Code != 0 {
		return nil, &BiliError{Code: result.Code, Message: "获取视频信息失败"}
	}

	return &result.Data, nil
}

func GetPlayURL(ctx context.Context, bvid string, cid int64, qn int, fnval int, fourk int) (*PlayURLData, error) {
	return GetPlayURLWithCookies(ctx, bvid, 0, cid, qn, fnval, fourk, nil)
}

// GetPlayURLWithCookies fetches playable streams with the given cookie set.
// B站's playurl API returns no dash streams (and often -101/-404) without
// a valid buvid/login session, so apps should pass their cookies.
func GetPlayURLWithCookies(ctx context.Context, bvid string, aid int64, cid int64, qn int, fnval int, fourk int, cookies map[string]string) (*PlayURLData, error) {
	client := NewClientWithCookies(cookies)

	// Search results only carry a bvid/aid; resolve the first-page cid via
	// the view API when none was provided.
	if cid <= 0 {
		info, err := GetVideoInfoWithCookies(ctx, bvid, aid, cookies)
		if err != nil {
			return nil, fmt.Errorf("resolve cid for %s (aid %d): %w", bvid, aid, err)
		}
		cid = info.CID
	}

	refParams := videoRefParams(bvid, aid)
	params := map[string]string{
		"cid":      strconv.FormatInt(cid, 10),
		"qn":       strconv.Itoa(qn),
		"fnval":    strconv.Itoa(fnval),
		"fourk":    strconv.Itoa(fourk),
		"platform": "pc",
	}
	for k, v := range refParams {
		params[k] = v
	}

	signedParams, err := WbiSignWithCookies(params, cookies)
	if err != nil {
		return nil, err
	}

	u, _ := url.Parse("https://api.bilibili.com/x/player/wbi/playurl")
	q := u.Query()
	for k, v := range signedParams {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	resp, err := client.R().SetContext(ctx).Get(u.String())
	if err != nil {
		return nil, err
	}

	var result PlayURLResult
	if err := parseJSON(resp.Body(), &result); err != nil {
		return nil, err
	}

	if result.Code != 0 {
		return nil, &BiliError{Code: result.Code, Message: result.Message}
	}

	return &result.Data, nil
}

func SelectStream(data *PlayURLData, preferQuality int, preferCodec string, allowAkam bool) (*SelectedStream, error) {
	if data.Dash.Video != nil && len(data.Dash.Video) > 0 {
		return selectDashStream(data, preferQuality, preferCodec, allowAkam)
	}
	return selectDurlStream(data, preferQuality, allowAkam)
}

// FastProbe does a ranged GET (first 2KB) of a stream URL to check whether it
// is currently reachable (200/206) without downloading the whole file. Used to
// validate candidate video/audio streams before handing them to the player,
// so a dead/expired URL is detected up front instead of surfacing as "video
// but no audio" or an endless load.
func FastProbe(ctx context.Context, urlStr string) bool {
	if urlStr == "" {
		return false
	}
	client := NewClient()
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := client.R().
		SetContext(probeCtx).
		SetHeader("Range", "bytes=0-2047").
		Get(urlStr)
	if err != nil {
		return false
	}
	return resp.StatusCode() == http.StatusOK || resp.StatusCode() == http.StatusPartialContent
}

func selectDashStream(data *PlayURLData, preferQuality int, preferCodec string, allowAkam bool) (*SelectedStream, error) {
	videos := data.Dash.Video
	audios := data.Dash.Audio

	if len(videos) == 0 {
		return nil, fmt.Errorf("no video streams")
	}

	sort.Slice(videos, func(i, j int) bool {
		return streamPriority(videos[i], preferQuality, preferCodec, allowAkam) < streamPriority(videos[j], preferQuality, preferCodec, allowAkam)
	})

	bestVideo := videos[0]

	var bestAudio Stream
	if len(audios) > 0 {
		sort.Slice(audios, func(i, j int) bool {
			return audios[i].Bandwidth > audios[j].Bandwidth
		})
		bestAudio = audios[0]
	}

	videoURL := bestVideo.BaseURL
	if videoURL == "" {
		videoURL = bestVideo.BaseUrl
	}
	videoBackup := bestVideo.BackupURL
	if len(videoBackup) == 0 {
		videoBackup = bestVideo.BackupUrl
	}

	audioURL := bestAudio.BaseURL
	if audioURL == "" {
		audioURL = bestAudio.BaseUrl
	}
	audioBackup := bestAudio.BackupURL
	if len(audioBackup) == 0 {
		audioBackup = bestAudio.BackupUrl
	}

	isAkam := strings.Contains(videoURL, "akam") || strings.Contains(videoURL, "akama")

	return &SelectedStream{
		Quality:     bestVideo.ID,
		Format:      "dash",
		VideoURL:    videoURL,
		AudioURL:    audioURL,
		VideoBackup: videoBackup,
		AudioBackup: audioBackup,
		Width:       bestVideo.Width,
		Height:      bestVideo.Height,
		Codecs:      bestVideo.Codecs,
		Bandwidth:   bestVideo.Bandwidth,
		IsAkam:      isAkam,
		IsDash:      true,
		FrameRate:   bestVideo.FrameRate,
	}, nil
}

func selectDurlStream(data *PlayURLData, preferQuality int, allowAkam bool) (*SelectedStream, error) {
	if len(data.DURL) == 0 {
		return nil, fmt.Errorf("no durl streams")
	}

	sort.Slice(data.DURL, func(i, j int) bool {
		return data.DURL[i].Order < data.DURL[j].Order
	})

	best := data.DURL[0]
	isAkam := strings.Contains(best.URL, "akam") || strings.Contains(best.URL, "akama")

	return &SelectedStream{
		Quality:     preferQuality,
		Format:      "flv/hls",
		VideoURL:    best.URL,
		VideoBackup: best.BackupURL,
		AudioBackup: best.BackupUrl,
		IsAkam:      isAkam,
		IsDash:      false,
	}, nil
}

func streamPriority(s Stream, preferQuality int, preferCodec string, allowAkam bool) int {
	priority := 0

	isAkam := strings.Contains(s.BaseURL, "akam") || strings.Contains(s.BaseURL, "akama") ||
		strings.Contains(s.BaseUrl, "akam") || strings.Contains(s.BaseUrl, "akama")

	if isAkam {
		if allowAkam {
			priority -= 5000
		} else {
			priority += 10000
		}
	}

	if preferCodec == "av01" && strings.Contains(strings.ToLower(s.Codecs), "av01") {
		priority -= 100
	} else if preferCodec == "hev1" && strings.Contains(strings.ToLower(s.Codecs), "hev1") {
		priority -= 50
	}

	heightDiff := preferQuality*10 - s.Height
	if heightDiff > 0 {
		priority += heightDiff * 10
	} else {
		priority += heightDiff * 5
	}

	priority -= s.Bandwidth / 10000

	fps := parseFPS(s.FrameRate)
	if fps > 60 {
		priority += 1000
	}

	return priority
}

func parseFPS(frameRate string) float64 {
	parts := strings.Split(frameRate, "/")
	if len(parts) == 2 {
		num, _ := strconv.ParseFloat(parts[0], 64)
		den, _ := strconv.ParseFloat(parts[1], 64)
		if den != 0 {
			return num / den
		}
	}
	val, _ := strconv.ParseFloat(frameRate, 64)
	return val
}

func GetSubtitle(ctx context.Context, cid int64, lan string) (string, error) {
	client := NewClient()

	params := map[string]string{
		"cid": strconv.FormatInt(cid, 10),
	}

	signedParams, err := WbiSign(params)
	if err != nil {
		return "", err
	}

	u, _ := url.Parse("https://api.bilibili.com/x/player/wbi/v2")
	q := u.Query()
	for k, v := range signedParams {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	resp, err := client.R().SetContext(ctx).Get(u.String())
	if err != nil {
		return "", err
	}

	var result struct {
		Code int `json:"code"`
		Data struct {
			Subtitle Subtitle `json:"subtitle"`
		} `json:"data"`
	}
	if err := parseJSON(resp.Body(), &result); err != nil {
		return "", err
	}

	if result.Code != 0 {
		return "", &BiliError{Code: result.Code, Message: "获取字幕失败"}
	}

	for _, sub := range result.Data.Subtitle.List {
		if sub.LAN == lan || sub.LANDoc == lan {
			subResp, err := client.R().SetContext(ctx).Get(sub.SubtitleURL)
			if err != nil {
				return "", err
			}
			return string(subResp.Body()), nil
		}
	}

	return "", nil
}