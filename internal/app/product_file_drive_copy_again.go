package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy to the drive may be made and its answer lost on the way back, and it
// is then asked for again: by the browser itself, as a connection it kept ends
// with no answer, or by the person, who was told it wasn't made. So a request
// that says which it is (its ID, the same each time) has the copy made by an
// ID known from it, and one sent again is answered with the copy there.

// fileDriveCopyRequestMax bounds the body that names a request.
const fileDriveCopyRequestMax = 4096

// driveCopyRequested is the ID in the drive a request's copy is made by, ""
// for one that doesn't say which it is; false when its body can't be read.
func driveCopyRequested(event *core.RequestEvent, personID, fileID string) (string, bool) {
	input := fileDriveCopyInput{}
	err := json.NewDecoder(io.LimitReader(event.Request.Body, fileDriveCopyRequestMax)).Decode(&input)
	if err != nil && !errors.Is(err, io.EOF) || len(input.RequestID) > fileTransferRequestIDChars {
		return "", false
	}
	if input.RequestID == "" {
		return "", true
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{"leafen:drive-copy:v1", personID, fileID, input.RequestID}, "\x00")))
	return hex.EncodeToString(sum[:16]), true
}

// driveCopyThere is the copy a request made before by its ID, where the
// person's drive has it still; taken when what has the ID is that no more, as
// one in the trash is: the copy is then made anew, by an ID of the drive's.
func driveCopyThere(event *core.RequestEvent, copyID string) (made fileDriveCopy, there, taken, answered bool, err error) {
	identity, _ := accountIdentity(event)
	target := "/drive/v3/files/" + url.PathEscape(copyID) + "?fields=id%2CwebViewLink%2Ctrashed"
	answer, answered, err := serveServiceInside(driveCopyContext(event), event.App, event.Request, identity, http.MethodGet, target, nil, nil)
	if !answered || err != nil {
		return fileDriveCopy{}, false, false, answered, err
	}
	if answer.status == http.StatusNotFound {
		return fileDriveCopy{}, false, false, true, nil
	}
	if answer.status != http.StatusOK {
		return fileDriveCopy{}, false, false, true, driveCopyRefusalOf(answer)
	}
	var file struct {
		fileDriveCopy
		Trashed bool `json:"trashed"`
	}
	if err := json.Unmarshal(answer.body.Bytes(), &file); err != nil {
		return fileDriveCopy{}, false, false, true, err
	}
	there = !file.Trashed && file.ID != "" && file.WebViewLink != ""
	return file.fileDriveCopy, there, !there, true, nil
}
