package assets

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed app-icon.png
var appIconPNG []byte

//go:embed app-icon-64.png
var topBarIconPNG []byte

// AppIcon is the embedded high-resolution PNG application icon for Fyne windows and docks.
var AppIcon = fyne.NewStaticResource("go-agents-go.png", appIconPNG)

// TopBarIcon is the embedded 64x64 PNG emblem rendered in the application top bar.
var TopBarIcon = fyne.NewStaticResource("go-agents-go-topbar.png", topBarIconPNG)
