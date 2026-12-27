package main

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2/pkg/options"
	win "github.com/wailsapp/wails/v2/pkg/options/windows"
)

const windowClass = "OWHome.Router"
const launchError = "Не удалось открыть OWHome. Проверь установку Microsoft Edge WebView2 Runtime."

func profileDir() (string, error) { return os.UserCacheDir() }
func startupError(message string) { notice(message) }
func configure(app *options.App, dir string) {
	app.Windows = &win.Options{
		WindowClassName:     windowClass,
		WebviewUserDataPath: filepath.Join(dir, "WebView2"),
		DLLSearchPaths:      win.DLLSearchSystem32,
	}
}
