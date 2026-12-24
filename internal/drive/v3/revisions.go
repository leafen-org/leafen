package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/servedfiles"
)

// A file's versions, in the Drive API's revisions resource: each upload of new
// content keeps the one before, the drive lets one go thirty days after a newer
// came or once a hundred newer are kept, unless it is kept forever or has a
// name, and its editors list, download, name, keep, restore and delete them. A
// version's name is Leafen's own field of the resource: the API has none for
// it.

const (
	revisionKept    = 30 * 24 * time.Hour
	revisionsKept   = 100
	keptForeverMost = 200
	// versionNameMost is how many letters a version's name has at most.
	versionNameMost = 200
)

type revisionRow struct {
	id, mimeType, modified, key string
	modifier, name, email       sql.NullString
	originalName, md5, sha256   sql.NullString
	sha1                        sql.NullString
	size                        int64
	keepForever                 bool
	// How an editor made it ('' for one uploaded), and since when it holds
	// that editor's work (saveFromEditor).
	saveKind, begun string
	// The name a person gave it, '' for none.
	label string
	// A workbook's locale as the version has it, '' for none (workbook_locale.go).
	locale string
}

const revisionSelect = `SELECT r.id, r.mime_type, r.modified_time, r.blob, r.last_modifying_user_id,
	m.display_name, m.email_address, r.original_filename, r.md5_checksum, r.sha256_checksum, r.size, r.keep_forever,
	r.save_kind, r.begun_time, r.name, r.sha1_checksum, r.locale
	FROM revisions r LEFT JOIN members m ON m.user_id = r.last_modifying_user_id`

func scanRevision(row scanner) (*revisionRow, error) {
	var r revisionRow
	err := row.Scan(&r.id, &r.mimeType, &r.modified, &r.key, &r.modifier, &r.name, &r.email,
		&r.originalName, &r.md5, &r.sha256, &r.size, &r.keepForever, &r.saveKind, &r.begun, &r.label, &r.sha1, &r.locale)
	return &r, err
}

// content is a version's content as another version or file takes it: the
// bytes the drive holds, named and not read.
func (r *revisionRow) content(mimeType string) *content {
	return &content{key: r.key, md5: r.md5.String, sha256: r.sha256.String, sha1: r.sha1.String, size: r.size, originalName: r.originalName.String, mimeType: mimeType,
		locale: &r.locale}
}

func (r *revisionRow) resource(person member) revisionWire {
	// saveKind is Leafen's own field: how an editor made the version, which
	// its history folds a stretch of work by.
	resource := revisionWire{Kind: "drive#revision", ID: r.id, MimeType: r.mimeType, ModifiedTime: r.modified, KeepForever: r.keepForever,
		Size: strconv.FormatInt(r.size, 10), SaveKind: r.saveKind, Name: r.label,
		OriginalFilename: nullable(r.originalName), MD5Checksum: nullable(r.md5), SHA256Checksum: nullable(r.sha256), SHA1Checksum: nullable(r.sha1)}
	if r.modifier.Valid {
		resource.LastModifyingUser = userOf(r.modifier.String, r.name.String, r.email.String, person)
	}
	return resource
}

// nullable is a kept text where there is one.
func nullable(text sql.NullString) *string {
	if !text.Valid {
		return nil
	}
	return &text.String
}

