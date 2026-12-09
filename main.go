package main

import (
	"context"
	"embed"
	"log"
	"runtime"
	"time"

	"biligo/internal/config"
	"biligo/internal/i18n"
	"biligo/internal/service"
	"github.com/egoist/mygo"
)

//go:embed ui/index.html
//go:embed ui/app.js
//go:embed ui/vendor/*.js
//go:embed ui/icon.png
//go:embed internal/i18n/*.json
var frontend embed.FS

// Build marker: lets us tell from the app's startup log which binary is
// actually running (stale builds otherwise look identical).
const buildID = "2026-12-10e"

func main() {
	log.Printf("BiliGo starting, build=%s, %s %s @ %s", buildID, runtime.GOOS, runtime.Version(), time.Now().Format(time.RFC3339))
	service.BuildID = buildID

	// Serve the embedded UI at the mygo://localhost frontend protocol: a
	// trusted, secure origin (mygo.call works, no "insecure" shield, no
	// favicon 404). index.html's <script src="app.js"> and
	// <script src="vendor/qrcode.min.js"> resolve against it, so no
	// inlining is needed.
	mygo.SetFrontend(frontend)

	// Initialize i18n
	cfg, _ := config.Load()
	i18n.Init(cfg.Language)

	// Bind all services
	mygo.Bind(service.SearchService{})
	mygo.Bind(service.HistoryService{})
	mygo.Bind(service.SubscriptionService{})
	mygo.Bind(service.SessionService{})
	mygo.Bind(service.SettingsService{})
	mygo.Bind(service.I18nService{})
	mygo.Bind(service.LifecycleService{})
	mygo.Bind(service.ThemeService{})
	mygo.Bind(service.LoginService{})

	// B站's bili_ticket only lives ~3 days; browsers renew it silently. Do the
	// same in the background and write the fresh cookie back to config.
	go func() {
		ctx := context.Background()
		_, _ = (service.LoginService{}).RefreshTicketIfNeeded(ctx)
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := (service.LoginService{}).RefreshTicketIfNeeded(ctx); err != nil {
				log.Printf("Warning: bili_ticket refresh failed: %v", err)
			}
		}
	}()

	playerSvc, err := service.NewPlayerService()
	if err != nil {
		log.Printf("Warning: failed to initialize player: %v", err)
	} else {
		mygo.Bind(playerSvc)
		defer playerSvc.Close()
	}

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "BiliGo",
			Width:     1700,
			Height:    1050,
			MinWidth:  1000,
			MinHeight: 700,
		})

		// Window + taskbar icon (PNG embedded at build time).
		if icon, err := frontend.ReadFile("ui/icon.png"); err == nil {
			if err := win.SetIcon(icon); err != nil {
				log.Printf("Warning: failed to set window icon: %v", err)
			}
		}

		// Load the UI from the trusted mygo:// frontend (serves the embedded
		// files, so relative script tags resolve on the same origin).
		win.Page().LoadURL("/ui/index.html")

		// Pass the native window handle to the player service so the internal
		// libmpv window can be owned + positioned inside the app. The page lets
		// the player forward an ESC pressed in the native mpv window back to the
		// UI (closePlayer), which is needed because that window can take focus.
		if playerSvc != nil {
			playerSvc.SetMainHWND(win.NativeHandle())
			playerSvc.SetPage(win.Page())
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
