package servicemount

import (
	"leafen.org/leafen/leafen-drive/drive"
	hwpviewer "leafen.org/leafen/leafen-office/hwp-viewer"
	officeeditor "leafen.org/leafen/leafen-office/office-editor"
	officeweb "leafen.org/leafen/leafen-office/office-web"
)

// useOffice hands the drive, which serves the office, the office's screens
// and its engines' packages.
func useOffice() {
	drive.UseOffice(drive.OfficeParts{Screens: officeweb.Dist(), Missing: officeweb.MissingBuildPage, Craft: officeeditor.Files, Hangul: hwpviewer.Files})
}