// revisionsOf finds the item whose versions a request names, for someone
// who may read them: its editors.
func (api *API) revisionsOf(response http.ResponseWriter, request *http.Request, person member, q querier) (*file, string, bool) {
	id := request.PathValue("fileId")
	item, role, err := api.find(request.Context(), q, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return nil, "", false
	}
	if item.isFolder() || item.isShortcut() {
		writeForbidden(response, "revisionsNotSupported", "The file does not support revisions.")
		return nil, "", false
	}
	if !atLeast(role, "writer") {
		writeForbidden(response, "insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
		return nil, "", false
	}
	return item, role, true
}

func (api *API) listRevisions(response http.ResponseWriter, request *http.Request, person member) {
	size, offset, ok := pageOf(response, request, 200)
	if !ok {
		return
	}
	db := api.store.DB()
	item, _, ok := api.revisionsOf(response, request, person, db)
	if !ok {
		return
	}
	published, err := publicationOf(request.Context(), db, item.ID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	rows, err := db.QueryContext(request.Context(), revisionSelect+` WHERE r.file_id = ? ORDER BY r.modified_time, r.rowid LIMIT ? OFFSET ?`,
		item.ID, size+1, offset)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	list := []revisionWire{}
	for rows.Next() {
		r, err := scanRevision(rows)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		resource := r.resource(person)
		api.sayPublished(&resource, published, item, r.id, false, person)
		list = append(list, resource)
	}
	answer := revisionListWire{Kind: "drive#revisionList"}
	if len(list) > size {
		list = list[:size]
		answer.NextPageToken = strconv.Itoa(offset + size)
	}
	answer.Revisions = list
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,nextPageToken,revisions(kind,id,mimeType,modifiedTime)"
	}
	writeFields(response, fields, answer)
}

func (api *API) oneRevision(response http.ResponseWriter, request *http.Request, person member, q querier) (*file, string, *revisionRow, bool) {
	item, role, ok := api.revisionsOf(response, request, person, q)
	if !ok {
		return nil, "", nil, false
	}
	id := request.PathValue("revisionId")
	r, err := versionOf(request.Context(), q, item, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Revision not found: "+id+".")
		return nil, "", nil, false
	}
	if err != nil {
		writeBackendError(response, err)
		return nil, "", nil, false
	}
	return item, role, r, true
}

// versionOf is an item's version of an ID, "head" for its current one;
// sql.ErrNoRows where it has none of it.
func versionOf(ctx context.Context, q querier, item *file, id string) (*revisionRow, error) {
	if id == "head" && item.HeadRevision.Valid {
		id = item.HeadRevision.String
	}
	return scanRevision(q.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, item.ID, id))
}

func (api *API) getRevision(response http.ResponseWriter, request *http.Request, person member) {
	item, role, r, ok := api.oneRevision(response, request, person, api.store.DB())
	if !ok {
		return
	}
	if request.URL.Query().Get("alt") == "media" {
		// A writer kept from downloading, copying and printing it takes no version's bytes either.
		if !mayTakeVersion(item, role, r.id) {
			writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
			return
		}
		api.read(person, item)
		name := item.Name
		if r.originalName.Valid {
			name = r.originalName.String
		}
		// Leafen's differenceFrom: the version as its difference from another
		// the reader has, where the two share bytes.
		if base := request.URL.Query().Get("differenceFrom"); base != "" && api.files != nil {
			from, err := scanRevision(api.store.DB().QueryRowContext(request.Context(), revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, item.ID, base))
			if err == nil && api.serveDifference(response, request, from.key, r.key) {
				return
			}
		}
		if content, ok := api.openKey(response, request, r.key); ok {
			defer content.Close()
			served := servedFile(name, r.mimeType, r.modified)
			// "head" is another version once the file is edited.
			served.Version = r.id
			servedfiles.ServeSignedIn(response, request, served, content)
		}
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,id,mimeType,modifiedTime"
	}
	api.answerRevision(response, request, person, item, r, fields)
}

// updateRevision answers revisions.update: keepForever, how the version is
// published to the web (publish.go), and Leafen's name, "" taking it away.
func (api *API) updateRevision(response http.ResponseWriter, request *http.Request, person member) {
	var wanted revisionChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	item, role, r, ok := api.oneRevision(response, request, person, db)
	if !ok {
		return
	}
	if wanted.given() {
		if err := api.labelWrite(ctx, func(ctx context.Context, tx *sql.Tx) error {
			return api.publishFile(ctx, tx, person, item, role, r.id, wanted)
		}); err != nil {
			writeFailure(response, err)
			return
		}
	}
	if wanted.KeepForever != nil && *wanted.KeepForever != r.keepForever {
		if !keepsVersions(item, role) {
			writeForbidden(response, "insufficientFilePermissions", "Only the file's owner, or a shared drive's manager, may keep a version forever.")
			return
		}
		if *wanted.KeepForever {
			if err := mayKeepAnother(ctx, db, item.ID); err != nil {
				writeFailure(response, err)
				return
			}
		}
		if _, err := db.ExecContext(ctx, `UPDATE revisions SET keep_forever = ? WHERE id = ?`, boolInt(*wanted.KeepForever), r.id); err != nil {
			writeBackendError(response, err)
			return
		}
		r.keepForever = *wanted.KeepForever
	}
	if wanted.Name != nil {
		name := strings.TrimSpace(*wanted.Name)
		if utf8.RuneCountInString(name) > versionNameMost || strings.ContainsFunc(name, unicode.IsControl) {
			writeInvalid(response, "A version's name has at most 200 letters, on one line.")
			return
		}
		if name != r.label {
			if _, err := db.ExecContext(ctx, `UPDATE revisions SET name = ? WHERE id = ?`, name, r.id); err != nil {
				writeBackendError(response, err)
				return
			}
			r.label = name
		}
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,id,mimeType,modifiedTime"
	}
	api.answerRevision(response, request, person, item, r, fields)
}

