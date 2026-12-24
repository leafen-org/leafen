package platform

import (
	"encoding/json"
	"regexp"
	"time"
)

// Passes (leafen_pass): what a worker hands its screen in an action's answer
// to go into a room or to get files by, so who may is decided in the one place
// the app decides everything else. A room whose name has a ":" ("board:42")
// takes no one without one; any other room is joined by its name.

const (
	// roomPassLasts is how long a room's pass waits to be used, once.
	roomPassLasts = 10 * time.Minute
	// filePassLasts is how long a file's pass opens it.
	filePassLasts = 12 * time.Hour
	// maxPassFiles is how many files one call gives passes to.
	maxPassFiles = 500

	mayRead  = "read"
	mayWrite = "write"
)

// passedRoomPattern is a room's name that only a pass opens: two parts of the
// characters any room's name has, around one ":".
var passedRoomPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}:[A-Za-z0-9_-]{1,64}$`)

// passAsked is what a worker sends leafen_pass: a room and what its holder may
// there, or files — with Save to keep them too, not only to see them.
type passAsked struct {
	Room  string   `json:"room"`
	May   string   `json:"may"`
	Files []string `json:"files"`
	Save  bool     `json:"save"`
}

// roomPass is a room's pass as it is answered, and as a screen gives it to joinRoom.
type roomPass struct {
	Room string `json:"room"`
	Pass string `json:"pass"`
	May  string `json:"may"`
}

// filePass is a file's pass, and as a screen gives it to fileURL and save.
type filePass struct {
	File string `json:"file"`
	Pass string `json:"pass,omitempty"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

// filesPassed is the answer for files: one that isn't there any more is left out.
type filesPassed struct {
	Files []filePass `json:"files"`
}

func readPass(payload []byte) (passAsked, error) {
	asked := passAsked{}
	if json.Unmarshal(payload, &asked) != nil || (asked.Room == "") == (len(asked.Files) == 0) {
		return asked, saysNo(reasonRequest, `leafen_pass takes {"room", "may"}, or {"files": ["…"], "save"}`)
	}
	if asked.Room != "" {
		if !passedRoomPattern.MatchString(asked.Room) && !roomPattern.MatchString(asked.Room) {
			return asked, saysNo(reasonRequest, `a room's name is letters, digits, "-" and "_", such as board:42 for one only a pass opens`)
		}
		if asked.May != mayRead && asked.May != mayWrite {
			return asked, saysNo(reasonRequest, `may must be "read" or "write"`)
		}
		return asked, nil
	}
	if len(asked.Files) > maxPassFiles {
		return asked, saysNo(reasonSize, "one call gives passes to at most %d files", maxPassFiles)
	}
	return asked, nil
}
