//go:build ios || android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// A phone's app is one service's alone: its window has no tabs (window_tabs.go).
const windowHasTabs = false

func dressForTabs(*application.WebviewWindow) {}
