package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"leafen.org/leafen/internal/servedfiles"
)

// serveNamedFile is the filesystem's Serve with the file's name written in
// the standard form (servedfiles.Disposition): the filesystem writes it quoted
// as it is, which WebKit refuses the whole response for where the name isn't
// English. How many are on their way to who has no sign-in is bounded
// (servedfiles.Hold).
func serveNamedFile(fsys *filesystem.System, res http.ResponseWriter, req *http.Request, fileKey, name string) error {
	res, done, held := servedfiles.Hold(req.Context(), res)
	if !held {
		return nil
	}
	defer done()
	return fsys.Serve(namedFileWriter{ResponseWriter: res, name: name}, req, fileKey, name)
}

type namedFileWriter struct {
	http.ResponseWriter
	name string
}

func (w namedFileWriter) WriteHeader(status int) {
	header := w.Header()
	if value := header.Get("Content-Disposition"); value != "" {
		kind, _, _ := strings.Cut(value, ";")
		header.Set("Content-Disposition", servedfiles.Disposition(strings.TrimSpace(kind), w.name))
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w namedFileWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
