package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"biligo/internal/bili"
	"biligo/internal/config"
	"biligo/internal/mpv"
	"biligo/internal/storage"
)

type PlaybackMode int

const (
	PlaybackInternal PlaybackMode = iota
	PlaybackExternalMPV
)

// biliBrowserUA mirrors the headers internal/bili.NewClientWithCookies sends.
// B站's CDN-gated DASH streams need a browser-like UA + Referer to download.
const biliBrowserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
const biliReferer = "https://www.bilibili.com"

type PlayerService struct {
	mpv             *mpv.MPV
	currentURL      string
	currentBVID     string
	currentCID      int64
	currentPage     int
	originPage      string
	playbackMode    PlaybackMode
	externalCmd     *exec.Cmd
	streamIdx       int
	streamList      []bili.SelectedStream
	audioCandidates []bili.Stream
	cdAttempts      int
	lastError       error
	// playMu serializes access to the shared playback state (streamList,
	// streamIdx, cdAttempts, mpv handle, externalCmd). Without it, a second
	// Play (user clicks another video while the first is still in its retry
	// loop) races the first on that state and panics with "index out of
	// range". Held for the duration of Play and Stop.
	playMu sync.Mutex
	// mainHWND is the native handle of the app's main window (from
	// mygo.Window.NativeHandle). It is the owner of the internal mpv window,
	// so SetWindowPos keeps the player inside the app.
	mainHWND uintptr
	// Video-area fractions (of the main client) reported by JS, so the mpv
	// window aligns to the exact #playerVideo region instead of the app center.
	videoAreaFx, videoAreaFy, videoAreaFw, videoAreaFh float64
	videoAreaSet                                       bool
	// embedFollow + embedFollowMu manage the background loop that keeps the
	// mpv window tracking the app (repositioning when the app moves).
	embedFollowMu  sync.Mutex
	embedFollow    bool
	embedFollowGen int
	// mpvFullscreen is true while the internal mpv window covers the whole
	// screen (not just the app's video area). Guarded by embedFollowMu; the
	// follow loop must not pull the window back while it is set.
	mpvFullscreen bool
	// playGen increments on every Play start and on Stop. embedNow captures
	// the gen at spawn; if gen mismatches before/after embedding, we abort
	// and close any stray window. This prevents a stale embedNow from
	// re-showing the mpv window after Stop.
	playGen uint64
	// page is the webview page; an ESC pressed while the native mpv window has
	// focus is forwarded here as JS closePlayer().
	page *mygo.Page
	// uiPlayerOpen tracks whether the app's player overlay is visible so a
	// stray mpv key event cannot close an unrelated view.
	uiPlayerOpen bool
}

// SetPage stores the webview page used to forward native mpv key events.
func (p *PlayerService) SetPage(page *mygo.Page) {
	p.page = page
}

func NewPlayerService() (*PlayerService, error) {
	cfg, _ := config.Load()
	// The internal mpv handle is created lazily (see ensureMPV) so that
	// external-player mode never spins up the internal player.
	return &PlayerService{
		playbackMode: parsePlaybackMode(cfg.PlaybackMode),
	}, nil
}

