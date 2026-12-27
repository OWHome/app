package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed icon.png
var icon []byte

const launchError = "Не удалось открыть OWHome. Проверь установку WebKitGTK 4.1."

func profileDir() (string, error) { return os.UserConfigDir() }
func startupError(message string) { fmt.Fprintln(os.Stderr, message) }
func configure(app *options.App, _ string) {
	app.Linux = &linux.Options{
		ProgramName:      "owhome",
		Icon:             icon,
		WebviewGpuPolicy: linux.WebviewGpuPolicyNever,
	}
}
