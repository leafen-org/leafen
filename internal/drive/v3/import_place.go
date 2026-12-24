package v3

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"path"
	"strings"
)

// Putting what an import brings in its place: one way for what an archive
// holds and what is sent by an agent. An item is known by where it was at
// the source (its origin) and, where the source gives one, its ID there
// (import_items); one that came before is found wherever it was moved here
// since. It is made, or takes a new version where its content changed at the
// source, or stays — as it does when it was changed or deleted here.

// incoming is an item as it comes: its path in the import's own folder, ""
// for what is no item of the person's, and what is needed to write it.
type incoming struct {
	path           string
	named          string // the path as its source spells it, "" where that is path
	folder         bool
	size           int64
	modified, sign string
	// left is why it is left out, "" when it comes; leftAs is what the
	// report names then, one line for all that share it.
	left, leftAs string
	// known is what an earlier import brought of it, from movedFrom where the
	// source has it elsewhere now.
	known     *importKnown
	movedFrom string
	body      *content
	entry     *zip.File
}

// origin is the import's own name for the item: a folder's ends in "/".
func (one *incoming) origin() string {
	if one.folder {
		return one.path + "/"
	}
	return one.path
}

// counts says whether it is a file to count.
func (one *incoming) counts() bool {
	return !one.folder && (one.path != "" || one.left != "")
}

// needed says whether its bytes have to come.
func (one *incoming) needed() bool {
	return one.path != "" && !one.folder && one.left == "" &&
		(one.known == nil || !one.known.gone && !one.known.changed && !sameAtSource(one.known.sign, one.sign))
}

// importKnown is an item an earlier import brought, as it is now.
type importKnown struct {
	id, sign, sha256 string
	size             int64
	// gone is one in the trash or deleted for good here since, and changed one
	// with a newer version than the import's.
	gone, changed bool
}

// lookUp fills in what the place has of items to come, by their origins and
// then, for those it has nothing from, by their IDs at the source.
func (run *importRun) lookUp(ctx context.Context, q querier, all []incoming) error {
	origins := make([]string, 0, len(all))
	for at := range all {
		if all[at].path != "" && all[at].left == "" {
			origins = append(origins, all[at].origin())
		}
	}
	known, err := run.knownAt(ctx, q, origins)
	if err != nil {
		return err
	}
	var unknown []string
	for _, origin := range origins {
		if known[origin] == nil {
			unknown = append(unknown, origin)
		}
	}
	moved, err := run.movedTo(ctx, q, unknown)
	if err != nil {
		return err
	}
	if len(moved) > 0 {
		from := make([]string, 0, len(moved))
		for _, origin := range moved {
			from = append(from, origin)
		}
		before, err := run.knownAt(ctx, q, from)
		if err != nil {
			return err
		}
		for to, origin := range moved {
			known[to] = before[origin]
		}
	}
	for at := range all {
		if all[at].path != "" && all[at].left == "" {
			origin := all[at].origin()
			all[at].known, all[at].movedFrom = known[origin], moved[origin]
		}
	}
	return nil
}