// ensureMPV creates and configures the internal mpv handle on first use.
// B站's CDN requires a browser-like User-Agent and Referer or the stream
// download is rejected.
func (p *PlayerService) ensureMPV() (*mpv.MPV, error) {
	if p.mpv != nil {
		return p.mpv, nil
	}
	m, err := mpv.Create()
	if err != nil {
		return nil, err
	}
	cfg, _ := config.Load()
	// libmpv: ALL options must be set BEFORE mpv_initialize — options set
	// after init are silently ignored. The option set mirrors BiliFlow's
	// proven internal-player config for this minimal libmpv-2.dll. Unknown
	// options (e.g. ytdl on a build without the hook) are harmless: errors
	// are ignored below.
	_ = m.SetOptionString("vo", cfg.VORenderer)
	// GPU hardware decoding, chosen in Settings (mildest rung first). An
	// invalid value is rejected by SetOptionString (error ignored) and mpv
	// then keeps its default behaviour.
	hwdec := cfg.Hwdec
	if hwdec == "" {
		hwdec = "d3d11va-copy"
	}
	_ = m.SetOptionString("hwdec", hwdec)
	_ = m.SetOptionFlag("keep-open", true)
	_ = m.SetOptionFlag("idle", true)
	_ = m.SetOptionFlag("input-default-bindings", true)
	_ = m.SetOptionFlag("input-vo-keyboard", true)
	_ = m.SetOptionFlag("osc", true)
	// Hide the OSC's window-control (min/max/close) buttons in the top-right —
	// the close "×" overlapped the app's own close button. The app provides
	// its own controls, so the native window needs no title-bar chrome.
	_ = m.SetOptionString("osc-window-controls", "no")
	_ = m.SetOptionString("user-agent", biliBrowserUA)
	_ = m.SetOptionString("referrer", biliReferer)
	// Volume/mute are options and must be set before mpv_initialize; setting
	// them only via runtime commands let a stale volume (e.g. a saved 0) win
	// after the first file load, leaving the player silent.
	_ = m.SetOptionString("volume", strconv.FormatFloat(cfg.Volume, 'f', -1, 64))
	_ = m.SetOptionFlag("mute", false)
	// The full-featured build's ytdl_hook pre-probes URLs WITHOUT a Referer;
	// B站's CDN then 403s and loadfile is aborted. Disable it (no-op on a
	// minimal build that lacks the hook).
	_ = m.SetOptionString("ytdl", "no")
	// Resilience: reconnect on stream drops, a bigger demux buffer, WASAPI.
	_ = m.SetOptionString("stream-lavf-o", "reconnect=1,reconnect_streamed=1,reconnect_delay_max=5")
	_ = m.SetOptionString("demuxer-max-bytes", "50MiB")
	_ = m.SetOptionString("ao", "wasapi")
	// Windowing: give the internal player its own window that we then embed
	// inside the app (force_window + a FIXED title so FindWindowW can locate
	// it without an EnumWindows callback). See embed_windows.go. ontop stays
	// OFF during normal playback so other app windows can cover the video;
	// fullscreen raises it to the topmost band explicitly.
	_ = m.SetOptionString("force-window", "yes")
	_ = m.SetOptionString("ontop", "no")
	_ = m.SetOptionString("title", mpvWindowTitle)
	if err := m.Initialize(); err != nil {
		m.Destroy()
		return nil, err
	}
	// Disable mpv's own double-click → fullscreen (default MBTN_LEFT_DBL = cycle fullscreen).
	// We manage fullscreen ourselves; this avoids the mpv window fighting our follow-loop.
	_ = m.Command("keybind", "MBTN_LEFT_DBL", "ignore")
	// Forward ESC from the native mpv window to Go (which calls the UI's
	// closePlayer) — the mpv window can take focus even with WS_EX_NOACTIVATE,
	// in which case the webview never sees the keypress.
	_ = m.Command("keybind", "ESC", "script-message biligo-escape")
	_ = m.Command("keybind", "q", "ignore")
	_ = m.Command("keybind", "f", "ignore")
	// Runtime properties are allowed after init.
	_ = m.Command("set", "mute", "no")
	_ = m.SetVolume(cfg.Volume)
	// Input bindings (commands, so post-init). A mouse click on the mpv
	// window toggles pause/play; the left/right arrow keys seek ±10s — the
	// same UX as BiliFlow's internal player.
	_ = m.Command("keybind", "MBTN_LEFT", "cycle pause")
	_ = m.Command("keybind", "LEFT", "seek -10")
	_ = m.Command("keybind", "RIGHT", "seek 10")
	go p.watchMPVEvents(m)
	p.mpv = m
	return m, nil
}

// watchMPVEvents listens for script-messages from mpv key bindings. ESC in the
// native window is forwarded to the UI so it closes the player and returns to
// the film list even when the webview does not have keyboard focus.
func (p *PlayerService) watchMPVEvents(m *mpv.MPV) {
	for {
		ev := m.WaitEvent(0.5)
		if ev == nil {
			continue
		}
		if ev.Type() == mpv.EventShutdown {
			return
		}
		if ev.Type() != mpv.EventClientMessage {
			continue
		}
		args := ev.ClientMessageArgs()
		if len(args) == 0 || args[0] != "biligo-escape" {
			continue
		}
		p.embedFollowMu.Lock()
		open := p.uiPlayerOpen
		p.embedFollowMu.Unlock()
		if !open || p.page == nil {
			continue
		}
		if _, err := p.page.Eval("if (window.closePlayer) window.closePlayer();"); err != nil {
			log.Printf("[player] failed to forward ESC to UI: %v", err)
		}
	}
}

func parsePlaybackMode(s string) PlaybackMode {
	switch s {
	case "mpv", "vlc": // "vlc" is legacy (VLC was removed); fall back to mpv.
		return PlaybackExternalMPV
	default:
		return PlaybackInternal
	}
}

func (p *PlayerService) SetPlaybackMode(mode PlaybackMode) {
	p.playbackMode = mode
}

// SetMainHWND records the app's main window handle so the internal mpv
// (force_window) can be owned + positioned inside it. Called once after the
// window is created.
func (p *PlayerService) SetMainHWND(h uintptr) {
	p.mainHWND = h
}

