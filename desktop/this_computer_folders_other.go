//go:build !darwin && !windows && !android

package main

import "leafen.org/leafen/internal/app"

// offerThisComputerFolders: a computer other than a Mac or a Windows PC
// offers the browser none of its folders (this_computer_folders_desktop.go).
func offerThisComputerFolders(*app.LocalOwner) {}
