package v3

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/thumbs"
	"leafen.org/leafen/internal/pdfpages"
	"leafen.org/leafen/internal/servedfiles"
)

// A file seen and not taken: someone who may open a file whose download is
// barred (mayTakeContent) is shown it as Google's preview shows it, drawn by
// the server — a picture drawn anew, a PDF's pages as pictures, a text's
// words — and never given its bytes. Films and sounds are played from an
// address that answers a player alone, as they can be shown no other way.
// Any reader may ask; one who may take the file has its bytes instead.

const (
	// seenTextMost is how much of a text is shown, as the preview shows.
	seenTextMost = 2 << 20
	// seenWait is how long drawing may take: the first PDF on a computer
	// waits for the engine to be made ready (internal/pdfpages).
	seenWait = 5 * time.Minute
	// pageWidthLeast keeps pages asked at many sizes to a few.
	pageWidthLeast = 160
)

func (api *API) seenRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle("GET "+Root+"files/{fileId}/preview/picture", api.seenBy(api.seenPicture))
	handle("GET "+Root+"files/{fileId}/preview/text", api.seenBy(api.seenText))
	handle("GET "+Root+"files/{fileId}/preview/pages", api.seenBy(api.seenPages))
	handle("GET "+Root+"files/{fileId}/preview/pages/{page}", api.seenBy(api.seenPage))
	handle("GET "+Root+"files/{fileId}/preview/stream", api.seenBy(api.seenStream))
	handle(PagesRoute, api.givePages)
}