// EmbedVideoArea is called by the JS with the #playerVideo region as FRACTIONS
// of the app's client area (fx,fy,fw,fh in [0,1]). It stores the region and
// (re)starts the background loop that keeps the mpv window aligned to it — and
// tracking the app as it moves.
func (p *PlayerService) EmbedVideoArea(fx, fy, fw, fh float64) {
	p.embedFollowMu.Lock()
	p.videoAreaFx, p.videoAreaFy, p.videoAreaFw, p.videoAreaFh = fx, fy, fw, fh
	p.videoAreaSet = true
	if !p.embedFollow {
		p.embedFollow = true
		p.embedFollowGen++
		gen := p.embedFollowGen
		mainHWND := p.mainHWND
		go p.embedFollowLoop(gen, mainHWND)
	}
	p.embedFollowMu.Unlock()
}

// currentVideoArea returns the target rect for the mpv window: the whole
// screen while fullscreen, otherwise the JS-reported #playerVideo region (or
// the fallback). Callers must hold embedFollowMu.
func (p *PlayerService) currentPlayGen() uint64 {
	p.embedFollowMu.Lock()
	defer p.embedFollowMu.Unlock()
	return p.playGen
}

// currentVideoArea returns the target rect for the mpv window: the whole
// screen while fullscreen, otherwise the JS-reported #playerVideo region (or
// the fallback). Callers must hold embedFollowMu.
func (p *PlayerService) currentVideoArea(mainHWND, hwnd uintptr) (int32, int32, int32, int32) {
	if p.mpvFullscreen {
		return fullscreenScreen(hwnd, mainHWND)
	}
	if p.videoAreaSet {
		return videoAreaScreen(mainHWND, p.videoAreaFx, p.videoAreaFy, p.videoAreaFw, p.videoAreaFh)
	}
	return videoRegionScreen(mainHWND)
}

// embedFollowLoop repositions the mpv window to the stored video area (or the
// fullscreen rect while fullscreen) on a timer, so it stays put when the app
// moves/resizes.
func (p *PlayerService) embedFollowLoop(gen int, mainHWND uintptr) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		<-ticker.C
		p.embedFollowMu.Lock()
		if gen != p.embedFollowGen || !p.embedFollow {
			p.embedFollowMu.Unlock()
			return
		}
		hwnd := findMPVWindow()
		left, top, w, h := p.currentVideoArea(mainHWND, hwnd)
		full := p.mpvFullscreen
		p.embedFollowMu.Unlock()
		if hwnd != 0 {
			repositionMPVWindow(hwnd, left, top, w, h, full)
		}
	}
}

func (p *PlayerService) Play(ctx context.Context, bvid string, aid, cid int64, page int) error {
	// Serialize: a second Play (user clicked another video) must not race the
	// first one's retry loop on the shared playback state. Holding playMu for
	// the whole Play also means a new Play waits for an in-flight one to
	// settle, which is what cleanly replaces it instead of corrupting state.
	p.playMu.Lock()
	defer p.playMu.Unlock()

	t0 := time.Now()

	// Increment playGen so any in-flight embedNow from a previous Play aborts.
	p.embedFollowMu.Lock()
	p.playGen++
	p.embedFollowMu.Unlock()

	// Kill any previous external mpv.exe so consecutive Plays don't stack up
	// player processes. The internal handle is reused via loadfile/replace.
	if p.externalCmd != nil && p.externalCmd.Process != nil {
		_ = p.externalCmd.Process.Kill()
	}
	p.externalCmd = nil

	cfg, _ := config.Load()
	cookies := buildCookies(cfg)

	// Search results may carry only a bvid or only an aid. Resolve the cid
	// (and the requested page's cid) via the view API when none was given.
	if (bvid != "" || aid > 0) && cid <= 0 {
		if info, err := bili.GetVideoInfoWithCookies(ctx, bvid, aid, cookies); err == nil {
			cid = info.CID
			if page > 0 && page-1 < len(info.Pages) {
				cid = info.Pages[page-1].CID
			}
		}
	}

	p.currentBVID = bvid
	p.currentCID = cid
	p.currentPage = page
	p.originPage = fmt.Sprintf("https://www.bilibili.com/video/%s", bvid)
	p.streamIdx = 0
	p.cdAttempts = 0

	// Target free-tier quality by default: don't request 4K (fourk) unless the
	// user explicitly asks for a premium quality (>= 118). Free accounts
	// typically top out at 1080P, so cap there to keep streams light and
	// decodable.
	fourk := 0
	if cfg.PreferQuality >= 118 {
		fourk = 1
	}
	mode := parsePlaybackMode(cfg.PlaybackMode)
	p.playbackMode = mode

	// Bounded auto-retry: each attempt fetches a FRESH URL and tries a
	// different audio candidate, so an intermittent "no audio" / dead-CDN
	// situation (where a manual replay would have worked) is recovered
	// proactively instead of leaving the user to retry.
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		playData, err := bili.GetPlayURLWithCookies(ctx, bvid, aid, cid, cfg.PreferQuality, 4048, fourk, cookies)
		if err != nil {
			lastErr = err
			if isUnavailableVideo(err) {
				break // video doesn't exist / was removed — retrying won't help
			}
			time.Sleep(400 * time.Millisecond)
			continue
		}

		sl, err := p.buildStreamList(playData, cfg)
		if err != nil || len(sl) == 0 {
			if err == nil {
				err = fmt.Errorf("no playable streams")
			}
			lastErr = err
			break
		}
		p.streamList = sl
		p.streamIdx = 0
		log.Printf("[player] stream list built in %s (%d streams)", time.Since(t0), len(sl))

		// Probe & pick a reachable video + audio; on retry N, skip the first
		// N audio candidates so we try a different (likely working) stream.
		if err := p.verifyStream(ctx, attempt); err != nil {
			lastErr = err
			continue
		}
		if err := p.playCurrentStream(ctx); err != nil {
			lastErr = err
			continue
		}
		if mode == PlaybackInternal {
			p.embedFollowMu.Lock()
			p.uiPlayerOpen = true
			p.embedFollowMu.Unlock()
		}
		return nil
	}

	if lastErr != nil && isUnavailableVideo(lastErr) {
		return fmt.Errorf("影片無效或已被移除（B站 404）")
	}
	return lastErr
}

