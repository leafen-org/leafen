package messenger

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/pdfpages"
)

// A PDF opens in the screens' file view with its pages drawn by the server
// (internal/pdfpages, the one place a PDF is drawn in Go), as Slack's view
// shows a PDF's pages: files.info says its pages' sizes when asked (pages),
// and its signed address draws one of them as a picture (page, counted from
// 0, and width, in pixels). The names are ours.

// pdfPageWidth is how wide a page is drawn when the address says no width.
const pdfPageWidth = 1600

// isPDF says whether a file is a PDF, by its type or its kind.
func isPDF(file store.File) bool {
	return file.Mimetype == "application/pdf" || file.Filetype == "pdf"
}

// pdfOf is a file's PDF as the engine reads it: its content, read once
// however many of its pages are drawn, of the most the engine opens.
func (w *web) pdfOf(data *store.Store, file store.File) pdfpages.Source {
	return pdfpages.Source{Key: "messenger:" + file.ID + ":" + file.StoredKey, Read: func(ctx context.Context) ([]byte, error) {
		bytes, _, err := w.bytesOf(ctx, data, file)
		if err != nil {
			return nil, err
		}
		defer bytes.Close()
		read, err := io.ReadAll(io.LimitReader(bytes, pdfpages.BytesMost+1))
		if err == nil && len(read) > pdfpages.BytesMost {
			err = pdfpages.ErrUnreadable
		}
		return read, err
	}}
}

// filePages puts a PDF's pages' sizes on its object, each [width, height] in
// points (page_sizes); nothing for a file that isn't one or that the engine
// can't read now, which the screens show as a file with no preview.
func (w *web) filePages(ctx context.Context, me caller, file store.File, object map[string]any) {
	if !isPDF(file) || file.Given() || file.Size > pdfpages.BytesMost {
		return
	}
	sizes, err := pdfpages.Pages(ctx, w.pdfOf(me.data, file))
	if err != nil {
		return
	}
	pages := make([][2]float64, 0, len(sizes))
	for _, size := range sizes {
		pages = append(pages, [2]float64{math.Round(size.Width*10) / 10, math.Round(size.Height*10) / 10})
	}
	object["page_sizes"] = pages
}

// servePDFPage answers a page of a PDF at the file's signed address, as a
// picture: a page past its end or a file the engine can't read is none, an
// engine busy past its time is asked again later.
func (w *web) servePDFPage(response http.ResponseWriter, request *http.Request, data *store.Store, file store.File) {
	query := request.URL.Query()
	page, err := strconv.Atoi(query.Get("page"))
	width := pdfPageWidth
	if err == nil && query.Has("width") {
		width, err = strconv.Atoi(query.Get("width"))
	}
	if err != nil || width < 1 || !isPDF(file) || file.Size > pdfpages.BytesMost {
		http.NotFound(response, request)
		return
	}
	drawn, err := pdfpages.Draw(request.Context(), w.pdfOf(data, file), page, width)
	switch {
	case errors.Is(err, pdfpages.ErrUnavailable):
		http.Error(response, "pdf_engine_unavailable", http.StatusServiceUnavailable)
		return
	case err != nil:
		if !errors.Is(err, pdfpages.ErrProtected) && !errors.Is(err, pdfpages.ErrUnreadable) {
			guard.Failed("pdf page drawn", err)
		}
		http.NotFound(response, request)
		return
	}
	header := response.Header()
	header.Set("Content-Type", "image/jpeg")
	header.Set("Cache-Control", "private, max-age=3600")
	header.Set("X-Content-Type-Options", "nosniff")
	_, _ = response.Write(drawn)
}
