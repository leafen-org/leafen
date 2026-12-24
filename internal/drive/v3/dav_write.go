package v3

// The drive as a WebDAV disk (dav.go): what changes it — a file put, a
// folder made, an item deleted, moved or copied, a lock as office apps ask
// one — and the following of an office app's save around a document
// (save to a temporary name, delete or rename the document, rename the
// temporary one over it), which keeps the document's ID, versions and
// sharing.

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// davMoment is how long an office app's save around a document is followed.
const davMoment = 2 * time.Minute

// davTrail keeps, a moment, the documents an office app just deleted or
// renamed away, by folder and name: a file that then takes the name is the
// document's new content.
var davTrail = struct {
	sync.Mutex
	gone map[string]davGone
}{gone: map[string]davGone{}}

type davGone struct {
	id      string
	deleted bool
	at      time.Time
	newName string
}

func davKey(userID, folder, name string) string {
	return userID + "\x00" + folder + "\x00" + strings.ToLower(name)
}

func davRemember(userID, folder, name string, gone davGone) {
	davTrail.Lock()
	defer davTrail.Unlock()
	now := time.Now()
	for key, kept := range davTrail.gone {
		if now.Sub(kept.at) > davMoment {
			delete(davTrail.gone, key)
		}
	}
	gone.at = now
	davTrail.gone[davKey(userID, folder, name)] = gone
}

func davRecall(userID, folder, name string) (davGone, bool) {
	davTrail.Lock()
	defer davTrail.Unlock()
	gone, ok := davTrail.gone[davKey(userID, folder, name)]
	if !ok || time.Since(gone.at) > davMoment {
		return davGone{}, false
	}
	delete(davTrail.gone, davKey(userID, folder, name))
	return gone, true
}

// davBody is a PUT's content, of its given length or, where none is given
// (Finder sends it in chunks), of all the request holds.
func (api *API) davBody(request *http.Request, name string) (*content, error) {
	reader := bufio.NewReader(request.Body)
	head, _ := reader.Peek(512)
	return api.putContent(request, reader, request.ContentLength, typeFor(name, head), name)
}