func (p *PlayerService) buildStreamList(data *bili.PlayURLData, cfg *config.Config) ([]bili.SelectedStream, error) {
	var streams []bili.SelectedStream

	// DASH only: each video stream is video-only and is combined with a
	// separate audio stream at play time. DURL (combined low-res) is
	// intentionally not used so we can keep the highest available
	// resolution.
	if data.Dash.Video != nil && len(data.Dash.Video) > 0 {
		// Store every available audio stream. Prefer a non-Akamai (Tencent)
		// provider: Akamai-gated audio is frequently rejected (403) by the
		// external mpv, which is the "video plays but no sound" case. Among
		// the preferred provider, highest bitrate first.
		p.audioCandidates = append([]bili.Stream{}, data.Dash.Audio...)
		if len(p.audioCandidates) > 0 {
			sort.SliceStable(p.audioCandidates, func(i, j int) bool {
				ai, aj := isAkamStream(p.audioCandidates[i]), isAkamStream(p.audioCandidates[j])
				if ai != aj {
					return !ai
				}
				return p.audioCandidates[i].Bandwidth > p.audioCandidates[j].Bandwidth
			})
		}
		// A DASH video may have no audio track (rare). Guard the index so we
		// play video-only instead of panicking with "index out of range [0]
		// with length 0" (the crash seen on a second Play while a prior
		// handle was still alive).
		var topAudio bili.Stream
		if len(p.audioCandidates) > 0 {
			topAudio = p.audioCandidates[0]
		}

		for _, v := range data.Dash.Video {
			stream, err := bili.SelectStream(&bili.PlayURLData{
				Dash: bili.DashData{
					Video: []bili.Stream{v},
					Audio: []bili.Stream{topAudio},
				},
			}, cfg.PreferQuality, cfg.PreferCodec, cfg.AllowAkam)
			if err == nil {
				streams = append(streams, *stream)
			}
		}
		// Free-tier target: cap at 1080P. Keep only streams of 1080P or below
		// (skip 2K/4K, which need a premium account and are heavier). If a
		// video has nothing at or below 1080P, fall back to its highest.
		capped := make([]bili.SelectedStream, 0, len(streams))
		for _, s := range streams {
			if s.Height <= 1080 {
				capped = append(capped, s)
			}
		}
		if len(capped) > 0 {
			streams = capped
		}

		// Highest resolution first (up to the cap); within the same resolution
		// prefer the most universally decodable codec (H.264 > HEVC > AV1) so
		// the chosen stream plays on the bundled (possibly minimal) libmpv.
		sort.SliceStable(streams, func(i, j int) bool {
			if streams[i].Height != streams[j].Height {
				return streams[i].Height > streams[j].Height
			}
			return codecCompatRank(streams[i].Codecs) < codecCompatRank(streams[j].Codecs)
		})

		// Give every stream the full set of alternate audio URLs (different
		// bitrates/CDNs) so a runtime fallback can switch to a working one if
		// the chosen audio fails — a key fix for intermittent "no sound".
		var altAudio []string
		for _, a := range p.audioCandidates {
			if u := a.BaseURL; u != "" {
				altAudio = append(altAudio, u)
			}
			if u := a.BaseUrl; u != "" {
				altAudio = append(altAudio, u)
			}
		}
		for i := range streams {
			streams[i].AudioBackup = append([]string{}, altAudio...)
		}
	}

	return streams, nil
}

