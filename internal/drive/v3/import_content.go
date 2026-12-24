package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// A file's bytes as they are sent to an import's door, one file a request:
// by its ID at the source or its path, or by WebDAV as rclone copies. They go
// in as an archive's do (import_place.go), once: sent again, a file that is
// here stays as it is, so whatever sends them may start over after a cut.

// listedFile is what a list said of a file, as much as taking it needs.
type listedFile struct {
	named, state, versions string
	incoming
}

// listedAt is the file a list gives an ID or a path; a path no list named is
// taken as it is.
func (run *importRun) listedAt(ctx context.Context, id, at string) (*listedFile, error) {
	query, args := `INDEXED BY import_listed_target WHERE place = ? AND target = ?`, []any{run.place, at}
	if id != "" {
		query, args = `INDEXED BY import_listed_source WHERE place = ? AND source_id = ? AND source_id <> ''`, []any{run.place, id}
	}
	file := &listedFile{}
	err := run.api.store.DB().QueryRowContext(ctx, `SELECT named, target, size, sign, modified, state, versions FROM import_listed
		`+query+` AND folder = 0 ORDER BY import_id = ? DESC LIMIT 1`, append(args, run.id)...).
		Scan(&file.named, &file.path, &file.size, &file.sign, &file.modified, &file.state, &file.versions)
	if errors.Is(err, sql.ErrNoRows) {
		if id != "" {
			return nil, &apiError{status: http.StatusNotFound, reason: "notFound", message: "No file of the list has the ID " + id + ": send the list first."}
		}
		return &listedFile{incoming: incoming{path: at, size: -1}}, nil
	}
	return file, err
}

// arrive takes a file's bytes and writes it, and says what that did:
// imported, updated, unchanged, or left with why.
func (run *importRun) arrive(ctx context.Context, file *listedFile, sent io.Reader, size int64) (string, string, error) {
	if file.path == "" || importJunk(file.path) {
		_, _ = io.Copy(io.Discard, sent)
		return "left", "junk", nil
	}
	if file.state == "notWanted" {
		_, _ = io.Copy(io.Discard, sent)
		return "left", "notWanted", nil
	}
	body, err := run.put(ctx, sent, size, path.Base(file.path))
	if err != nil {
		return "", "", err
	}
	one := file.incoming
	one.body = body
	if !matches(one.sign, body) {
		run.api.dropPieces(ctx, body.pieces)
		return "", "", importRefused("unlike")
	}
	if one.sign == "" {
		one.sign = "sha256:" + body.sha256 + ":" + strconv.FormatInt(body.size, 10)
	}
	if err := run.makePlace(ctx); err != nil {
		run.api.dropPieces(ctx, body.pieces)
		return "", "", err
	}
	did, reason := "unchanged", ""
	listedSize := one.size
	one.size = body.size
	err = run.commit(ctx, func(q querier, tally *importTally) error {
		if err := run.open(ctx, q); err != nil {
			return err
		}
		if err := run.take(ctx, q, &one, tally); err != nil {
			return err
		}
		switch {
		case tally.imported > 0:
			did = "imported"
		case tally.updated > 0:
			did = "updated"
		case len(tally.failures) > 0:
			did, reason = "left", tally.failures[0].Reason
		}
		if file.named == "" {
			// No list counted it.
			_, err := q.ExecContext(ctx, `UPDATE imports SET files = files + 1, bytes = bytes + ? WHERE id = ?`, body.size, run.id)
			return err
		}
		state := "in"
		if did == "left" {
			state = "told"
		}
		marked, err := q.ExecContext(ctx, `UPDATE import_listed SET state = ? WHERE place = ? AND named = ? AND state = 'needed'`, state, run.place, file.named)
		if err != nil {
			return err
		}
		if n, err := marked.RowsAffected(); err != nil || n == 0 {
			// Sent again: the list counted it once.
			tally.files, tally.bytes, tally.unchanged = 0, 0, 0
			return err
		}
		if listedSize < 0 {
			_, err = q.ExecContext(ctx, `UPDATE imports SET bytes = bytes + ? WHERE id = ?`, body.size, run.id)
		}
		return err
	})
	if err != nil {
		run.api.dropPieces(ctx, body.pieces)
	}
	return did, reason, err
}

// matches says whether bytes are the ones the source's mark is of, where the
// mark is one the drive reckons too.
func matches(sign string, body *content) bool {
	kind, rest, _ := strings.Cut(sign, ":")
	hash, _, _ := strings.Cut(rest, ":")
	switch kind {
	case "md5":
		return hash == body.md5
	case "sha256":
		return hash == body.sha256
	}
	return true
}