func (api *API) davPut(ctx context.Context, response http.ResponseWriter, request *http.Request, person member, segments []string) {
	db := api.store.DB()
	node, found, err := api.davResolve(ctx, db, person, segments)
	if err != nil || len(segments) < 2 {
		davFail(response, errors.Join(err, errNotFound))
		return
	}
	if found && node.collection() {
		http.Error(response, "A folder can't be written as a file.", http.StatusMethodNotAllowed)
		return
	}
	name := segments[len(segments)-1]
	id, wanted := "", metadata{fileChangeWire: fileChangeWire{Name: &name, Parents: []string{node.folder}}}
	if found {
		id, wanted = node.item.ID, metadata{}
	}
	// What the person may not write, or has no room for, is refused before its bytes are read.
	if err := api.roomBeforeUpload(ctx, person, id, wanted.Parents, request.ContentLength); err != nil {
		davFail(response, err)
		return
	}
	body, err := api.davBody(request, name)
	if err != nil {
		davFail(response, err)
		return
	}
	if _, err := api.writeUploadAfter(ctx, person, id, wanted, body, "", "", api.davBegun); err != nil {
		api.letGo(request, body)
		davFail(response, err)
		return
	}
	if found {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	response.WriteHeader(http.StatusCreated)
}

// davBegun is told the version a PUT's content takes the place of: where that is
// the empty one the same person made the file with a moment before, and the
// file's only one, it goes — Finder and others make a file so, empty, and then
// send what is in it, and the file's history begins with its content, not with
// nothing. A file left empty keeps its one empty version.
func (api *API) davBegun(ctx context.Context, tx *sql.Tx, person member, item *file) error {
	if !item.HeadRevision.Valid || !item.Size.Valid || item.Size.Int64 != 0 {
		return nil
	}
	var begun bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM revisions r JOIN files f ON f.id = r.file_id WHERE r.id = ?1 AND f.size > 0
		AND r.last_modifying_user_id = ?2 AND r.received_time > ?3 AND r.keep_forever = 0 AND r.name = '' AND r.save_kind = ''
		AND (SELECT COUNT(*) FROM revisions o WHERE o.file_id = r.file_id) = 2
		AND NOT EXISTS (SELECT 1 FROM published_files p WHERE p.revision_id = r.id AND p.live = 1)
		AND NOT EXISTS (SELECT 1 FROM approvals a WHERE a.file_id = r.file_id))`,
		item.HeadRevision.String, person.UserID, time.Now().Add(-davMoment).UTC().Format(timeLayout)).Scan(&begun); err != nil || !begun {
		return err
	}
	if err := api.dropRevisions(ctx, tx, []string{item.HeadRevision.String}, time.Now()); err != nil {
		return err
	}
	// The file was made with its content: no edit of it is told.
	_, err := tx.ExecContext(ctx, `DELETE FROM activities WHERE id = (SELECT MAX(id) FROM activities WHERE file_id = ? AND actor_id = ? AND action = 'edit')`,
		item.ID, person.UserID)
	return err
}

func (api *API) davMkcol(ctx context.Context, response http.ResponseWriter, request *http.Request, person member, segments []string) {
	if request.ContentLength > 0 {
		http.Error(response, "MKCOL takes no body.", http.StatusUnsupportedMediaType)
		return
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		davFail(response, err)
		return
	}
	defer tx.Rollback()
	node, found, err := api.davResolve(ctx, tx, person, segments)
	if err != nil {
		davFail(response, errors.Join(err, errNotFound))
		return
	}
	if found || len(segments) < 2 {
		http.Error(response, "It is there already.", http.StatusMethodNotAllowed)
		return
	}
	name, folder := segments[len(segments)-1], FolderType
	if _, err := api.insertFile(ctx, tx, person, metadata{fileChangeWire: fileChangeWire{Name: &name, MimeType: &folder, Parents: []string{node.folder}}}, nil); err != nil {
		davFail(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		davFail(response, err)
		return
	}
	response.WriteHeader(http.StatusCreated)
}

func (api *API) davDelete(ctx context.Context, response http.ResponseWriter, person member, segments []string) {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		davFail(response, err)
		return
	}
	defer tx.Rollback()
	node, found, err := api.davResolve(ctx, tx, person, segments)
	if err == nil && !found {
		// An office app's side file whose save already took its document's place.
		if _, recent := davRecall(person.UserID, node.folder, node.name); recent {
			response.WriteHeader(http.StatusNoContent)
			return
		}
		err = errNotFound
	}
	if err != nil {
		davFail(response, err)
		return
	}
	if node.kind != "item" || node.item.ID == person.rootFolderID || node.item.isDriveTop() {
		http.Error(response, "This can't be deleted here.", http.StatusForbidden)
		return
	}
	if err := api.trash(ctx, tx, person, node.item, node.role); err != nil {
		davFail(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		davFail(response, err)
		return
	}
	if !node.item.isFolder() {
		davRemember(person.UserID, node.within, node.name, davGone{id: node.item.ID, deleted: true})
	}
	response.WriteHeader(http.StatusNoContent)
}

// contentOf is an item's current content, to give another item as its own
// without storing it again.
func contentOf(ctx context.Context, q querier, item *file) (*content, error) {
	if !item.HeadRevision.Valid {
		return nil, nil
	}
	var body content
	var original sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT blob, size, COALESCE(md5_checksum, ''), COALESCE(sha256_checksum, ''), original_filename
		FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&body.key, &body.size, &body.md5, &body.sha256, &original); err != nil {
		return nil, err
	}
	body.originalName, body.mimeType = original.String, item.MimeType
	return &body, nil
}

// davTakeOver gives a document the content of the file an office app saved
// it to, as its new version, under its name, and lets the save's file go: for
// good where the person may delete it so, or where it holds nothing but the
// content they wrote and the document has now; anything else moved over a
// document goes in the trash, by whoever may put it there. Over a document
// of another drive it leaves its own, as any move out of a drive (move).
func (api *API) davTakeOver(ctx context.Context, q querier, person member, documentID, name string, save *file, saveRole string) error {
	if !mayTakeContent(save, saveRole) {
		return errCopyRestricted
	}
	document, role, err := api.find(ctx, q, person, documentID, "writer")
	if err != nil {
		return err
	}
	if save.Drive.Valid && document.Drive != save.Drive && !takesOut(save, saveRole) {
		return errOutOfDrive
	}
	if document.Trashed {
		if err := api.untrash(ctx, q, person, document, role); err != nil {
			return err
		}
		if document, role, err = api.find(ctx, q, person, documentID, "writer"); err != nil {
			return err
		}
	}
	body, err := contentOf(ctx, q, save)
	if err != nil {
		return err
	}
	added := int64(0)
	if body != nil {
		added = body.size
		if document.Size.Valid {
			added -= document.Size.Int64
		}
	}
	wanted := metadata{}
	if document.Name != name {
		wanted.Name = &name
	}
	if err := api.applyUpdate(ctx, q, person, document, role, wanted, "", "", body); err != nil {
		return err
	}
	if err := api.roomFor(ctx, q, document.ID, added); err != nil {
		return err
	}
	gone := takesOut(save, saveRole)
	if !gone && atLeast(saveRole, "writer") {
		if err := q.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM revisions WHERE file_id = ? AND size > 0
			AND (id <> ? OR last_modifying_user_id IS NOT ?))`, save.ID, save.HeadRevision, person.UserID).Scan(&gone); err != nil {
			return err
		}
	}
	if gone {
		return api.remove(ctx, q, person, save)
	}
	return api.trash(ctx, q, person, save, saveRole)
}