// verifyStream probes candidate streams and points streamIdx at the highest-
// resolution video that is actually reachable, paired with a reachable audio.
// audioOffset skips the first N audio candidates so a retry tries a different
// (likely working) stream. It probes incrementally (top video first, stop at
// the first reachable one) so it is fast.
func (p *PlayerService) verifyStream(ctx context.Context, audioOffset int) error {
	if len(p.streamList) == 0 {
		return fmt.Errorf("no streams")
	}

	// Find a reachable audio stream, skipping the first audioOffset candidates
	// (used on retries to try a different stream / CDN).
	audioURL := findProbedURL(ctx, p.audioCandidates, audioOffset)

	// Walk the video list (highest resolution first) to the first reachable
	// one; down-shift only when a higher resolution's URL is dead.
	for i, s := range p.streamList {
		if u := probeVideo(ctx, s); u != "" {
			s.VideoURL = u
			s.AudioURL = audioURL
			p.streamList[i] = s
			p.streamIdx = i
			return nil
		}
	}

	// No video URL probed reachable: still use the top stream with the best
	// audio so the user isn't stuck; runtime fallback (tryNextStream) retries.
	p.streamList[0].AudioURL = audioURL
	p.streamIdx = 0
	return nil
}

func probeVideo(ctx context.Context, s bili.SelectedStream) string {
	if bili.FastProbe(ctx, s.VideoURL) {
		return s.VideoURL
	}
	for _, b := range s.VideoBackup {
		if bili.FastProbe(ctx, b) {
			return b
		}
	}
	return ""
}

// isAkamStream reports whether a stream's URLs are served by the Akamai CDN
// (bilivideo/akam), which is more likely to reject the external player.
func isAkamStream(s bili.Stream) bool {
	for _, u := range []string{s.BaseURL, s.BaseUrl} {
		lu := strings.ToLower(u)
		if strings.Contains(lu, "akam") || strings.Contains(lu, "akama") {
			return true
		}
	}
	return false
}

// codecCompatRank orders codecs by how universally decodable they are:
// H.264 (0, most compatible) < HEVC (1) < AV1 (2, least compatible on
// minimal libmpv builds). Lower rank is preferred.
func codecCompatRank(codecs string) int {
	c := strings.ToLower(codecs)
	switch {
	case strings.Contains(c, "avc1") || strings.Contains(c, "h264"):
		return 0
	case strings.Contains(c, "av01") || strings.Contains(c, "av1"):
		return 2
	default:
		return 1
	}
}

// findProbedURL returns the first reachable URL among the candidate audio
// streams (and their backup URLs), skipping the first `offset` candidates so
// a retry can try a different stream/CDN. May be empty if none are reachable.
func findProbedURL(ctx context.Context, audios []bili.Stream, offset int) string {
	for idx := offset; idx < len(audios); idx++ {
		a := audios[idx]
		if u := a.BaseURL; u != "" && bili.FastProbe(ctx, u) {
			return u
		}
		if u := a.BaseUrl; u != "" && bili.FastProbe(ctx, u) {
			return u
		}
		for _, b := range a.BackupURL {
			if bili.FastProbe(ctx, b) {
				return b
			}
		}
		for _, b := range a.BackupUrl {
			if bili.FastProbe(ctx, b) {
				return b
			}
		}
	}
	return ""
}

// isUnavailableVideo reports whether an error means the video itself is gone
// (B站 -404 "啥都木有"), so retrying the same video is pointless.
func isUnavailableVideo(err error) bool {
	if err == nil {
		return false
	}
	var be *bili.BiliError
	if errors.As(err, &be) && (be.Code == -404 || be.Code == 404) {
		return true
	}
	return strings.Contains(err.Error(), "啥都") || strings.Contains(err.Error(), "-404")
}

func (p *PlayerService) playCurrentStream(ctx context.Context) error {
	if p.streamIdx >= len(p.streamList) {
		return fmt.Errorf("exhausted all streams, last error: %v", p.lastError)
	}

	stream := p.streamList[p.streamIdx]
	p.currentURL = stream.VideoURL

	var err error
	switch p.playbackMode {
	case PlaybackInternal:
		err = p.playInternal(stream)
	case PlaybackExternalMPV:
		err = p.playExternal("mpv", stream)
	}

	if err != nil {
		p.lastError = err
		return p.tryNextStream(ctx)
	}

	p.cdAttempts = 0
	return nil
}

