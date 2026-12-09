//go:build windows

package service

import (
	"time"
	"unsafe"

	"syscall"
)

// Win32 embedding of the internal libmpv window into the app's player area.
//
// The internal player runs libmpv with force_window: mpv creates its own
// native window (with a title bar). We find it by a FIXED window title (so no
// EnumWindows callback is needed — FindWindowW takes an exact string), strip
// its caption, make it a topmost popup owned by the main window, and reposition
// it over the app's video region with SetWindowPos. The Win32 calls go through
// syscall.NewLazyDLL (user32) so no cgo / extra deps are required.

const mpvWindowTitle = "BiliGoInternalPlayer"

// Win32 constants (user32).
const (
	wsCaption       = 0x00C00000
	wsThickFrame    = 0x00040000
	wsPopup         = 0x80000000
	wsVisible       = 0x10000000
	hwndTop         = 0
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpShowWindow   = 0x0040
	swpFrameChanged = 0x2000
	swHide          = 0
)

// WS_EX_NOACTIVATE = 0x08000000 — prevents the window from ever being
// activated (clicks don't give it focus). Keeps keyboard in the webview,
// so ESC/F/arrows always reach the app handlers.
const wsExNoActivate = 0x08000000

// WS_EX_TOPMOST is set by Windows when a window is placed in the topmost band.
const wsExTopmost = 0x00000008

// hwndTopmost is HWND_TOPMOST ((HWND)-1): raises the window into the topmost
// band so fullscreen can cover the taskbar (which is itself topmost).
// hwndNotTopmost is HWND_NOTOPMOST ((HWND)-2): returns a window to the normal
// z-order band, so other applications can cover the embedded player again.
var (
	hwndTopmost    = ^uintptr(0)
	hwndNotTopmost = ^uintptr(1)
)

// setMPVTopmost controls whether the player sits above every other window.
// Normal playback must NOT be topmost: windows dragged over the video should
// cover it, not be covered by it.
func setMPVTopmost(hwnd uintptr, topmost bool) {
	if hwnd == 0 {
		return
	}
	// Skip when the z-band already matches: the follow loop calls this every
	// 400ms, and repeatedly re-applying HWND_NOTOPMOST would push the player
	// back above windows the user just dragged over it.
	exStyle, _, _ := procGetWindowLong.Call(hwnd, uintptr(gwlExStyle))
	if (exStyle&wsExTopmost != 0) == topmost {
		return
	}
	after := hwndNotTopmost
	if topmost {
		after = hwndTopmost
	}
	procSetWindowPos.Call(hwnd, after, 0, 0, 0, 0,
		uintptr(swpNoMove|swpNoSize|swpNoActivate))
}

// Negative index values must be runtime variables (not untyped constants) so
// a `uintptr(negative)` conversion wraps instead of being a constant-overflow
// compile error.
var (
	gwlStyle       = -16
	gwlExStyle     = -20
	gwlpHwndParent = -8
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procFindWindow    = user32.NewProc("FindWindowW")
	procGetWindowLong = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLong = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos  = user32.NewProc("SetWindowPos")
	procSetFocus      = user32.NewProc("SetFocus")
	procShowWindow    = user32.NewProc("ShowWindow")

	procGetClientRect     = user32.NewProc("GetClientRect")
	procClientToScreen    = user32.NewProc("ClientToScreen")
	procIsWindow          = user32.NewProc("IsWindow")
	procMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfo    = user32.NewProc("GetMonitorInfoW")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

// monitorInfo mirrors Win32 MONITORINFO (cbSize + two RECTs + dwFlags).
type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

const monitorDefaultNearest = 2 // MONITOR_DEFAULTTONEAREST

// findMPVWindow returns the HWND of the running internal mpv window, or 0.
func findMPVWindow() uintptr {
	name := syscall.StringToUTF16Ptr(mpvWindowTitle)
	h, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(name)))
	return h
}

func isWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