// receiveContent takes a file's bytes: by id or path, the current content;
// with version, an earlier version's, of a file that is here.
func (api *API) receiveContent(response http.ResponseWriter, request *http.Request, run *importRun, one *importRow) {
	ctx := request.Context()
	values := request.URL.Query()
	at := strings.TrimPrefix(path.Clean("/"+values.Get("path")), "/")
	if values.Get("id") == "" && at == "" {
		writeInvalid(response, "Say which file it is: id, its ID at the source, or path.")
		return
	}
	file, err := run.listedAt(ctx, values.Get("id"), at)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if given := factsTime(values.Get("modifiedTime")); given != "" {
		file.modified = given
	}
	if version := values.Get("version"); version != "" {
		did, err := run.arriveVersion(ctx, file, version, values.Get("keepForever") == "true", request.Body, request.ContentLength)
		if err != nil {
			doorFailure(response, err)
			return
		}
		writeJSON(response, http.StatusOK, written(importArrivedWire{Path: file.path, Version: version, State: did}))
		return
	}
	did, reason, err := run.arrive(ctx, file, request.Body, request.ContentLength)
	if err != nil {
		doorFailure(response, err)
		return
	}
	answer := importArrivedWire{Path: file.path, State: did}
	if reason != "" {
		answer.Reason, answer.Message = reason, importReason(reason)
	}
	writeJSON(response, http.StatusOK, written(answer))
}

// versionOrigin is the name an earlier version of an item is kept under.
func versionOrigin(fileID, version string) string {
	return "//version/" + fileID + "/" + version
}

// versionsHeld are the earlier versions an item has of those at its source.
func (run *importRun) versionsHeld(ctx context.Context, at string) (map[string]bool, error) {
	origins, err := idsOf(ctx, run.api.store.DB(), `SELECT v.origin FROM import_items i JOIN import_items v ON v.place = i.place
		AND v.origin >= '//version/' || i.file_id || '/' AND v.origin < '//version/' || i.file_id || '0' WHERE i.place = ? AND i.origin = ?`, run.place, at)
	held := map[string]bool{}
	for _, origin := range origins {
		held[origin[strings.LastIndexByte(origin, '/')+1:]] = true
	}
	return held, err
}

// arriveVersion takes an earlier version of a file that is here, into its
// version history at its own time; the file's current content stays. It
// keeps as the drive keeps any version: thirty days, or for good when the
// source kept it so.
func (run *importRun) arriveVersion(ctx context.Context, file *listedFile, version string, forever bool, sent io.Reader, size int64) (string, error) {
	modified := file.modified
	var listed []listedVersion
	_ = json.Unmarshal([]byte(file.versions), &listed)
	for _, one := range listed {
		if one.ID == version {
			if at := factsTime(one.ModifiedTime); at != "" {
				modified = at
			}
			forever = forever || one.KeepForever
		}
	}
	if modified == "" {
		return "", invalid("An earlier version needs its modifiedTime, in the list or the address.")
	}
	known, err := run.knownAt(ctx, run.api.store.DB(), []string{file.path})
	if err != nil {
		return "", err
	}
	here := known[file.path]
	if here == nil || here.gone {
		_, _ = io.Copy(io.Discard, sent)
		return "", &apiError{status: http.StatusConflict, reason: "conflict", message: "The file isn't here: send its current content first."}
	}
	origin := versionOrigin(here.id, version)
	body, err := run.put(ctx, sent, size, path.Base(file.path))
	if err != nil {
		return "", err
	}
	did := "imported"
	err = run.commit(ctx, func(q querier, _ *importTally) error {
		if held, err := run.knownAt(ctx, q, []string{origin}); err != nil || held[origin] != nil {
			did = "unchanged"
			run.api.dropPieces(ctx, body.pieces)
			return err
		}
		item, _, err := run.api.find(ctx, q, run.person, here.id, "writer")
		if err != nil {
			return findError(here.id, err)
		}
		revision := NewID()
		if err := insertRevision(ctx, q, revision, item.ID, run.person, item.MimeType, body, modified); err != nil {
			return err
		}
		if forever {
			if _, err := q.ExecContext(ctx, `UPDATE revisions SET keep_forever = 1 WHERE id = ?`, revision); err != nil {
				return err
			}
		}
		return run.remember(ctx, q, origin, item.ID, "", revision, version, item.ID)
	})
	if err != nil {
		run.api.dropPieces(ctx, body.pieces)
	}
	return did, err
}