func (p *PlayerService) playInternal(stream bili.SelectedStream) error {
	m, err := p.ensureMPV()
	if err != nil {
		return err
	}
	// Re-apply the saved (audible) volume on every new video: mpv keeps
	// properties across loadfile, so a previous mute/0 volume must not carry
	// over into the next playback.
	cfg, _ := config.Load()
	_ = m.Command("set", "mute", "no")
	_ = m.SetVolume(cfg.Volume)
	if stream.IsDash && stream.AudioURL != "" {
		// Load the video first, then attach the separate DASH audio track via
		// audio-add. Passing "audio-file" as an inline argument to loadfile is
		// rejected by mpv_command (loadfile only takes <file> <behavior>) and
		// was the "command failed" that broke every DASH stream.
		t0 := time.Now()
		if err := m.Command("loadfile", stream.VideoURL, "replace"); err != nil {
			return err
		}
		// Wait for mpv to leave idle (demuxer started) so audio-add attaches to
		// the loading file instead of a no-op. Previously a fixed 1.5s sleep —
		// this returns as soon as mpv is ready (usually ~100-300ms).
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			idle, err := m.GetPropertyFlag("idle")
			if err == nil && !idle {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		gen := p.currentPlayGen()
		go p.embedNow(gen)
		if err := m.Command("audio-add", stream.AudioURL, "select"); err != nil {
			return err
		}
		log.Printf("[player] stream ready in %s", time.Since(t0))
		// Log hwdec status a few seconds later for verification.
		go func(mp *mpv.MPV) {
			time.Sleep(3 * time.Second)
			if v, err := mp.GetPropertyString("hwdec-current"); err == nil {
				log.Printf("[player] hwdec-current=%s", v)
			}
		}(m)
		return nil
	}
	if err := m.Play(stream.VideoURL); err != nil {
		return err
	}
	gen := p.currentPlayGen()
	go p.embedNow(gen)
	return nil
}

// embedNow positions the mpv window at the reported video area (or the whole
// screen if we were left fullscreen), reading the fractions under the follow
// lock. If the playGen has changed (new Play or Stop), we abort and clean up.
func (p *PlayerService) embedNow(gen uint64) {
	p.embedFollowMu.Lock()
	if gen != p.playGen {
		p.embedFollowMu.Unlock()
		return
	}
	set := p.videoAreaSet
	fx, fy, fw, fh := p.videoAreaFx, p.videoAreaFy, p.videoAreaFw, p.videoAreaFh
	full := p.mpvFullscreen
	p.embedFollowMu.Unlock()
	mainHWND := p.mainHWND
	if !embedMPVWindow(mainHWND, set, fx, fy, fw, fh) {
		return
	}
	// Post-check: if a Stop/new Play happened while we were embedding, clean up.
	p.embedFollowMu.Lock()
	stale := gen != p.playGen
	p.embedFollowMu.Unlock()
	if stale {
		hideMPVWindow()
		return
	}
	if full {
		if hwnd := findMPVWindow(); hwnd != 0 {
			fullscreenMPVWindow(hwnd, mainHWND)
		}
	}
}

func (p *PlayerService) playExternal(playerName string, stream bili.SelectedStream) error {
	cfg, _ := config.Load()
	// Use the path saved for this external player; fall back to the generic
	// player_path, then to auto-detection.
	playerPath := cfg.MpvPath
	if playerPath == "" {
		playerPath = cfg.PlayerPath
	}
	// No usable absolute path configured (empty, or a bare name that isn't
	// on PATH): auto-detect the installed player location.
	if bare := playerPath == "" || (!strings.ContainsRune(playerPath, '\\') && !strings.ContainsRune(playerPath, '/')); bare {
		if found, err := FindPlayerExecutable(playerName); err == nil {
			playerPath = found
		} else if playerPath == "" {
			playerPath = playerName
		}
	}

	// B站's DASH/segmented URLs are CDN-gated: a bare fetch with no Referer /
	// User-Agent is rejected. Tell mpv to send the same browser headers the
	// in-app client uses, otherwise the stream won't load. --user-agent and
	// --referrer apply to every HTTP request in the instance (including the
	// separate --audio-file fetch).
	args := []string{
		"--user-agent=" + biliBrowserUA,
		"--referrer=" + biliReferer,
	}
	if cfg.PlayerArgs != "" {
		args = append(args, strings.Fields(cfg.PlayerArgs)...)
	}
	args = append(args, stream.VideoURL)
	if stream.IsDash && stream.AudioURL != "" {
		args = append(args, "--audio-file="+stream.AudioURL)
	}

	cmd := exec.Command(playerPath, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	p.externalCmd = cmd

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start %s at %q: %w", playerName, playerPath, err)
	}
	return nil
}

func (p *PlayerService) tryNextStream(ctx context.Context) error {
	// Defensive: stop rotating once we run past the last stream. This is the
	// same guard playCurrentStream does; missing it here let a race (or a
	// stale streamIdx) index past the end of streamList → "index out of
	// range" panic that took down the whole app.
	if p.streamIdx >= len(p.streamList) {
		return fmt.Errorf("exhausted all streams, last error: %v", p.lastError)
	}
	stream := p.streamList[p.streamIdx]

	if len(stream.VideoBackup) > 0 && p.cdAttempts < 3 {
		p.currentURL = stream.VideoBackup[p.cdAttempts%len(stream.VideoBackup)]
		p.cdAttempts++
		time.Sleep(time.Duration(p.cdAttempts) * 500 * time.Millisecond)
		return p.playCurrentStream(ctx)
	}

	if len(stream.AudioBackup) > 0 && p.cdAttempts < 3 {
		p.cdAttempts++
		// Actually switch to the next alternate audio URL (different
		// bitrate/CDN) — retrying the same URL won't fix "no sound".
		s := p.streamList[p.streamIdx]
		s.AudioURL = stream.AudioBackup[(p.cdAttempts-1)%len(stream.AudioBackup)]
		p.streamList[p.streamIdx] = s
		time.Sleep(time.Duration(p.cdAttempts) * 500 * time.Millisecond)
		return p.playCurrentStream(ctx)
	}

	p.streamIdx++
	p.cdAttempts = 0
	return p.playCurrentStream(ctx)
}

func (p *PlayerService) PlayURL(ctx context.Context, url string) error {
	p.currentURL = url
	switch p.playbackMode {
	case PlaybackInternal:
		m, err := p.ensureMPV()
		if err != nil {
			return err
		}
		return m.Play(url)
	case PlaybackExternalMPV:
		return p.playExternal("mpv", bili.SelectedStream{VideoURL: url})
	}
	return nil
}

func (p *PlayerService) Pause(ctx context.Context) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.Pause()
		}
	case PlaybackExternalMPV:
		if p.externalCmd != nil && p.externalCmd.Process != nil {
			return p.externalCmd.Process.Signal(os.Interrupt)
		}
	}
	return nil
}