// embedMPVWindow finds the mpv force_window, makes it a frameless topmost popup
// owned by mainHWND, and positions it at the video region (the #playerVideo
// area the JS reports as fractions, or the centered fallback). It polls
// briefly because mpv creates the window asynchronously on file load.
func embedMPVWindow(mainHWND uintptr, videoAreaSet bool, fx, fy, fw, fh float64) bool {
	var hwnd uintptr
	for i := 0; i < 25; i++ {
		hwnd = findMPVWindow()
		if hwnd != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if hwnd == 0 {
		return false
	}

	// Frameless: drop the caption/border, keep it a visible popup.
	style, _, _ := procGetWindowLong.Call(hwnd, uintptr(gwlStyle))
	style = style&^uintptr(wsCaption)&^uintptr(wsThickFrame) | uintptr(wsPopup) | uintptr(wsVisible)
	procSetWindowLong.Call(hwnd, uintptr(gwlStyle), style)

	// Exstyle: add WS_EX_NOACTIVATE so clicks never activate the mpv window.
	// This keeps keyboard focus in the webview; ESC/F/arrows always work.
	exStyle, _, _ := procGetWindowLong.Call(hwnd, uintptr(gwlExStyle))
	exStyle = exStyle | wsExNoActivate
	procSetWindowLong.Call(hwnd, uintptr(gwlExStyle), exStyle)

	// Owned by the main window: follows its z-order / minimize, and stays in
	// front of the app's other content.
	if mainHWND != 0 {
		procSetWindowLong.Call(hwnd, uintptr(gwlpHwndParent), mainHWND)
	}

	// Normal z-order: the player is owned by the main window (so it stays
	// above the app), but other applications can move in front of it.
	setMPVTopmost(hwnd, false)

	// Position over the reported video area (or the centered fallback).
	var left, top, w, h int32
	if videoAreaSet {
		left, top, w, h = videoAreaScreen(mainHWND, fx, fy, fw, fh)
	} else {
		left, top, w, h = videoRegionScreen(mainHWND)
	}
	flags := uintptr(swpShowWindow | swpNoActivate | swpFrameChanged)
	procSetWindowPos.Call(hwnd, hwndTop, uintptr(left), uintptr(top), uintptr(w), uintptr(h), flags)
	// mpv's window may have taken focus when it was created; give it back to
	// the app so ESC/space/arrows land in the webview.
	if mainHWND != 0 {
		procSetFocus.Call(mainHWND)
	}
	return true
}

// videoRegionScreen returns screen coordinates for a LARGE 16:9 box (up to
// ~1080p), scaled to fit the main window's client area (with a small margin).
// Centered. Used as a fallback when the JS hasn't reported the exact
// #playerVideo region.
// videoRegionScreen is the fallback placement (before the JS reports
// anything): a top-aligned full-width box inside the main window's client.
func videoRegionScreen(mainHWND uintptr) (int32, int32, int32, int32) {
	return videoAreaScreen(mainHWND, 0, 0, 0, 0)
}

// videoAreaScreen converts the JS-reported #playerVideo fractions (of the
// app's client area) into screen coordinates. The overlay is a flex column —
// header / video / bottom controller — so this rect sits flush under the
// header and above the controller; mpv fills it and letterboxes internally.
// Falls back to a top-aligned full-width box when no usable report exists.
func videoAreaScreen(mainHWND uintptr, fx, fy, fw, fh float64) (int32, int32, int32, int32) {
	if mainHWND == 0 {
		return 0, 0, 1280, 720
	}
	var rc winRect
	procGetClientRect.Call(mainHWND, uintptr(unsafe.Pointer(&rc)))
	var pt winPoint
	procClientToScreen.Call(mainHWND, uintptr(unsafe.Pointer(&pt)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw <= 0 || ch <= 0 {
		return 0, 0, 1280, 720
	}
	if fw > 0.01 && fh > 0.01 {
		left := pt.X + int32(fx*float64(cw))
		top := pt.Y + int32(fy*float64(ch))
		w := int32(fw * float64(cw))
		h := int32(fh * float64(ch))
		if w >= 100 && h >= 100 {
			return left, top, w, h
		}
	}
	// Fallback: full width, flush to the top of the client, 16:9 tall but
	// capped so the bottom controller stays reachable.
	w := cw
	h := w * 9 / 16
	if maxH := ch - 160; h > maxH {
		h = maxH
		w = h * 16 / 9
	}
	left := pt.X + (cw-w)/2
	top := pt.Y
	return left, top, w, h
}

// fullscreenScreen returns the bounds of the monitor containing hwnd (falling
// back to mainHWND): the ENTIRE screen including the taskbar.
func fullscreenScreen(hwnd, mainHWND uintptr) (int32, int32, int32, int32) {
	src := hwnd
	if src == 0 {
		src = mainHWND
	}
	if src != 0 {
		hmon, _, _ := procMonitorFromWindow.Call(src, monitorDefaultNearest)
		if hmon != 0 {
			var mi monitorInfo
			mi.CbSize = uint32(unsafe.Sizeof(mi))
			if r, _, _ := procGetMonitorInfo.Call(hmon, uintptr(unsafe.Pointer(&mi))); r != 0 {
				m := mi.RcMonitor
				return m.Left, m.Top, m.Right - m.Left, m.Bottom - m.Top
			}
		}
	}
	return 0, 0, 1920, 1080
}

// fullscreenMPVWindow makes the mpv window cover the whole monitor.
func fullscreenMPVWindow(hwnd, mainHWND uintptr) {
	if hwnd == 0 {
		return
	}
	// Only fullscreen is allowed to cover the taskbar / every other window.
	setMPVTopmost(hwnd, true)
	left, top, w, h := fullscreenScreen(hwnd, mainHWND)
	flags := uintptr(swpNoActivate | swpFrameChanged)
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(left), uintptr(top), uintptr(w), uintptr(h), flags|uintptr(swpShowWindow))
}

// repositionMPVWindow moves the mpv window to (left,top,w,h). topmost should
// be true only while fullscreen; normal playback returns to the ordinary
// z-order band so other windows can cover the video.
func repositionMPVWindow(hwnd uintptr, left, top, w, h int32, topmost bool) {
	if hwnd == 0 {
		return
	}
	setMPVTopmost(hwnd, topmost)
	// SWP_NOZORDER keeps an already-overlapped player where it is instead of
	// raising it above other windows on every follow-loop tick.
	// No SWP_SHOWWINDOW here: the follow loop must never re-show a window
	// that Stop just hid (that left a black rectangle over the list).
	flags := uintptr(swpNoActivate | swpFrameChanged | swpNoZOrder)
	after := uintptr(hwndTop)
	if topmost {
		after = hwndTopmost
		flags &^= uintptr(swpNoZOrder)
	}
	procSetWindowPos.Call(hwnd, after, uintptr(left), uintptr(top), uintptr(w), uintptr(h), flags)
}

// hideMPVWindow hides the embedded mpv window WITHOUT sending WM_CLOSE.
// Sending WM_CLOSE to this owned native window could also close the owner
// (the whole app) on some Windows/mpv combinations; hiding is safe and lets
// the next Play reuse the same mpv handle.
func hideMPVWindow() {
	if h := findMPVWindow(); h != 0 {
		procShowWindow.Call(h, swHide)
	}
}
