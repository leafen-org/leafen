//go:build windows || (linux && !android)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// setTabGrip: a window of Windows or Linux behind others takes a press on its
// row as it is; only a Mac's needs telling where the tabs are.
func setTabGrip(*application.WebviewWindow, TabGrip) {}
