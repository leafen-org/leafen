package appframe

import (
	"slices"
	"strings"
)

// TakenByUpload tells whoever makes an app or a page plugin, of what its
// manifest's device names, that no screen has the camera or the microphone:
// browsers give neither to a frame with no origin, which a screen is. It
// installs all the same.
func TakenByUpload(device []string) []string {
	named := slices.DeleteFunc(slices.Clone(device), func(each string) bool { return each != "camera" && each != "microphone" })
	if len(named) == 0 {
		return nil
	}
	return []string{"device names the " + strings.Join(named, " and the ") + ", which a screen can't turn on in any browser now: " +
		"take photos and videos as people upload them, and leave it out of device"}
}