func (api *API) davMoveOrCopy(ctx context.Context, response http.ResponseWriter, request *http.Request, person member, segments []string, copying bool) {
	destination, err := url.Parse(request.Header.Get("Destination"))
	if err != nil || !strings.HasPrefix(destination.Path, DavRoot) {
		http.Error(response, "The destination isn't on this drive.", http.StatusBadGateway)
		return
	}
	target := davSegments(destination.Path)
	overwrite := request.Header.Get("Overwrite") != "F"
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		davFail(response, err)
		return
	}
	defer tx.Rollback()
	source, found, err := api.davResolve(ctx, tx, person, segments)
	if err == nil && !found {
		err = errNotFound
	}
	if err != nil {
		davFail(response, err)
		return
	}
	if source.kind != "item" || source.item.ID == person.rootFolderID || source.item.isDriveTop() || len(target) < 2 {
		http.Error(response, "This can't be moved here.", http.StatusForbidden)
		return
	}
	there, exists, err := api.davResolve(ctx, tx, person, target)
	if err != nil {
		davFail(response, errors.Join(err, errNotFound))
		return
	}
	name := target[len(target)-1]
	status := http.StatusCreated
	file := !source.item.isFolder()
	// A copy takes the file's content elsewhere, as a download does.
	if copying && file && !mayTakeContent(source.item, source.role) {
		davFail(response, errCopyRestricted)
		return
	}
	switch {
	case exists && !overwrite:
		http.Error(response, "Something is there already.", http.StatusPreconditionFailed)
		return
	case exists && (!file || there.collection()):
		http.Error(response, "A folder isn't overwritten here.", http.StatusForbidden)
		return
	case exists:
		// A save written over a document becomes its new version.
		status = http.StatusNoContent
		if copying {
			err = api.davCopyOnto(ctx, tx, person, source.item, there.item, there.role)
		} else {
			err = api.davTakeOver(ctx, tx, person, there.item.ID, there.item.Name, source.item, source.role)
		}
	case copying && file:
		var body *content
		if body, err = contentOf(ctx, tx, source.item); err == nil {
			var id string
			made := metadata{madeOf: source.item, fileChangeWire: fileChangeWire{Name: &name, Parents: []string{there.folder}}}
			if id, err = api.insertFile(ctx, tx, person, made, body); err == nil && body != nil {
				err = api.roomFor(ctx, tx, id, body.size)
			}
		}
	case copying:
		http.Error(response, "Folders are copied by their files.", http.StatusForbidden)
		return
	default:
		// A file taking the name of a document an office app just deleted or
		// renamed away is that document's save.
		if gone, recent := davRecall(person.UserID, there.folder, name); recent && file && gone.id != source.item.ID {
			err = api.davTakeOver(ctx, tx, person, gone.id, name, source.item, source.role)
			if err == nil && !gone.deleted {
				davRemember(person.UserID, there.folder, gone.newName, davGone{id: gone.id})
			}
			break
		}
		wanted := metadata{}
		if source.item.Name != name {
			wanted.Name = &name
		}
		add, remove := "", ""
		// Only its name changes where it stays in the folder the path shows it in.
		if source.within != there.folder {
			add, remove = there.folder, source.item.Parent.String
			if err = api.davMayMove(ctx, tx, person, source.item, source.role, there.folder); err != nil {
				davFail(response, err)
				return
			}
		}
		if err = api.applyUpdate(ctx, tx, person, source.item, source.role, wanted, add, remove, nil); err == nil && file && wanted.Name != nil {
			davRemember(person.UserID, source.within, source.item.Name, davGone{id: source.item.ID, newName: name})
		}
	}
	if err != nil {
		davFail(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		davFail(response, err)
		return
	}
	response.WriteHeader(status)
}

