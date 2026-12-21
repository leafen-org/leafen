//go:build (darwin && !ios) || windows || (linux && !android)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// onMain runs fn on the app's main thread, where its windows and their web
// views are.
func onMain(fn func()) { application.InvokeAsync(fn) }
