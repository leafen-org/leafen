package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A picture of a reviewed entry is fetched by this server, not by the screen
// of whoever looks, and shown only as its bytes are the list's: who looks at
// what isn't told to where the pictures are kept, and one changed there since
// the list was signed isn't shown.

// An entry has at most five pictures, of 2 MB each.
const (
	sharedPictureMaxBytes = 2 << 20
	sharedPicturesMost    = 5
)

func serveSharedListPicture(event *core.RequestEvent) error {
	held, err := readHeldSharedList(event.App, time.Now())
	if err != nil {
		return sharedListFailed(event, err)
	}
	entry := held.shownEntry(event.Request.PathValue("entryId"))
	n, err := strconv.Atoi(event.Request.PathValue("n"))
	if entry == nil || err != nil || n < 1 || n > len(entry.Pictures) {
		return sharedListMissing(event)
	}
	giveTurnsBack(event.Request)
	picture := entry.Pictures[n-1]
	data, _ := keptListPicture(event.App, picture.SHA256)
	if !picture.is(data) {
		if data, err = fetchSharedPicture(event.Request.Context(), event.App, picture); err != nil {
			event.App.Logger().Warn("leafen shared list picture not fetched", "entry", entry.ID, "picture", n, "error", err)
			return sharedListMissing(event)
		}
	}
	kind := listPictureKind(data)
	header := event.Response.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	// Its address is the same for the entry's next version, so it is asked for again after a while.
	header.Set("Cache-Control", "private, max-age=3600")
	return event.Blob(http.StatusOK, kind, data)
}

// is reports whether these are the picture's bytes, and of a kind that is shown.
func (picture sharedListPicture) is(data []byte) bool {
	digest := sha256.Sum256(data)
	return int64(len(data)) == picture.Bytes && hex.EncodeToString(digest[:]) == picture.SHA256 && listPictureKind(data) != ""
}

func fetchSharedPicture(ctx context.Context, app core.App, picture sharedListPicture) ([]byte, error) {
	if err := outwardURLRefused(picture.URL); err != nil {
		return nil, err
	}
	if picture.Bytes > sharedPictureMaxBytes {
		return nil, refuse(errSharedListInvalid, "the picture is over %d bytes", sharedPictureMaxBytes)
	}
	ctx, cancel := context.WithTimeout(ctx, sharedListWaitMost)
	defer cancel()
	written := bytes.Buffer{}
	if err := fetchSharedPlace(ctx, picture.URL, picture.Bytes, &written); err != nil {
		return nil, err
	}
	data := written.Bytes()
	if !picture.is(data) {
		return nil, refuse(errSharedListInvalid, "the picture isn't the one the list names")
	}
	keepListPicture(app, picture.SHA256, data)
	return data, nil
}