func (run *importRun) knownAt(ctx context.Context, q querier, origins []string) (map[string]*importKnown, error) {
	known := map[string]*importKnown{}
	if len(origins) == 0 {
		return known, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT i.origin, i.file_id, i.sign, COALESCE(f.sha256_checksum, ''), f.id IS NULL OR f.trashed,
		COALESCE(f.head_revision_id, '') <> i.revision_id, COALESCE(f.size, 0) FROM import_items i LEFT JOIN files f ON f.id = i.file_id
		WHERE i.place = ? AND i.origin IN (SELECT value FROM json_each(?))`, run.place, listed(origins))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var at string
		one := &importKnown{}
		if err := rows.Scan(&at, &one.id, &one.sign, &one.sha256, &one.gone, &one.changed, &one.size); err != nil {
			return nil, err
		}
		known[at] = one
	}
	return known, rows.Err()
}

// open begins a turn's write: the import's own folder must still be there
// and the person's to add to.
func (run *importRun) open(ctx context.Context, q querier) error {
	run.folders = map[string]importFolder{}
	place, _, err := run.api.find(ctx, q, run.person, run.place, "writer")
	switch {
	case errors.Is(err, errNotFound), err == nil && place.Trashed:
		return importStop("folderGone")
	case errors.Is(err, errInsufficient):
		return importStop("noAccess")
	}
	return err
}

// take writes one item of a turn.
func (run *importRun) take(ctx context.Context, q querier, one *incoming, tally *importTally) error {
	if !one.folder && !one.counts() || one.folder && (one.path == "" || one.left != "") {
		return nil
	}
	if one.counts() {
		tally.files++
		tally.bytes += one.size
		if one.left != "" {
			as := one.leftAs
			if as == "" {
				as = one.path
			}
			tally.left(as, one.left, "", 1)
			return nil
		}
	}
	// One item the drive refuses undoes its own writes, not the turn's.
	if _, err := q.ExecContext(ctx, `SAVEPOINT import_item`); err != nil {
		return err
	}
	did, err := run.write(ctx, q, one)
	if err == nil {
		switch did {
		case "imported":
			tally.imported++
		case "updated":
			tally.updated++
		case "unchanged":
			tally.unchanged++
		}
		if did == "unchanged" || did == "" {
			run.forget(ctx, one)
		}
		_, err = q.ExecContext(ctx, `RELEASE import_item`)
		return err
	}
	if _, undone := q.ExecContext(ctx, `ROLLBACK TO import_item; RELEASE import_item`); undone != nil {
		return errors.Join(err, undone)
	}
	// The folders made for it are undone with it.
	run.folders = map[string]importFolder{}
	var gone importDeleted
	var refused *apiError
	switch {
	case errors.As(err, &gone):
		run.forget(ctx, one)
		if one.counts() {
			tally.left(string(gone), "deletedHere", "", 1)
		}
		return nil
	case errors.As(err, &refused):
		if refused.reason == "storageQuotaExceeded" {
			return importStop("storageQuotaExceeded")
		}
		run.forget(ctx, one)
		reason, message := reasonOf(refused)
		tally.left(one.path, reason, message, 1)
		return nil
	}
	return err
}

// forget lets go of the bytes put in for a file that stays out.
func (run *importRun) forget(ctx context.Context, one *incoming) {
	if one.body != nil {
		run.api.dropPieces(ctx, one.body.pieces)
		one.body = nil
	}
}

// reasonOf is a refusal's code on the report: one the screens know, else
// "refused" with the drive's own words.
func reasonOf(refused *apiError) (string, string) {
	switch refused.reason {
	case "changedHere", "openHere":
		return refused.reason, ""
	case "notFound", "insufficientFilePermissions":
		return "noAccess", refused.message
	case "myDriveHierarchyDepthLimitExceeded", "teamDriveHierarchyTooDeep":
		return "tooDeep", ""
	}
	return "refused", refused.message
}

// importDeleted is an item of the import deleted here since, by its path: the
// topmost of its folders that was, or itself.
type importDeleted string

func (path importDeleted) Error() string { return importReason("deletedHere") }

// write writes an item as the place has it now, and says what that did:
// imported, updated or unchanged for a file, "" for a folder.
func (run *importRun) write(ctx context.Context, q querier, one *incoming) (string, error) {
	run.spell(one)
	// Someone may have changed or deleted it since the turn began, another of
	// the import's archives or an agent's second sender brought it, or the
	// archive holds its path twice.
	if one.body != nil || one.movedFrom != "" || one.folder {
		now := []incoming{*one}
		if err := run.lookUp(ctx, q, now); err != nil {
			return "", err
		}
		one.known, one.movedFrom = now[0].known, now[0].movedFrom
	}
	if one.movedFrom != "" {
		if err := run.follow(ctx, q, one.movedFrom, one.origin()); err != nil {
			return "", err
		}
	}
	if one.folder {
		_, err := run.folder(ctx, q, one.path, one)
		return "", err
	}
	known := one.known
	switch {
	case known == nil:
		return "imported", run.make(ctx, q, one)
	case known.gone:
		return "", run.deleted(ctx, q, one.path)
	case sameAtSource(known.sign, one.sign):
		return "unchanged", nil
	case one.body != nil && one.body.sha256 == known.sha256:
		// The same bytes by another mark: an archive's, then a list's.
		_, err := q.ExecContext(ctx, `UPDATE import_items SET sign = ? WHERE place = ? AND origin = ?`, one.sign, run.place, one.path)
		return "unchanged", err
	case known.changed:
		return "", &apiError{reason: "changedHere", message: importReason("changedHere")}
	}
	// What an editor holds would be written over as it saves.
	if lock, err := run.api.currentLock(ctx, q, known.id, ""); err != nil {
		return "", err
	} else if lock != "" {
		return "", &apiError{reason: "openHere", message: importReason("openHere")}
	}
	return "updated", run.renew(ctx, q, one)
}

// deleted names, for a file deleted here, the topmost of its folders that
// was, or the file itself.
func (run *importRun) deleted(ctx context.Context, q querier, at string) error {
	for cut := 0; cut < len(at); {
		slash := strings.IndexByte(at[cut:], '/')
		if slash < 0 {
			break
		}
		cut += slash
		held, known, err := run.heldFolder(ctx, q, at[:cut])
		if err != nil {
			return err
		}
		if known && held.gone {
			return importDeleted(at[:cut])
		}
		cut++
	}
	return importDeleted(at)
}

// heldFolder is the folder an import made for a path, if one did.
func (run *importRun) heldFolder(ctx context.Context, q querier, at string) (importFolder, bool, error) {
	if held, ok := run.folders[at]; ok {
		return held, true, nil
	}
	found := []incoming{{path: at, folder: true}}
	if err := run.lookUp(ctx, q, found); err != nil || found[0].known == nil {
		return importFolder{}, false, err
	}
	if from := found[0].movedFrom; from != "" {
		if err := run.follow(ctx, q, from, at+"/"); err != nil {
			return importFolder{}, false, err
		}
	}
	held := importFolder{id: found[0].known.id, gone: found[0].known.gone}
	run.folders[at] = held
	return held, true, nil
}

// spell keeps the names an item and the folders above it have at the source,
// where they are spelled otherwise than the path they are known by.
func (run *importRun) spell(one *incoming) {
	names, at := strings.Split(one.named, "/"), strings.Split(one.path, "/")
	if one.named == "" || one.named == one.path || len(names) != len(at) {
		return
	}
	for last := range at {
		if names[last] != at[last] {
			if run.names == nil {
				run.names = map[string]string{}
			}
			run.names[strings.Join(at[:last+1], "/")] = names[last]
		}
	}
}

// nameOf is the name of what a path is to, as its source spells it.
func (run *importRun) nameOf(at string) string {
	if name, spelled := run.names[at]; spelled {
		return name
	}
	return path.Base(at)
}

// folder is the folder a path names in the import's own, made with those
// above it where no import has yet; one, when the source has the folder
// itself, gives its time.
func (run *importRun) folder(ctx context.Context, q querier, at string, one *incoming) (string, error) {
	if at == "" {
		return run.place, nil
	}
	held, known, err := run.heldFolder(ctx, q, at)
	if err != nil {
		return "", err
	}
	if known {
		if held.gone {
			return "", run.deleted(ctx, q, at+"/")
		}
		return held.id, nil
	}
	above, err := run.folder(ctx, q, folderOf(at), nil)
	if err != nil {
		return "", err
	}
	name, kind := run.nameOf(at), FolderType
	id, err := run.api.insertFile(ctx, q, run.person, metadata{fileChangeWire: fileChangeWire{Name: &name, MimeType: &kind, Parents: []string{above}}, unseen: true}, nil)
	if err != nil {
		return "", err
	}
	if _, err := q.ExecContext(ctx, `UPDATE files SET origin_source = ?, origin_path = ? WHERE id = ?`, "import:"+run.source, at, id); err != nil {
		return "", err
	}
	if one != nil && one.modified != "" {
		if _, err := q.ExecContext(ctx, `UPDATE files SET modified_time = ?, origin_modified_time = ? WHERE id = ?`, one.modified, one.modified, id); err != nil {
			return "", err
		}
	}
	if err := run.remember(ctx, q, at+"/", id, "", "", name, above); err != nil {
		return "", err
	}
	run.folders[at] = importFolder{id: id}
	return id, nil
}

func folderOf(at string) string {
	if above := path.Dir(at); above != "." && above != "/" {
		return above
	}
	return ""
}

// remember keeps what an origin became.
func (run *importRun) remember(ctx context.Context, q querier, origin, id, sign, revision, name, parent string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO import_items (place, origin, file_id, sign, revision_id, name, parent_id) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (place, origin) DO UPDATE SET file_id = excluded.file_id, sign = excluded.sign, revision_id = excluded.revision_id,
		name = excluded.name, parent_id = excluded.parent_id`, run.place, origin, id, sign, revision, name, parent)
	return err
}

