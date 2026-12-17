package messenger

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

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
	until := w.now().Add(linkLife).Truncate(time.Hour).Add(time.Hour).Unix()
	sig, err := w.sign(ctx, "file:"+file.ID, until)
	if err != nil {
		return ""
	}
	link := fmt.Sprintf("%sfiles/%s/%s?exp=%d&sig=%s", Prefix, file.ID, url.PathEscape(file.Name), until, sig)
	if download {
		link += "&download=1"
	}
	return link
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
	}
	if !w.signedOK(ctx, what, request.URL.Query()) {
		http.Error(response, "invalid_signature", http.StatusForbidden)
		return
	}
	file, err := data.FileByID(ctx, id)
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
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: file.Name, Type: file.Mimetype, Modified: bytes.ModTime()},
		request.URL.Query().Get("download") != "", bytes); err != nil {
		guard.Failed("file answered", err)
		http.Error(response, "file_unreadable", http.StatusInternalServerError)
	}
}