// answerRevision answers a version, with how it is published.
func (api *API) answerRevision(response http.ResponseWriter, request *http.Request, person member, item *file, r *revisionRow, fields string) {
	published, err := publicationOf(request.Context(), api.store.DB(), item.ID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	resource := r.resource(person)
	api.sayPublished(&resource, published, item, r.id, request.PathValue("revisionId") == "head", person)
	if resource.Published {
		blanks, uncropped, err := api.copySaid(request.Context(), item, published)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		resource.PublishedBlanks, resource.PublishedUncropped = &blanks, &uncropped
	}
	writeFields(response, fields, resource)
}

// keepsVersions says whether a role may keep a version forever or delete
// one: who may delete the file for good — its owner, or a shared drive's
// manager. Its other editors see Download alone of the two.
func keepsVersions(item *file, role string) bool {
	return role == "owner" || item.Drive.Valid && role == "organizer"
}

// mayKeepAnother refuses a version more to keep for good than a file keeps.
func mayKeepAnother(ctx context.Context, q querier, fileID string) error {
	var kept int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM revisions WHERE file_id = ? AND keep_forever = 1`, fileID).Scan(&kept)
	if err == nil && kept >= keptForeverMost {
		return forbidden("revisionKeepForeverLimitReached", "A file keeps at most 200 versions forever.")
	}
	return err
}

// deleteRevision answers revisions.delete: any version, for who may keep
// versions; the current one where there is another, which becomes current.
func (api *API) deleteRevision(response http.ResponseWriter, request *http.Request, person member) {
	db := api.store.DB()
	item, role, r, ok := api.oneRevision(response, request, person, db)
	if !ok {
		return
	}
	if !keepsVersions(item, role) {
		writeForbidden(response, "insufficientFilePermissions", "Only the file's owner, or a shared drive's manager, may delete a version.")
		return
	}
	head := item.HeadRevision.Valid && item.HeadRevision.String == r.id
	// One of a file a hold or a retention rule keeps leaves its history alone.
	if err := api.labelWrite(request.Context(), func(ctx context.Context, tx *sql.Tx) error {
		// Published on its own, it ends there.
		if _, err := tx.ExecContext(ctx, `UPDATE published_files SET live = 0, revision_id = '' WHERE file_id = ? AND revision_id = ?`, item.ID, r.id); err != nil {
			return err
		}
		if head {
			if err := api.headBack(ctx, tx, item, r.id); err != nil {
				return err
			}
		}
		return api.dropRevisions(ctx, tx, []string{r.id}, time.Now())
	}); errors.Is(err, errOnlyVersion) {
		writeError(response, http.StatusBadRequest, "cannotDeleteHeadRevision", "A file's only version can't be deleted.")
		return
	} else if err != nil {
		writeBackendError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// restoreRevision makes a version the file's newest again (Leafen's own: the
// Drive API has a client upload the old bytes anew). An editor the file is open
// in finds the newer version and opens it.
func (api *API) restoreRevision(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	_, _, r, ok := api.oneRevision(response, request, person, api.store.DB())
	if !ok {
		return
	}
	mimeType := api.formOf(ctx, r)
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	// Found again in the change's transaction: the version and the person's right may have gone meanwhile.
	item, role, ok := api.revisionsOf(response, request, person, tx)
	if !ok {
		return
	}
	if r, err = scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, item.ID, r.id)); err != nil {
		writeError(response, http.StatusNotFound, "notFound", "Revision not found.")
		return
	}
	if _, _, err := api.saveFromEditor(ctx, tx, person, item, role, r.content(mimeType), mimeType, restoredKind); err != nil {
		writeFailure(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerFile(response, request, person, item.ID, http.StatusOK)
}
