//go:build android

package main

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Android's window saves through the app's own Downloads store
// (LeafenFiles.java).
func chooseSavePath(string, application.Window) (string, error) {
	return "", errors.New("the app's own Downloads store saves files here")
}

func finishSave(string) error { return nil }
