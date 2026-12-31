package app

import (
	"errors"
	"net/http"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"leafen.org/leafen/internal/servedfiles"
)

// How the documents' stored files go out, for every way they do: the app's
// file address, a public page's, an administrator's, an app endpoint's. What
// each goes as — its type, its policy, whether it is always saved, whether its
// cleaned drawing goes instead, how a text's letters are written — is
// servedfiles's, as for every service; its bytes go from the documents' own
// file store, which opens in place the kinds it knows by the bytes themselves
// and serves them under its sandbox.

// setStoredFileServing writes on a response how a stored file goes out, before
// anything else of it, and gives that decision to serveStoredFile.
func setStoredFileServing(header http.Header, request *http.Request, name, storedType string) servedfiles.Serving {
	save, _ := strconv.ParseBool(request.URL.Query().Get("download"))
	serving := servedfiles.Decide(name, storedType, save)
	header.Set("Content-Type", serving.Type)
	header.Set("X-Content-Type-Options", "nosniff")
	if serving.Policy != "" {
		header.Set("Content-Security-Policy", serving.Policy)
	}
	if serving.Save {
		header.Set("Content-Disposition", "attachment")
	}
	return serving
}

// serveStoredFile sends a stored file as setStoredFileServing decided, under
// the name given: its bytes from the file store, a text's saying how its
// letters are written, or its cleaned drawing. A drawing too large to clean,
// or not an SVG drawing after all, goes as its bytes, to save.
func serveStoredFile(
	fsys *filesystem.System,
	res http.ResponseWriter,
	req *http.Request,
	fileKey, name string,
	serving servedfiles.Serving,
) error {
	if refused, err := keepPlayerHere(fsys, res, req, fileKey, serving); err != nil || refused {
		return err
	}
	if !serving.Drawing {
		if err := sayStoredTextCharset(fsys, res.Header(), fileKey, serving); err != nil {
			return err
		}
		return serveNamedFile(fsys, res, req, fileKey, name)
	}
	reader, err := fsys.GetReader(fileKey)
	if err != nil {
		return err
	}
	defer reader.Close()
	res, done, held := servedfiles.Hold(req.Context(), res)
	if !held {
		return nil
	}
	defer done()
	cleaned, drop, err := servedfiles.CleanedDrawing(req.Context(), res, reader)
	defer drop()
	if errors.Is(err, servedfiles.ErrNoRoom) {
		servedfiles.RefuseBusy(res)
		return nil
	}
	if err != nil {
		return err
	}
	header := res.Header()
	if cleaned == nil {
		saved := servedfiles.Saved()
		header.Set("Content-Type", saved.Type)
		header.Set("Content-Security-Policy", saved.Policy)
		return fsys.Serve(namedFileWriter{ResponseWriter: res, name: name}, req, fileKey, name)
	}
	header.Set("Content-Disposition", servedfiles.Disposition("attachment", name))
	if header.Get("Cache-Control") == "" {
		header.Set("Cache-Control", "max-age=2592000, stale-while-revalidate=86400")
	}
	http.ServeContent(res, req, name, reader.ModTime(), cleaned)
	return nil
}

// keepPlayerHere refuses a player a stored file that would send it elsewhere for
// what to play, saying that it did, and has one kept as a film or a sound open
// in place for nobody else either (servedfiles.PlaysElsewhere).
func keepPlayerHere(fsys *filesystem.System, res http.ResponseWriter, req *http.Request, fileKey string, serving servedfiles.Serving) (bool, error) {
	if !serving.Plays() && !servedfiles.AsksAsPlayer(req) {
		return false, nil
	}
	reader, err := fsys.GetReader(fileKey)
	if err != nil {
		return false, err
	}
	defer reader.Close()
	if refused, err := servedfiles.KeptFromPlayer(req, reader); err != nil || refused {
		if refused {
			servedfiles.RefusePlay(res)
		}
		return refused, err
	}
	if !serving.Plays() {
		return false, nil
	}
	elsewhere, err := servedfiles.PlaysElsewhere(reader)
	if err != nil || !elsewhere {
		return false, err
	}
	saved, header := servedfiles.Saved(), res.Header()
	header.Set("Content-Type", saved.Type)
	header.Set("Content-Security-Policy", saved.Policy)
	header.Set("Content-Disposition", "attachment")
	header.Set("Cache-Control", "no-store")
	return false, nil
}

// sayStoredTextCharset writes beside the type a stored text goes out as, if
// it goes as one, how its letters are written, for which its start is read.
func sayStoredTextCharset(fsys *filesystem.System, header http.Header, fileKey string, serving servedfiles.Serving) error {
	served := header.Get("Content-Type")
	if !servedfiles.IsText(served) {
		return nil
	}
	reader, err := fsys.GetReader(fileKey)
	if err != nil {
		return err
	}
	defer reader.Close()
	if served, err = serving.WithCharset(served, reader); err != nil {
		return err
	}
	header.Set("Content-Type", served)
	return nil
}

// serveStoredFileAsAnswer sends a stored file as an answer whose headers are
// set already, as an app endpoint's: a type the answer names is decided on as
// the record's would be, the answer's policy stays, and the file is always
// saved.
func serveStoredFileAsAnswer(event *core.RequestEvent, fsys *filesystem.System, record *core.Record) error {
	header := event.Response.Header()
	stated, policy := header.Get("Content-Type"), header.Get("Content-Security-Policy")
	if stated == "" {
		stated = record.GetString("content_type")
	}
	serving := setStoredFileServing(header, event.Request, record.GetString("original_name"), stated)
	if policy != "" {
		header.Set("Content-Security-Policy", policy)
	}
	header.Set("Content-Disposition", "attachment")
	return serveStoredFile(fsys, event.Response, event.Request, record.BaseFilesPath()+"/"+record.GetString("blob"),
		record.GetString("original_name"), serving)
}
