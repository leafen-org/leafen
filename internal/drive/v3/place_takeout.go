package v3

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"
	"time"
)

// An app's files as whoever manages it takes them out with the rest of its
// data (the platform's takeout.go): each at its folder's path in the app's
// place, its current content, out of the trash — as an export of a drive is.

// TakenFile is a file or a folder of an app's place, for taking out.
type TakenFile struct {
	ID string
	// Path is where it stands in the place: its folders' names and its own, as
	// an archive has them (zipPaths); "" where the drive shows its name to no
	// one but others: one that waits, and one a rule keeps from the person.
	Path   string
	Folder bool
	Size   int64
	// Left is why its content isn't taken out, "" where it is.
	Left string
	// Person is who sent it to the app, and Visit the visit of someone with no
	// account who did; both are "" for one the app made itself.
	Person, Visit string
	// Added is when it came, Modified when its content last changed.
	Added, Modified time.Time
	// Packed says its kind is compressed already.
	Packed bool

	content string
}

// Why a file isn't taken out: a data protection rule keeps it from the person
// or from being downloaded, or someone sent it to the app, which hasn't put it
// in a folder yet.
const (
	TakenProtected = "protected"
	TakenWaiting   = "waiting"
)

// TakenOf reads what an app keeps in its place, folders among it, for a person
// who manages the app. What the app deleted at since or later is there too, for
// data that is of that moment and may still name it. A file whose content isn't
// to be taken out is there with why (Left): the person sees no more of it than
// the drive shows them. What a data protection rule keeps from being
// downloaded by those who only see it is so for whoever manages an app; what
// the app itself doesn't let its people download is no bound on them, as a
// shared drive's isn't on its managers. A matter's hold keeps nothing from
// being read.
func (api *API) TakenOf(ctx context.Context, appID, userID string, since time.Time) ([]TakenFile, error) {
	db := api.store.DB()
	place, _, err := api.placeAt(ctx, db, appID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT f.id, COALESCE(f.parent_id, ''), f.name, f.mime_type, COALESCE(r.blob, ''), COALESCE(r.size, 0),
		f.created_time, f.modified_time, COALESCE(w.person_id, ''), COALESCE(w.visit, ''), COALESCE(w.waiting, 0), `+rulesOfDrive+`
		FROM files f LEFT JOIN revisions r ON r.id = f.head_revision_id LEFT JOIN place_files w ON w.file_id = f.id
		WHERE f.drive_id = ? AND f.id <> ? AND f.mime_type <> '`+ShortcutType+`' AND (f.trashed = 0 OR f.trashed_time >= ? AND COALESCE(w.waiting, 0) = 0)
		ORDER BY f.created_time, f.id`, place, place, since.UTC().Format(timeLayout))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// Those taken out have their names first, so that none is told apart from one that isn't there.
	files, taken, left, ruled := []TakenFile{}, []*zipEntry{}, []*zipEntry{}, map[int]driveRules{}
	named := []*zipEntry{}
	for rows.Next() {
		entry, one, added, rules, waits := &zipEntry{}, TakenFile{}, "", driveRules(0), false
		if err := rows.Scan(&entry.id, &entry.parent, &entry.name, &entry.mimeType, &entry.blob, &one.Size, &added, &entry.modified,
			&one.Person, &one.Visit, &waits, &rules); err != nil {
			return nil, err
		}
		one.ID, one.Folder, one.Packed, one.content = entry.id, entry.mimeType == FolderType, zipMethod(entry.mimeType) == zip.Store, entry.blob
		one.Added, _ = time.Parse(timeLayout, added)
		one.Modified, _ = time.Parse(timeLayout, entry.modified)
		if waits {
			one.Left = TakenWaiting
		} else if !one.Folder && rules.has(ruleProtectedInside|ruleProtectedBySharing|ruleProtectedFromReaders|ruleProtectedFromWriters) {
			one.Left = TakenProtected
			ruled[len(files)] = rules
		}
		files, named = append(files, one), append(named, entry)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	person := member{}
	person.UserID = userID
	for at := range files {
		one := &files[at]
		if rules, held := ruled[at]; held {
			hidden, err := api.protectedFrom(ctx, db, person, &file{ID: one.ID, Rules: rules})
			switch {
			case err != nil:
				return nil, err
			case hidden:
				*one = TakenFile{ID: one.ID, Left: TakenProtected}
				continue
			case !rules.has(ruleProtectedFromReaders | ruleProtectedFromWriters):
				one.Left = ""
			}
		}
		switch one.Left {
		case "":
			taken = append(taken, named[at])
		case TakenProtected:
			left = append(left, named[at])
		}
	}
	paths := zipPaths(append(taken, left...))
	for at := range files {
		files[at].Path = paths[files[at].ID]
	}
	return files, nil
}

// OpenTaken opens a taken file's content, checked first that all of it is
// there.
func (api *API) OpenTaken(ctx context.Context, file TakenFile) (io.ReadCloser, error) {
	if file.content == "" {
		return emptyContent{strings.NewReader("")}, nil
	}
	if err := api.readable(ctx, file.content); err != nil {
		return nil, err
	}
	return api.openContent(ctx, file.content)
}
