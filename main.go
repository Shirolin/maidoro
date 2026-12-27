package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"maidoro/internal/app"
)

func main() {
	// On Linux Wayland desktops, regular xdg_toplevel windows cannot read or set global
	// screen coordinates (required for desktop pet dragging and position persistence).
	// Default to X11/XWayland unless the user explicitly sets GDK_BACKEND.
	if runtime.GOOS == "linux" && os.Getenv("GDK_BACKEND") == "" && os.Getenv("DISPLAY") != "" {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}

	openSettingsFlag := flag.Bool("settings", false, "open Settings window on launch")
	disableClickThroughFlag := flag.Bool("disable-click-through", false, "disable click-through and show the pet window")
	smokeProbeOut := flag.String("smoke-probe", "", "write smoke probe JSON to path once ready")
	autoExitSec := flag.Float64("auto-exit", 0, "automatically quit after N seconds (for CI/smoke tests)")
	flag.Parse()

	mygo.App.SetName("Maidoro")
	if runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}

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

	mygo.App.OnSecondInstance(func(args []string, _ string) {
		ctrl.OnSecondInstance(args)
	})

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		ctrl.Shutdown()
	})

	mygo.App.WhenReady(func() {
		ctrl.Start()
		if *disableClickThroughFlag {
			ctrl.DisableClickThroughAndShow()
		}
		if *openSettingsFlag || os.Getenv("MAIDORO_E2E_OPEN_SETTINGS") == "1" {
			ctrl.RPC().OpenSettings()
		}
		if p := strings.TrimSpace(*smokeProbeOut); p != "" {
			ctrl.ScheduleSmokeProbe(p)
		}
		if *autoExitSec > 0 {
			d := time.Duration(*autoExitSec * float64(time.Second))
			time.AfterFunc(d, func() {
				mygo.RunOnMain(func() {
					mygo.App.Quit()
				})
			})
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("maidoro: run failed: %v", err)
	}
}
