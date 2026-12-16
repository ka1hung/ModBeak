// ModBeak reads and simulates Modbus TCP and RTU devices.
package main

import (
	"embed"
	"log"
	"runtime"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ka1hung/modbeak/internal/app"
	"github.com/ka1hung/modbeak/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[app.State](app.EventConfig)
	application.RegisterEvent[app.Update](app.EventUpdate)
	application.RegisterEvent[string](app.EventNotice)
}

func main() {
	dir, err := store.DefaultDir()
	if err != nil {
		log.Fatal(err)
	}
	var running atomic.Pointer[application.App]
	svc, err := app.NewService(dir, func(name string, data any) {
		if a := running.Load(); a != nil {
			a.Event.Emit(name, data)
		}
	})
	if err != nil {
		log.Fatal(err)
	}

	a := application.New(application.Options{
		Name:        "ModBeak",
		Description: "Modbus TCP and RTU scanner and simulator",
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		// Must equal the name of the installed .desktop file, or GNOME shows
		// the window without its icon.
		Linux: application.LinuxOptions{ApplicationID: "com.ka1hung.modbeak"},
	})
	running.Store(a)

	background, theme := application.NewRGB(0x17, 0x18, 0x1B), application.Dark
	if app.Theme(svc) == "light" {
		background, theme = application.NewRGB(0xE9, 0xE9, 0xE5), application.Light
	}
	a.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     app.Title(svc),
		Width:     1280,
		Height:    800,
		MinWidth:  720,
		MinHeight: 480,
		// The page draws its own title bar with window buttons on Windows.
		Frameless:        runtime.GOOS == "windows",
		BackgroundColour: background,
		URL:              "/",
		Windows:          application.WindowsWindow{Theme: theme},
		Mac:              application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
	})

	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}
