//go:build (darwin && !ios) || windows || (linux && !android)

package main

import "leafen.org/leafen/internal/app"

// offerThisComputerFolders hands the app's own server the folders of this
// computer for the browsers the app opens here, where its settings open
// (internal/app/local_owner_folders.go): the app's mark for this computer on
// it (notices_sign_ins_desktop.go), the system's folder dialog — with the
// app brought in front first, the browser that asked being in front — and
// the cloud drives' folders found here.
func offerThisComputerFolders(owner *app.LocalOwner) {
	owner.OffersFolders(app.ThisComputerFolders{
		Mark: func() string { return menuBarSignIns.computerMark(localProfile) },
		Choose: func(title string) (string, error) {
			bringAppForward()
			return chooseFolder(title)
		},
		Cloud: func() []app.ThisComputerCloudFolder {
			found := []app.ThisComputerCloudFolder{}
			for _, folder := range findSyncFolders() {
				found = append(found, app.ThisComputerCloudFolder{Service: folder.Service, Account: folder.Account, Path: folder.Path})
			}
			return found
		},
	})
}
