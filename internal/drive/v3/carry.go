package v3

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/handover"
)

// Taking in the files of the documents' WebDAV drive app, whose place the
// drive takes (internal/handover): a person's own folder ("My files") into
// their My Drive, an organization's shared folder ("Shared files") into a
// shared drive of its own, whose members are that organization's people —
// its managers as the drive's managers, everyone else as content managers,
// who add, change, move and delete files as they could there. Every folder
// and file keeps its name as the app showed it, so the paths a person's
// programs knew stay, and its times; each file's bytes come over checked
// against the recorded hash. The new item has an ID of its own, and keeps
// where it came from in its origin_ columns: the app (origin_source), the
// page or block it was (origin_id), its path, its maker and its times.
//
// People go on keeping files in the app while they are taken, and in the
// drive as soon as they are there, so a place is taken again whenever its
// files changed meanwhile, or after a failure at the next start
// (handover.Source). What each item was on both sides as it was last taken is
// kept (carried), and a taking brings what changed in the app since: what is
// new, what was renamed, moved or written (carry_items.go), what was deleted
// (carry_gone.go). What changed in the drive stays as the drive has it, and
// no bytes a person wrote on either side go without a word: changed on both,
// a file keeps the drive's and the app's comes beside it; deleted in the
// drive and written in the app, it comes anew; deleted in the app, it goes to
// the drive's trash, never for good. Taking a place twice gives the same
// drive.

// carriedFromWebDAVApp is what the origin_source of an item taken from the
// WebDAV drive app says.
const carriedFromWebDAVApp = "app:webdav"

// TakePlace takes one place of the WebDAV drive app's files in. An item it
// couldn't take is in the error; the rest are taken.
func (api *API) TakePlace(ctx context.Context, source handover.Source, place handover.Place) error {
	if api.files == nil {
		return errors.New("drive: no stored files to keep the app's files in")
	}
	items, err := source.Items(ctx, place)
	if err != nil {
		return err
	}
	top, actor, err := api.carriedTop(ctx, place, len(items) > 0)
	if err != nil || top == "" {
		return err
	}
	taking := &carrying{api: api, source: source, place: place, top: top, actor: actor, items: make(map[string]handover.Item, len(items))}
	for _, item := range items {
		taking.items[item.ID] = item
	}
	if err := taking.read(ctx); err != nil {
		return err
	}
	turns := newPace(ctx, api.store.DB(), &api.requests, 1, 1)
	var failed []error
	for _, item := range items {
		// As it was when it was last taken: nothing is to be brought, whatever
		// the drive did with it since.
		if held := taking.before[item.ID]; held != nil && held.asTaken(item) {
			continue
		}
		if err := taking.take(ctx, item); err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", item.Path, err))
		}
		if err := turns.next(ctx); err != nil {
			return errors.Join(append(failed, err)...)
		}
	}
	// The app's list is whole (its error returned above), so what came before
	// and isn't in it was deleted in the app.
	if err := taking.letGo(ctx, turns); err != nil {
		failed = append(failed, err)
	}
	api.indexSoon()
	return errors.Join(failed...)
}

// carriedTop is the folder a place's items go in and who makes each one: a
// person's My Drive, they themselves; a shared folder's shared drive, made
// the first time, each item made by its maker while they are of the
// organization, else by the drive's maker, with a manager's rights. A shared folder with nothing in
// it and no one to give it to has none.
func (api *API) carriedTop(ctx context.Context, place handover.Place, holds bool) (string, func(string) member, error) {
	if place.Owner != nil {
		person, err := api.join(ctx, account.Identity{UserID: place.Owner.UserID, Name: place.Owner.Name, Email: place.Owner.Email})
		if err != nil {
			return "", nil, err
		}
		return person.rootFolderID, func(string) member { return person }, nil
	}
	db := api.store.DB()
	var driveID, organizationID, maker string
	err := db.QueryRowContext(ctx, `SELECT d.id, d.organization_id, COALESCE(d.created_by, '') FROM drives d JOIN files f ON f.id = d.id
		WHERE f.origin_source = ? AND f.origin_id = ?`, carriedFromWebDAVApp, place.PageID).Scan(&driveID, &organizationID, &maker)
	if errors.Is(err, sql.ErrNoRows) {
		if len(place.Members) == 0 {
			if holds {
				return "", nil, errors.New("no one of the organization to give its shared files to")
			}
			return "", nil, nil
		}
		driveID, organizationID, maker, err = api.carriedDrive(ctx, place)
	}
	if err != nil {
		return "", nil, err
	}
	people := map[string]bool{}
	for _, someone := range place.Members {
		people[someone.UserID] = true
	}
	return driveID, func(userID string) member {
		// One no longer of the organization, or no person, leaves it to the drive's maker.
		if !people[userID] {
			userID = maker
		}
		return member{Identity: account.Identity{UserID: userID}, organizationID: organizationID, domainAdmin: true}
	}, nil
}