// seenBy finds the file for a reader and where its content is.
func (api *API) seenBy(show func(http.ResponseWriter, *http.Request, member, *file, string)) func(http.ResponseWriter, *http.Request, member) {
	return func(response http.ResponseWriter, request *http.Request, person member) {
		id := request.PathValue("fileId")
		item, _, err := api.find(request.Context(), api.store.DB(), person, id, "reader")
		if !api.answerFind(response, id, err) {
			return
		}
		if item.isFolder() || item.isShortcut() || !item.HeadRevision.Valid {
			writeNoPreview(response)
			return
		}
		var blob string
		if err := api.store.DB().QueryRowContext(request.Context(), `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&blob); err != nil {
			writeBackendError(response)
			return
		}
		api.read(person, item)
		show(response, request, person, item, blob)
	}
}

// writeNoPreview answers that a file has no preview the server can draw.
func writeNoPreview(response http.ResponseWriter) {
	writeError(response, http.StatusUnprocessableEntity, "previewUnavailable", "The file has no preview.")
}

// writeSeen answers a drawn picture. It is the person's own, kept by their
// browser while the page shows it.
func writeSeen(response http.ResponseWriter, request *http.Request, picture []byte) {
	response.Header().Set("Cache-Control", "private, max-age=3600")
	servedfiles.ServeSignedIn(response, request, servedfiles.File{Name: "preview.jpg", Type: "image/jpeg"}, bytes.NewReader(picture))
}

func (api *API) seenPicture(response http.ResponseWriter, request *http.Request, _ member, item *file, blob string) {
	if !thumbs.Draws(item.MimeType) {
		writeNoPreview(response)
		return
	}
	content, ok := api.openKey(response, request, blob)
	if !ok {
		return
	}
	defer content.Close()
	ctx, stop := context.WithTimeout(request.Context(), seenWait)
	defer stop()
	picture, err := thumbs.DrawWhole(ctx, content, item.Size.Int64)
	switch {
	case errors.Is(err, thumbs.ErrNone):
		writeNoPreview(response)
	case err != nil:
		writeError(response, http.StatusServiceUnavailable, "backendError", "Backend Error")
	default:
		writeSeen(response, request, picture.JPEG)
	}
}

// seenText answers a text's start, as bytes the screen reads the characters
// of as it does the file's own.
func (api *API) seenText(response http.ResponseWriter, request *http.Request, _ member, item *file, blob string) {
	base, _, _ := strings.Cut(item.MimeType, ";")
	if !strings.HasPrefix(base, "text/") && !readsAsText(base) {
		writeNoPreview(response)
		return
	}
	content, ok := api.openKey(response, request, blob)
	if !ok {
		return
	}
	defer content.Close()
	start, err := io.ReadAll(io.LimitReader(content, seenTextMost))
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"data": base64.StdEncoding.EncodeToString(start), "cut": item.Size.Int64 > int64(len(start))})
}

// readsAsText says whether a kind that isn't named a text is one to read, as
// the screens show it.
func readsAsText(mimeType string) bool {
	switch mimeType {
	case "application/json", "application/xml", "application/javascript", "application/x-javascript", "application/x-sh", "application/x-yaml",
		"application/yaml", "application/toml", "application/sql", "application/x-httpd-php", "application/typescript":
		return true
	}
	return strings.HasSuffix(mimeType, "+json") || strings.HasSuffix(mimeType, "+xml") && mimeType != "image/svg+xml"
}

// writePagesError says why a document's pages can't be drawn.
func writePagesError(response http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pdfpages.ErrProtected):
		writeError(response, http.StatusUnprocessableEntity, "previewProtected", "The file is protected by a password.")
	case errors.Is(err, errPagesPending):
		writeError(response, http.StatusUnprocessableEntity, "previewPending", "The file's preview isn't made yet.")
	case errors.Is(err, pdfpages.ErrUnreadable):
		writeNoPreview(response)
	default:
		writeError(response, http.StatusServiceUnavailable, "backendError", "The file's pages can't be drawn now.")
	}
}

func (api *API) seenPages(response http.ResponseWriter, request *http.Request, _ member, item *file, blob string) {
	ctx, stop := context.WithTimeout(request.Context(), seenWait)
	defer stop()
	source, err := api.seenDocument(ctx, item, blob)
	if err != nil {
		writePagesError(response, err)
		return
	}
	sizes, err := pdfpages.Pages(ctx, source)
	if err != nil {
		writePagesError(response, err)
		return
	}
	pages := make([]map[string]float64, len(sizes))
	for at, size := range sizes {
		pages[at] = map[string]float64{"width": size.Width, "height": size.Height}
	}
	answer := map[string]any{"pages": pages}
	// A workbook's pages are its sheets' (seen_sheets.go).
	sheets, err := api.sheetsShown(ctx, item)
	if err == nil && len(sheets) > 0 {
		answer["sheets"] = sheets
	}
	// Pages that stop short of their document say how many pages it has, a
	// workbook's how many sheets.
	switch all := api.pagesAll(ctx, item); {
	case len(sheets) > 0 && all > len(sheets):
		answer["cut"] = map[string]int{"sheets": all}
	case len(sheets) == 0 && all > len(sizes):
		answer["cut"] = map[string]int{"pages": all}
	}
	writeJSON(response, http.StatusOK, answer)
}

func (api *API) seenPage(response http.ResponseWriter, request *http.Request, _ member, item *file, blob string) {
	page, err := strconv.Atoi(request.PathValue("page"))
	if err != nil || page < 1 {
		writeNoPreview(response)
		return
	}
	width, err := strconv.Atoi(request.URL.Query().Get("width"))
	if err != nil || width < 1 {
		width = 1600
	}
	// By steps of 160, so that a page is drawn at a few sizes whatever is asked.
	width = (min(width, pdfpages.WidthMost) + pageWidthLeast - 1) / pageWidthLeast * pageWidthLeast
	ctx, stop := context.WithTimeout(request.Context(), seenWait)
	defer stop()
	source, err := api.seenDocument(ctx, item, blob)
	if err != nil {
		writePagesError(response, err)
		return
	}
	picture, err := pdfpages.Draw(ctx, source, page-1, width)
	if err != nil {
		writePagesError(response, err)
		return
	}
	writeSeen(response, request, picture)
}

// seenStream answers where a film or a sound is played from.
func (api *API) seenStream(response http.ResponseWriter, _ *http.Request, person member, item *file, _ string) {
	if !plays(item.MimeType) {
		writeNoPreview(response)
		return
	}
	until := time.Now().Add(contentLife).Unix()
	caller, _ := through(person.Identity)
	key := strings.Join([]string{person.UserID, item.ID, playedOnly, base64.RawURLEncoding.EncodeToString([]byte(caller)), strconv.FormatInt(until, 10),
		contentSignature(person.UserID, item.ID, playedOnly, caller, until)}, ".")
	writeJSON(response, http.StatusOK, map[string]any{"url": ContentPath + key})
}

// playedOnly stands in a content address, in a version's place, for the
// file's current content played and nothing else.
const playedOnly = "played"

func plays(mimeType string) bool {
	return strings.HasPrefix(mimeType, "video/") || strings.HasPrefix(mimeType, "audio/")
}

// byPlayer says whether a player on one of the server's own pages asks, as
// the browser says it: an address opened or fetched any other way isn't one.
func byPlayer(request *http.Request) bool {
	dest, site := request.Header.Get("Sec-Fetch-Dest"), request.Header.Get("Sec-Fetch-Site")
	return (dest == "video" || dest == "audio") && site == "same-origin"
}
