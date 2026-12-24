//go:build !leafen_noapps

package app

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A closed network's catalog comes as a form of its name, its list key and
// its bundle file (POST /admin/apps/catalogs/upload). The form is read once,
// part by part as it comes, straight from its sender: the bundle goes into
// a spool, handed to the disk a window at a time (stored_file_write_pace.go),
// and is read from there — never whole in memory, nor first copied by the
// router or into the temporary folder on its way.

// appCatalogFormValueBytes is the most a value of the form beside its bundle
// is read to.
const appCatalogFormValueBytes = 64 << 10

// appCatalogBundleSent is a catalog's form as it was read: its bundle
// spooled in dir, which remove takes away.
type appCatalogBundleSent struct {
	dir, path       string
	size            int64
	name, publicKey string
}

func (sent appCatalogBundleSent) remove() {
	if sent.dir != "" {
		_ = os.RemoveAll(sent.dir)
	}
}

// receiveAppCatalogBundle reads a catalog's form: the first value of name and
// of publicKey, and the first part named bundle into a spool.
func receiveAppCatalogBundle(event *core.RequestEvent) (sent appCatalogBundleSent, err error) {
	mediaType, params, parseErr := mime.ParseMediaType(event.Request.Header.Get("Content-Type"))
	if parseErr != nil || mediaType != "multipart/form-data" || params["boundary"] == "" || event.Request.Body == nil {
		return sent, refuse(errAppCatalogInvalid, "the body isn't a multipart form")
	}
	readBodyOnce(event)
	sent.dir, err = serverSpoolDir(event.App.DataDir(), "app-catalog")
	if err != nil {
		return sent, err
	}
	defer func() {
		if err != nil {
			sent.remove()
		}
	}()
	sent.path = filepath.Join(sent.dir, "bundle.zip")
	spool, err := os.OpenFile(sent.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return sent, err
	}
	defer spool.Close()
	reader := multipart.NewReader(event.Request.Body, params["boundary"])
	named, keyed, bundled := false, false, false
	for {
		part, nextErr := reader.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return sent, refuse(errAppCatalogInvalid, "the body isn't a multipart form")
		}
		switch field := part.FormName(); {
		case field == "name" && !named:
			named = true
			sent.name, err = appCatalogFormValue(part, field)
		case field == "publicKey" && !keyed:
			keyed = true
			sent.publicKey, err = appCatalogFormValue(part, field)
		case field == "bundle" && !bundled:
			bundled = true
			sent.size, err = spoolAppCatalogBundle(event.App, part, spool)
		}
		_ = part.Close()
		if err != nil {
			return sent, err
		}
	}
	if sent.size == 0 {
		return sent, refuse(errAppCatalogInvalid, "bundle is missing: send the catalog's bundle file as bundle")
	}
	if err := spool.Close(); err != nil {
		return sent, err
	}
	return sent, nil
}

// appCatalogFormValue reads a value of the form, which is short.
func appCatalogFormValue(part *multipart.Part, field string) (string, error) {
	value, err := io.ReadAll(io.LimitReader(part, appCatalogFormValueBytes+1))
	if err != nil {
		return "", refuse(errAppCatalogInvalid, "the body isn't a multipart form")
	}
	if len(value) > appCatalogFormValueBytes {
		return "", refuse(errAppCatalogInvalid, "%s is at most %d bytes", field, appCatalogFormValueBytes)
	}
	return string(value), nil
}

// spoolAppCatalogBundle writes the bundle into its spool as it comes, up to
// the most a bundle may be.
func spoolAppCatalogBundle(app core.App, part *multipart.Part, spool *os.File) (int64, error) {
	writer := &pacedSpoolWriter{file: spool}
	written, err := io.Copy(writer, io.LimitReader(part, appCatalogBundleMaxBytes+1))
	switch {
	case err != nil && writer.err != nil && diskFull(writer.err):
		return 0, dataDiskRefusal(app, dataDiskPartsBytes(writer.size))
	case err != nil && writer.err != nil:
		return 0, writer.err
	case err != nil:
		return 0, refuse(errAppCatalogInvalid, "bundle can't be read")
	case written > appCatalogBundleMaxBytes:
		return 0, refuse(errAppCatalogInvalid, "bundle is at most %d bytes", appCatalogBundleMaxBytes)
	}
	return written, nil
}
