package messenger

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servedfiles"
)

// A file's bytes are read at an address signed for a while.

// sign signs what an address opens until a time, with the messenger's key.
func (w *web) sign(ctx context.Context, what string, until int64) (string, error) {
	data := w.service.Data()
	if data == nil {
		return "", errNotOpen
	}
	key, err := data.LinkKey(ctx)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s:%d", what, until)
	return hex.EncodeToString(mac.Sum(nil))[:40], nil
}

// signedOK checks an address's signature and that its time hasn't passed.
func (w *web) signedOK(ctx context.Context, what string, query url.Values) bool {
	until, err := strconv.ParseInt(query.Get("exp"), 10, 64)
	if err != nil || until < w.now().Unix() {
		return false
	}
	want, err := w.sign(ctx, what, until)
	return err == nil && hmac.Equal([]byte(want), []byte(query.Get("sig")))
}

// fileLink is a file's signed address, for downloading when download is
// set.
func (w *web) fileLink(ctx context.Context, file store.File, download bool) string {
	link := w.signedLink(ctx, "file:", file, linkLife)
	if download && link != "" {
		link += "&download=1"
	}
	return link
}

// signedLink is a file's address signed for a while as of a kind.
func (w *web) signedLink(ctx context.Context, kind string, file store.File, life time.Duration) string {
	until := w.now().Add(life).Truncate(time.Hour).Add(time.Hour).Unix()
	sig, err := w.sign(ctx, kind+file.ID, until)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%sfiles/%s/%s?exp=%d&sig=%s", Prefix, file.ID, url.PathEscape(file.Name), until, sig)
}

// serveFile answers a file's bytes at its signed address.
func (w *web) serveFile(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	id := request.PathValue("id")
	data := w.service.Data()
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if data == nil || area == nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	// A clip's still picture has an address of its own (clipObject).
	still := request.URL.Query().Get("thumb") != ""
	what := "file:" + id
	if still {
		what = "thumb:" + id
	} else if request.URL.Query().Has("canvas") {
		// A canvas as an export downloads it (export_canvases.go).
		what = canvasExportKind + id
	} else if looksAtHidden(request) {
		what = "look:" + id
	}
	if !w.signedOK(ctx, what, request.URL.Query()) {
		http.Error(response, "invalid_signature", http.StatusForbidden)
		return
	}
	file, err := data.FileByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) && what == "file:"+id {
		// One put up and not sent yet, whose address its writer alone is given
		// (draftWaiting).
		if upload, waits := data.Upload(ctx, id); waits == nil && upload.StoredKey != "" {
			file, err = store.File{ID: id, Name: upload.Filename, Size: upload.Length, StoredKey: upload.StoredKey}, nil
			file.Mimetype, file.Filetype = fileKind(upload.Filename)
		}
	}
	if err == nil && file.Hidden && !looksAtHidden(request) {
		http.NotFound(response, request)
		return
	}
	if what == canvasExportKind+id {
		if err != nil {
			http.NotFound(response, request)
			return
		}
		w.serveCanvasHTML(response, request, data, file)
		return
	}
	// A PDF's page, drawn (file_pdf.go).
	if request.URL.Query().Has("page") && !still {
		if err != nil || file.Deleted {
			http.NotFound(response, request)
			return
		}
		w.servePDFPage(response, request, data, file)
		return
	}
	// A shared channel's file its host keeps is fetched from there.
	if err == nil && !file.Deleted && file.StoredKey == "" && strings.HasPrefix(file.URL, hostFilePrefix) && !still {
		w.serveHostFile(response, request, file)
		return
	}
	if err != nil || file.Deleted || file.StoredKey == "" {
		http.NotFound(response, request)
		return
	}
	if still {
		file.StoredKey, file.Mimetype, file.Name = file.ThumbKey, "image/jpeg", file.ID+".jpg"
		if file.StoredKey == "" {
			http.NotFound(response, request)
			return
		}
	}
	bytes, err := area.Open(ctx, file.StoredKey)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	defer bytes.Close()
	response.Header().Set("Cache-Control", "private, max-age=3600")
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: filenames.Kept(file.Name), Type: file.Mimetype, Modified: bytes.ModTime()},
		request.URL.Query().Get("download") != "", bytes); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
	}
}
