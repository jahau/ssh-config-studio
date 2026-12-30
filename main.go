// SSH Config Studio shows and checks OpenSSH client configurations without connecting to anything.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/jahau/ssh-config-studio/internal/app"
)

//go:embed all:frontend/dist
var dist embed.FS

//go:embed build/appicon.png
var icon []byte

// version is set by the release build.
var version = "dev"

func main() { os.Exit(run()) }

func run() int {
	args, err := app.ParseArguments(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(app.Usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ssh-config-studio: %v\n\n%s", err, app.Usage)
		return 2
	}
	if args.Version {
		fmt.Println("ssh-config-studio", version)
		return 0
	}
	assets, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	a := &app.App{Version: version, Args: args, Dialogs: app.WindowDialogs{}}
	var ready atomic.Bool
	startup := a.Startup
	if args.SmokeTest {
		startup = func(ctx context.Context) {
			a.Startup(ctx)
			timer := time.AfterFunc(60*time.Second, func() { runtime.Quit(ctx) })
			a.OnReady = func(hosts int) {
				timer.Stop()
				ready.Store(true)
				fmt.Printf("smoke test: the interface works and shows %d hosts\n", hosts)
				runtime.Quit(ctx)
			}
		}
	}
	err = wails.Run(&options.App{
		Title:              "SSH Config Studio",
		Width:              1280,
		Height:             820,
		MinWidth:           720,
		MinHeight:          480,
		BackgroundColour:   options.NewRGB(20, 24, 28),
		AssetServer:        &assetserver.Options{Assets: assets},
		OnStartup:          startup,
		Bind:               []any{a},
		LogLevelProduction: logger.ERROR,
		// Both would allow the system web view to contact its vendor.
		EnableFraudulentWebsiteDetection: false,
		Windows:                          &windows.Options{WebviewDisableRendererCodeIntegrity: false},
		Linux:                            &linux.Options{Icon: icon, ProgramName: "ssh-config-studio"},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "ssh-config-studio:", err)
		return 1
	}
	if args.SmokeTest && !ready.Load() {
		fmt.Fprintln(os.Stderr, "smoke test: the interface did not start in time")
		return 1
	}
	return 0
}