func (p *PlayerService) Resume(ctx context.Context) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.Resume()
		}
	}
	return nil
}

func (p *PlayerService) TogglePause(ctx context.Context) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.TogglePause()
		}
	}
	return nil
}

func (p *PlayerService) Seek(ctx context.Context, seconds float64) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.Seek(seconds, "relative")
		}
	}
	return nil
}

func (p *PlayerService) SetVolume(ctx context.Context, volume float64) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.SetVolume(volume)
		}
	}
	return nil
}

// SetSpeed sets the playback rate (e.g. 0.8, 1.0, 1.25, 1.5). Internal only:
// the external mpv.exe is a detached process with no control channel.
func (p *PlayerService) SetSpeed(ctx context.Context, rate float64) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.SetSpeed(rate)
		}
	}
	return nil
}

// SetAudioDelay sets the audio delay in seconds (positive = audio later).
// Internal only; mpv's audio-delay property takes seconds.
func (p *PlayerService) SetAudioDelay(ctx context.Context, delay float64) error {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			return p.mpv.SetAudioDelay(delay)
		}
	}
	return nil
}

// ToggleFullscreen toggles the internal mpv window between the app's video
// area and covering the ENTIRE screen (monitor bounds, taskbar included).
// Returns the new fullscreen state so the UI can update the button.
func (p *PlayerService) ToggleFullscreen(ctx context.Context) (bool, error) {
	switch p.playbackMode {
	case PlaybackInternal:
		hwnd := findMPVWindow()
		if hwnd == 0 {
			// Window not created yet (playback still starting): report the
			// current state without flipping the flag.
			p.embedFollowMu.Lock()
			full := p.mpvFullscreen
			p.embedFollowMu.Unlock()
			return full, nil
		}
		p.embedFollowMu.Lock()
		p.mpvFullscreen = !p.mpvFullscreen
		full := p.mpvFullscreen
		p.embedFollowMu.Unlock()

		if full {
			fullscreenMPVWindow(hwnd, p.mainHWND)
		} else {
			p.embedFollowMu.Lock()
			left, top, w, h := p.currentVideoArea(p.mainHWND, hwnd)
			p.embedFollowMu.Unlock()
			repositionMPVWindow(hwnd, left, top, w, h, false)
		}
		return full, nil
	}
	return false, nil
}

func (p *PlayerService) GetStatus(ctx context.Context) (map[string]any, error) {
	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv == nil {
			// Internal player not started yet: report idle defaults.
			return map[string]any{
				"pause":    true,
				"position": 0.0,
				"duration": 0.0,
				"volume":   100.0,
				"url":      p.currentURL,
			}, nil
		}
		pause, _ := p.mpv.GetPause()
		pos, _ := p.mpv.GetTimePos()
		dur, _ := p.mpv.GetDuration()
		vol, _ := p.mpv.GetVolume()
		return map[string]any{
			"pause":    pause,
			"position": pos,
			"duration": dur,
			"volume":   vol,
			"url":      p.currentURL,
		}, nil
	}
	return map[string]any{
		"url": p.currentURL,
	}, nil
}

