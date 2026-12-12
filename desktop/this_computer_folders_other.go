//go:build !((darwin && !ios) || windows)

package main

import "leafen.org/leafen/internal/app"

// offerThisComputerFolders: a phone's own server is chosen for in its window
// (this_computer_folders_desktop.go).
func offerThisComputerFolders(*app.LocalOwner) {}
