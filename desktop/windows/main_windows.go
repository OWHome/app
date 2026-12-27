package main

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	win "github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed dist/web dist/agents dist/guide
var bundle embed.FS

const windowClass = "OWHome.Router"

func main() {
	dir, err := os.UserCacheDir()
	if err != nil {
		notice("Не удалось открыть профиль Windows.")
		return
	}
	dir = filepath.Join(dir, "OWHome")
	web, _ := fs.Sub(bundle, "dist/web")
	agents, _ := fs.Sub(bundle, "dist/agents")
	bridge := &Bridge{dir: filepath.Join(dir, "Data"), agents: agents}
	err = wails.Run(&options.App{
		Title: "OWHome", Width: 1190, Height: 790, MinWidth: 750, MinHeight: 540,
		AssetServer: &assetserver.Options{Assets: web, Middleware: restrict},
		OnStartup:   func(ctx context.Context) { bridge.ctx = ctx },
		Bind:        []interface{}{bridge},
		Windows: &win.Options{
			WindowClassName:     windowClass,
			WebviewUserDataPath: filepath.Join(dir, "WebView2"),
			DLLSearchPaths:      win.DLLSearchSystem32,
		},
	})
	if err != nil {
		notice("Не удалось открыть OWHome. Проверь установку Microsoft Edge WebView2 Runtime.")
	}
}

func restrict(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; frame-src 'none'; base-uri 'none'; form-action 'none'")
		next.ServeHTTP(w, r)
	})
}