// davMayMove keeps what others own in its folder on the disk: an app may save
// by setting the document aside in a folder of its own, putting a new file in
// its place and deleting that folder, and someone else's document would be
// gone with it. Into a shared drive an editor moves one as anywhere (move).
func (api *API) davMayMove(ctx context.Context, q querier, person member, item *file, role, folder string) error {
	if manages, err := api.rolesOf(q, person).manages(ctx, item, role); err != nil || manages {
		return err
	}
	to, err := loadFile(ctx, q, person, folder)
	if err != nil || to.Drive.Valid {
		return err
	}
	return errInsufficient
}

// davCopyOnto gives a file another's content as its new version.
func (api *API) davCopyOnto(ctx context.Context, q querier, person member, source, onto *file, role string) error {
	body, err := contentOf(ctx, q, source)
	if err != nil {
		return err
	}
	added := int64(0)
	if body != nil {
		added = body.size
		if onto.Size.Valid {
			added -= onto.Size.Int64
		}
	}
	if err := api.applyUpdate(ctx, q, person, onto, role, metadata{}, "", "", body); err != nil {
		return err
	}
	return api.roomFor(ctx, q, onto.ID, added)
}

// davLock answers a lock as office apps and Finder ask one, keeping none:
// the drive's own editors hold the locks that keep one editor at a time.
func (api *API) davLock(response http.ResponseWriter, request *http.Request, segments []string) {
	_, _ = io.Copy(io.Discard, io.LimitReader(request.Body, 1<<16))
	token := "opaquelocktoken:" + NewID()
	if given := request.Header.Get("If"); given != "" && request.ContentLength == 0 {
		if start := strings.Index(given, "<"); start >= 0 {
			if end := strings.Index(given[start:], ">"); end > 0 {
				token = given[start+1 : start+end]
			}
		}
	}
	response.Header().Set("Lock-Token", "<"+token+">")
	response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	response.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(response, `<?xml version="1.0" encoding="utf-8"?>`+"\n"+`<D:prop xmlns:D="DAV:"><D:lockdiscovery><D:activelock>`+
		`<D:locktype><D:write/></D:locktype><D:lockscope><D:exclusive/></D:lockscope><D:depth>0</D:depth>`+
		`<D:timeout>Second-3600</D:timeout><D:locktoken><D:href>`+xmlEscape(token)+`</D:href></D:locktoken>`+
		`<D:lockroot><D:href>`+xmlEscape(davHref(segments, false))+`</D:href></D:lockroot></D:activelock></D:lockdiscovery></D:prop>`)
}