// carriedDrive makes the shared drive a shared folder's files go in, named
// as the folder was, with the settings its maker's unit gives a new shared
// drive: the organization's first manager makes it, or its first person.
func (api *API) carriedDrive(ctx context.Context, place handover.Place) (string, string, string, error) {
	maker := place.Members[0]
	person, err := api.join(ctx, account.Identity{UserID: maker.UserID, Name: maker.Name, Email: maker.Email})
	if err != nil {
		return "", "", "", err
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return "", "", "", err
	}
	defer tx.Rollback()
	made, err := api.directory.SettingFor(ctx, person.UserID, sharedDriveCreation)
	if err != nil {
		return "", "", "", err
	}
	unit, err := api.unitForDrive(ctx, person.UserID, made)
	if err != nil {
		return "", "", "", err
	}
	id, now := newDriveID(), Now()
	created := carriedTime(place.Made, now)
	steps := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO drives (id, organization_id, org_unit_id, name, theme_id, created_time, request_id, created_by,
			admin_managed_restrictions, copy_requires_writer_permission, domain_users_only, drive_members_only,
			sharing_folders_requires_organizer_permission) VALUES (?, ?, NULLIF(?, ''), ?, 'sky', ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{id, person.organizationID, unit, place.Title, created, "carried:" + place.PageID, person.UserID,
				boolInt(!made.Flag("allowManagersToOverrideSettings")), boolInt(made.Word("allowedPartiesForDownloadPrintCopy") != "ALL"),
				boolInt(!made.Flag("allowExternalUserAccess")), boolInt(!made.Flag("allowNonMemberAccess")),
				boolInt(!made.Flag("allowContentManagersToShareFolders"))}},
		{`INSERT INTO files (id, organization_id, drive_id, name, mime_type, created_time, modified_time, origin_source, origin_id,
			origin_path, origin_owner, origin_created_time, origin_modified_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{id, person.organizationID, id, place.Title, FolderType, created, carriedTime(place.Changed, now), carriedFromWebDAVApp,
				place.PageID, place.Path, place.Maker, created, carriedTime(place.Changed, now)}},
		{`INSERT INTO changes (change_type, drive_id, removed, time) VALUES ('drive', ?, 0, ?)`, []any{id, now}},
	}
	// The organization's managers manage it; with none, its first person does.
	managed := false
	for _, someone := range place.Members {
		managed = managed || someone.Manages
	}
	for at, someone := range place.Members {
		role := "fileOrganizer"
		if someone.Manages || !managed && at == 0 {
			role = "organizer"
		}
		steps = append(steps, struct {
			query string
			args  []any
		}{`INSERT INTO permissions (id, drive_id, type, role, user_id, created_time) VALUES (?, ?, 'user', ?, ?, ?)`,
			[]any{NewID(), id, role, someone.UserID, now}})
	}
	for _, step := range steps {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return "", "", "", err
		}
	}
	return id, person.organizationID, person.UserID, tx.Commit()
}

// carriedBytes puts a file's bytes in the drive's storage, checked against
// the hash the server recorded of them.
func (api *API) carriedBytes(ctx context.Context, source handover.Source, item handover.Item) (*content, error) {
	reader, err := source.Open(ctx, item.FileID)
	if err != nil {
		return nil, err
	}
	body, err := api.putPieces(ctx, reader, item.Size)
	reader.Close()
	if err != nil {
		return nil, err
	}
	if item.SHA256 != "" && body.sha256 != item.SHA256 {
		api.dropPieces(ctx, body.pieces)
		return nil, errors.New("its bytes aren't the ones recorded")
	}
	body.originalName, body.mimeType = item.Name, item.ContentType
	if body.mimeType == "" || body.mimeType == "application/octet-stream" {
		body.mimeType = typeFor(item.Name, nil)
	}
	return body, nil
}

// carriedTime is a time as the drive writes times, or otherwise when none
// was kept.
func carriedTime(at time.Time, otherwise string) string {
	if at.IsZero() {
		return otherwise
	}
	return at.UTC().Format(timeLayout)
}