// make makes a file's item.
func (run *importRun) make(ctx context.Context, q querier, one *incoming) error {
	parent, err := run.folder(ctx, q, folderOf(one.path), nil)
	if err != nil {
		return err
	}
	name := run.nameOf(one.path)
	wanted := metadata{fileChangeWire: fileChangeWire{Name: &name, Parents: []string{parent}}, unseen: true}
	if one.modified != "" {
		wanted.ModifiedTime = &one.modified
	}
	id, err := run.api.insertFile(ctx, q, run.person, wanted, one.body)
	if err != nil {
		return err
	}
	return run.written(ctx, q, one, id, name, parent, one.body.size)
}

// renew gives a file that came before its content at the source now, as a
// new version.
func (run *importRun) renew(ctx context.Context, q querier, one *incoming) error {
	item, role, err := run.api.find(ctx, q, run.person, one.known.id, "writer")
	if err != nil {
		return findError(one.known.id, err)
	}
	wanted := metadata{}
	if one.modified != "" {
		wanted.ModifiedTime = &one.modified
	}
	if err := run.api.applyUpdate(ctx, q, run.person, item, role, wanted, "", "", one.body); err != nil {
		return err
	}
	var name, parent string
	if err := q.QueryRowContext(ctx, `SELECT name, parent_id FROM import_items WHERE place = ? AND origin = ?`, run.place, one.path).Scan(&name, &parent); err != nil {
		return err
	}
	return run.written(ctx, q, one, item.ID, name, parent, one.body.size-item.Size.Int64)
}

// written checks a file just written against the storage limit and keeps
// where it came from.
func (run *importRun) written(ctx context.Context, q querier, one *incoming, id, name, parent string, added int64) error {
	if err := run.api.roomFor(ctx, q, id, added); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE files SET origin_source = ?, origin_path = ?, origin_modified_time = modified_time WHERE id = ?`,
		"import:"+run.source, one.path, id); err != nil {
		return err
	}
	var revision sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT head_revision_id FROM files WHERE id = ?`, id).Scan(&revision); err != nil {
		return err
	}
	return run.remember(ctx, q, one.path, id, one.sign, revision.String, name, parent)
}