// serveDoorDav answers the little of WebDAV a program that copies files to
// a server asks: making a folder, putting a file — with the time it has at
// its source, X-OC-Mtime, as ownCloud's clients send it — and reading back
// what it put, with its MD5 to check by. Nothing is moved, deleted or read
// here.
func (api *API) serveDoorDav(response http.ResponseWriter, request *http.Request, run *importRun, one *importRow) {
	ctx := request.Context()
	at := strings.TrimPrefix(path.Clean("/"+request.PathValue("path")), "/")
	response.Header().Set("DAV", "1")
	fail := func(err error) {
		var refused *apiError
		var stop importStop
		var unlike importRefused
		status := http.StatusInternalServerError
		switch {
		case errors.As(err, &stop):
			if status = http.StatusConflict; stop == "storageQuotaExceeded" || stop == "serverFull" {
				status = http.StatusInsufficientStorage
			}
		case errors.As(err, &unlike):
			status = http.StatusUnprocessableEntity
		case errors.As(err, &refused):
			status = refused.status
		case errors.Is(err, errImportEnded):
			status = http.StatusConflict
		default:
			noteFailure(err)
			err = errors.New("The drive couldn't do that now.")
		}
		http.Error(response, err.Error(), status)
	}
	switch request.Method {
	case http.MethodOptions:
		response.Header().Set("Allow", "OPTIONS, PROPFIND, MKCOL, PUT")
	case "MKCOL":
		if at == "" {
			http.Error(response, "It is there already.", http.StatusMethodNotAllowed)
			return
		}
		err := run.makePlace(ctx)
		if err == nil {
			err = run.commit(ctx, func(q querier, tally *importTally) error {
				if err := run.open(ctx, q); err != nil {
					return err
				}
				return run.take(ctx, q, &incoming{path: at, folder: true}, tally)
			})
		}
		if err != nil {
			fail(err)
			return
		}
		response.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		file, err := run.listedAt(ctx, "", at)
		if err == nil {
			if seconds, parsed := strconv.ParseFloat(request.Header.Get("X-OC-Mtime"), 64); parsed == nil && file.modified == "" {
				file.modified = time.UnixMilli(int64(seconds * 1000)).UTC().Format(timeLayout)
			}
			_, _, err = run.arrive(ctx, file, request.Body, request.ContentLength)
		}
		if err != nil {
			fail(err)
			return
		}
		response.Header().Set("X-OC-Mtime", "accepted")
		response.WriteHeader(http.StatusCreated)
	case "PROPFIND":
		api.doorFind(response, request, run, at)
	default:
		http.Error(response, "Only files and folders are put here.", http.StatusMethodNotAllowed)
	}
}

// doorFind answers a PROPFIND on one thing put through a door, or on a
// folder — never with what is in it: what has to come the list says.
func (api *API) doorFind(response http.ResponseWriter, request *http.Request, run *importRun, at string) {
	ctx := request.Context()
	_, _ = io.Copy(io.Discard, io.LimitReader(request.Body, 1<<16))
	var size int64
	var modified, md5 string
	folder := at == ""
	if !folder {
		err := api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(f.size, 0), COALESCE(f.modified_time, ''), COALESCE(f.md5_checksum, '')
			FROM import_items i JOIN files f ON f.id = i.file_id WHERE i.place = ? AND i.origin = ?`, run.place, at).Scan(&size, &modified, &md5)
		if errors.Is(err, sql.ErrNoRows) {
			err = api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM import_items WHERE place = ? AND origin = ?)`, run.place, at+"/").Scan(&folder)
			if err == nil && !folder {
				http.Error(response, "Not found.", http.StatusNotFound)
				return
			}
		}
		if err != nil {
			noteFailure(err)
			http.Error(response, "The drive couldn't do that now.", http.StatusInternalServerError)
			return
		}
	}
	address := DoorPath + run.id + "/dav/"
	if at != "" {
		parts := strings.Split(at, "/")
		for index, part := range parts {
			parts[index] = url.PathEscape(part)
		}
		address += strings.Join(parts, "/")
		if folder {
			address += "/"
		}
	}
	var out strings.Builder
	out.WriteString(xml.Header + `<D:multistatus xmlns:D="DAV:" xmlns:oc="http://owncloud.org/ns"><D:response><D:href>` + xmlEscape(address) + `</D:href><D:propstat><D:prop>`)
	if folder {
		out.WriteString(`<D:resourcetype><D:collection/></D:resourcetype>`)
	} else {
		when, _ := time.Parse(timeLayout, modified)
		out.WriteString(`<D:resourcetype/><D:getcontentlength>` + strconv.FormatInt(size, 10) + `</D:getcontentlength><D:getlastmodified>` +
			when.UTC().Format(http.TimeFormat) + `</D:getlastmodified>`)
		if md5 != "" {
			out.WriteString(`<oc:checksums><oc:checksum>MD5:` + md5 + `</oc:checksum></oc:checksums>`)
		}
	}
	out.WriteString(`</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`)
	response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	response.WriteHeader(http.StatusMultiStatus)
	_, _ = fmt.Fprint(response, out.String())
}