func (p *PlayerService) Stop(ctx context.Context) error {
	// Same lock as Play so a Stop cannot race an in-flight Play's state.
	p.playMu.Lock()
	defer p.playMu.Unlock()
	p.currentURL = ""
	p.streamIdx = 0
	p.streamList = nil
	p.cdAttempts = 0

	// Stop the background loop that tracks the app window, so it doesn't
	// keep repositioning a window we're about to close.
	p.embedFollowMu.Lock()
	p.embedFollow = false
	p.embedFollowGen++
	p.mpvFullscreen = false
	p.uiPlayerOpen = false
	p.playGen++
	p.embedFollowMu.Unlock()

	switch p.playbackMode {
	case PlaybackInternal:
		if p.mpv != nil {
			_ = p.mpv.Command("stop")
		}
		// Hide the embedded window but KEEP the mpv handle alive: closing
		// (WM_CLOSE) or destroying it made the whole app quit on some systems.
		// A second delayed hide catches mpv re-creating its idle window after
		// the asynchronous `stop` command.
		hideMPVWindow()
		time.AfterFunc(300*time.Millisecond, hideMPVWindow)
	case PlaybackExternalMPV:
		if p.externalCmd != nil && p.externalCmd.Process != nil {
			p.externalCmd.Process.Kill()
		}
		p.externalCmd = nil
	}
	return nil
}

func (p *PlayerService) ReturnToOriginPage(ctx context.Context) error {
	if p.originPage != "" {
		// This will be handled by the frontend via window.open or navigation
		return nil
	}
	return nil
}

func (p *PlayerService) GetOriginPage() string {
	return p.originPage
}

func (p *PlayerService) GetPlaybackMode(ctx context.Context) (string, error) {
	switch p.playbackMode {
	case PlaybackExternalMPV:
		return "mpv", nil
	default:
		return "internal", nil
	}
}

func (p *PlayerService) SetPlaybackModeString(ctx context.Context, mode string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.PlaybackMode = mode
	if err := cfg.Save(); err != nil {
		return err
	}
	p.playbackMode = parsePlaybackMode(mode)
	return nil
}

func (p *PlayerService) GetVideoInfo(ctx context.Context, bvid string) (*bili.VideoInfo, error) {
	return bili.GetVideoInfo(ctx, bvid)
}

func (p *PlayerService) GetPlayURL(ctx context.Context, bvid string, cid int64) (*bili.PlayURLData, error) {
	cfg, _ := config.Load()
	return bili.GetPlayURL(ctx, bvid, cid, cfg.PreferQuality, 4048, 1)
}

func (p *PlayerService) SelectStream(ctx context.Context, data *bili.PlayURLData) (*bili.SelectedStream, error) {
	cfg, _ := config.Load()
	return bili.SelectStream(data, cfg.PreferQuality, cfg.PreferCodec, cfg.AllowAkam)
}

func (p *PlayerService) AddWatchHistory(ctx context.Context, item storage.WatchHistoryItem) error {
	return storage.AddWatchHistory(item)
}

func (p *PlayerService) Close() {
	if p.mpv != nil {
		p.mpv.Destroy()
	}
	if p.externalCmd != nil && p.externalCmd.Process != nil {
		p.externalCmd.Process.Kill()
	}
}

func FindPlayerExecutable(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}

	candidates := []string{}
	if pfiles := os.Getenv("ProgramFiles"); pfiles != "" {
		candidates = append(candidates, filepath.Join(pfiles, name, name+".exe"))
	}
	if pfiles86 := os.Getenv("ProgramFiles(x86)"); pfiles86 != "" {
		candidates = append(candidates, filepath.Join(pfiles86, name, name+".exe"))
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, name, name+".exe"))
	}
	// Player-specific install layouts that the generic <name>\<name>.exe
	// pattern doesn't cover.
	if pfiles := os.Getenv("ProgramFiles"); pfiles != "" {
		if name == "mpv" {
			// mpv ships both a GUI (.exe) and a console (.com) build.
			candidates = append(candidates,
				filepath.Join(pfiles, "mpv", "mpv.exe"),
				filepath.Join(pfiles, "mpv", "mpv.com"),
			)
		}
	}

	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s not found", name)
}

func ValidatePlayerPath(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("player not found: %s", path)
	}
	if filepath.Ext(path) != ".exe" {
		return fmt.Errorf("not an executable: %s", path)
	}
	return nil
}
