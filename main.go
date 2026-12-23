package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/egoist/mygo"
	"maidoro/internal/app"
	"maidoro/internal/cli"
)

func main() {
	if cli.LooksLikeCommand(os.Args[1:]) {
		cli.AttachParentConsole()
		os.Exit(cli.Run(os.Args[1:]))
	}

	mygo.App.SetName("Maidoro")

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	ctrl, err := app.NewController()
	if err != nil {
		log.Fatalf("maidoro: init failed: %v", err)
	}

	frontendHandler := mygo.FileServer(frontendFS())
	themeHandler := ctrl.ThemeManager().Handler()
	themePrefixHandler := http.StripPrefix("/theme", themeHandler)

	customAudioHandler := ctrl.CustomAudioHandler()

	if err := mygo.Protocol.Handle("mygo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/theme/") {
			themePrefixHandler.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/audio/custom" {
			customAudioHandler.ServeHTTP(w, r)
			return
		}
		frontendHandler.ServeHTTP(w, r)
	})); err != nil {
		log.Fatalf("maidoro: register mygo protocol failed: %v", err)
	}

	if err := mygo.Protocol.Handle("theme", themeHandler); err != nil {
		log.Fatalf("maidoro: register theme protocol failed: %v", err)
	}

	mygo.BindAs("App", ctrl.RPC())

	// Keep running in the system tray when windows are hidden/closed.
	mygo.App.OnWindowAllClosed(func() {})

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		ctrl.OnSecondInstance()
	})

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		ctrl.Shutdown()
	})

	mygo.App.WhenReady(func() {
		ctrl.Start()
		if os.Getenv("MAIDORO_E2E_OPEN_SETTINGS") == "1" {
			ctrl.RPC().OpenSettings()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("maidoro: run failed: %v", err)
	}
}
