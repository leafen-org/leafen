package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/drive/store"
)

// Shared drives, in Google's drives resource. A shared drive's ID is also
// the ID of its top folder, a row of files with no owner, so its items sit
// under it as under any folder and its members' permissions — permissions
// on the drive — reach down to them as a folder's do. Its files belong to
// the drive, not to a person: they stay when someone leaves.

// Themes are Leafen's own backgrounds for a shared drive's head.
var driveThemes = map[string]string{
	"sky": "#4f8ad8", "meadow": "#3f9a6a", "dune": "#c9883a", "rose": "#c2577a",
	"slate": "#5b6578", "violet": "#7b5cc4", "teal": "#2f8f94", "sunset": "#d4643b",
}

type driveRow struct {
	id, name, color, theme, created string
	hidden, adminManaged            bool
	copyWriter, domainOnly          bool
	membersOnly, foldersOrganizer   bool
	// writersDontCopy keeps its contributors and content managers from
	// downloading, copying and printing too, as Google's downloadRestriction.
	writersDontCopy bool
	role            string
	// picture is the mark of its own theme's picture (pictures.go), "" for a
	// theme of the gallery.
	picture                           string
	creator, creatorName, creatorMail string
	// holds is whether anything is in it, its trash with it: such a drive
	// isn't deleted.
	holds bool
}

func (api *API) loadDrive(ctx context.Context, q querier, person member, id string) (*driveRow, error) {
	var row driveRow
	var color, theme sql.NullString
	err := q.QueryRowContext(ctx, `SELECT d.id, d.name, d.color_rgb, d.theme_id, d.created_time, COALESCE(s.hidden, 0),
		d.admin_managed_restrictions, d.copy_requires_writer_permission, d.domain_users_only, d.drive_members_only,
		d.sharing_folders_requires_organizer_permission, COALESCE(d.download_restriction, '') = 'writers',
		COALESCE((SELECT c.mark FROM drive_pictures c WHERE c.drive_id = d.id), ''),
		COALESCE(d.created_by, ''), COALESCE(m.display_name, ''), COALESCE(m.email_address, ''),
		EXISTS (SELECT 1 FROM files f WHERE f.drive_id = d.id AND f.id <> d.id)
		FROM drives d LEFT JOIN drive_user_state s ON s.drive_id = d.id AND s.user_id = ? LEFT JOIN members m ON m.user_id = d.created_by
		WHERE d.id = ? AND d.deleted_time IS NULL`, person.UserID, id).Scan(&row.id, &row.name, &color, &theme, &row.created,
		&row.hidden, &row.adminManaged, &row.copyWriter, &row.domainOnly, &row.membersOnly, &row.foldersOrganizer, &row.writersDontCopy,
		&row.picture, &row.creator, &row.creatorName, &row.creatorMail, &row.holds)
	if err != nil {
		return nil, err
	}
	row.color, row.theme = color.String, theme.String
	role, err := api.memberRole(ctx, q, person, id)
	if err != nil {
		return nil, err
	}
	row.role = role
	return &row, nil
}

// memberRole is a person's role as a member of a shared drive, "" for none
// and for one the drive shuts out; the administrator asking as one manages
// every shared drive.
func (api *API) memberRole(ctx context.Context, q querier, person member, driveID string) (string, error) {
	role, shut, err := api.inDrive(ctx, q, person, driveID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && shut {
		return "", nil
	}
	return role, err
}

// resource is the shared drive as the API's drive resource
// (contracts/drive-drives-wire.json), for the person row was loaded for.
func (row *driveRow) resource() *driveWire {
	organizer := row.role == "organizer"
	contributor := atLeast(row.role, "writer")
	manager := atLeast(row.role, "fileOrganizer")
	changeRestriction := organizer && !row.adminManaged
	takes := organizer || !row.writersDontCopy && (contributor || !row.copyWriter)
	resource := &driveWire{
		Kind: "drive#drive", ID: row.id, Name: row.name, CreatedTime: row.created, Hidden: row.hidden,
		Restrictions: driveRestrictionsWire{
			AdminManagedRestrictions: row.adminManaged, CopyRequiresWriterPermission: row.copyWriter,
			DomainUsersOnly: row.domainOnly, DriveMembersOnly: row.membersOnly,
			SharingFoldersRequiresOrganizerPermission: row.foldersOrganizer,
			DownloadRestriction:                       downloadRestrictionWire{RestrictedForReaders: row.copyWriter || row.writersDontCopy, RestrictedForWriters: row.writersDontCopy},
		},
		Capabilities: driveCapabilitiesWire{
			CanAddChildren: contributor, CanEdit: contributor, CanComment: atLeast(row.role, "commenter"),
			CanCopy: takes, CanDownload: takes,
			CanListChildren: row.role != "", CanManageMembers: organizer, CanReadRevisions: contributor,
			CanRename: organizer, CanRenameDrive: organizer, CanChangeDriveBackground: organizer,
			CanDeleteDrive: organizer && !row.holds, CanShare: organizer, CanTrashChildren: manager, CanDeleteChildren: organizer,
			CanChangeCopyRequiresWriterPermissionRestriction:              changeRestriction,
			CanChangeDomainUsersOnlyRestriction:                           changeRestriction,
			CanChangeDriveMembersOnlyRestriction:                          changeRestriction,
			CanChangeSharingFoldersRequiresOrganizerPermissionRestriction: changeRestriction,
			CanResetDriveRestrictions:                                     changeRestriction,
			CanChangeDownloadRestriction:                                  changeRestriction,
		},
		ThemeID: row.theme, ColorRgb: row.color,
	}
	if row.picture != "" {
		resource.BackgroundImageLink = picturePath(row.picture)
	}
	if row.color == "" {
		resource.ColorRgb = driveThemes[row.theme]
	}
	return resource
}

type driveInput struct {
	Name     *string `json:"name"`
	ThemeID  *string `json:"themeId"`
	ColorRgb *string `json:"colorRgb"`
	// BackgroundImageFile is an image of the drive's to cut the theme's
	// picture from (pictures.go).
	BackgroundImageFile *pictureInput `json:"backgroundImageFile"`
	Hidden              *bool         `json:"hidden"`
	Restrictions        *struct {
		CopyRequiresWriterPermission              *bool `json:"copyRequiresWriterPermission"`
		DomainUsersOnly                           *bool `json:"domainUsersOnly"`
		DriveMembersOnly                          *bool `json:"driveMembersOnly"`
		SharingFoldersRequiresOrganizerPermission *bool `json:"sharingFoldersRequiresOrganizerPermission"`
		DownloadRestriction                       *struct {
			RestrictedForReaders *bool `json:"restrictedForReaders"`
			RestrictedForWriters *bool `json:"restrictedForWriters"`
		} `json:"downloadRestriction"`
	} `json:"restrictions"`
}

func newDriveID() string {
	return "0A" + NewID()[:30]
}

// createDrive answers drives.create: a shared drive whose maker is its
// organizer; the same requestId again answers the drive made the first time.
func (api *API) createDrive(response http.ResponseWriter, request *http.Request, person member) {
	var wanted driveInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	requestID := request.URL.Query().Get("requestId")
	if requestID == "" {
		writeError(response, http.StatusBadRequest, "required", "Required parameter: requestId")
		return
	}
	if wanted.Name == nil || blankName(*wanted.Name) {
		writeInvalid(response, "A shared drive needs a name.")
		return
	}
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM drives WHERE created_by = ? AND request_id = ?`, person.UserID, requestID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		// The organization may keep someone from making shared drives.
		may, err := api.mayCreateDrives(ctx, person.UserID)
		if err != nil {
			writeBackendError(response)
			return
		}
		if !may {
			writeError(response, http.StatusForbidden, "insufficientFilePermissions", "The user does not have sufficient permissions to create shared drives.")
			return
		}
		theme := "sky"
		if wanted.ThemeID != nil {
			if _, ok := driveThemes[*wanted.ThemeID]; !ok {
				writeInvalid(response, "Invalid value for themeId.")
				return
			}
			theme = *wanted.ThemeID
		}
		if id, err = api.makeDrive(ctx, tx, person, strings.TrimSpace(*wanted.Name), theme, requestID); err != nil {
			writeBackendError(response)
			return
		}
		if wanted.Hidden != nil && *wanted.Hidden {
			if err := setHidden(ctx, tx, id, person.UserID, true); err != nil {
				writeBackendError(response)
				return
			}
		}
	} else if err != nil {
		writeBackendError(response)
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response)
		return
	}
	api.answerDrive(response, request, person, id)
}

// makeDrive makes a shared drive its maker manages, with the settings their
// unit or group gives new ones.
func (api *API) makeDrive(ctx context.Context, tx *sql.Tx, person member, name, theme, requestID string) (string, error) {
	made, err := api.directory.SettingFor(ctx, person.UserID, sharedDriveCreation)
	if err != nil {
		return "", err
	}
	unit, err := api.unitForDrive(ctx, person.UserID, made)
	if err != nil {
		return "", err
	}
	id, now := newDriveID(), Now()
	steps := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO drives (id, organization_id, org_unit_id, name, theme_id, created_time, request_id, created_by,
			admin_managed_restrictions, copy_requires_writer_permission, domain_users_only, drive_members_only,
			sharing_folders_requires_organizer_permission, download_restriction) VALUES (?, ?, NULLIF(?, ''), ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?)`,
			[]any{id, person.organizationID, unit, name, theme, now, requestID, person.UserID,
				boolInt(!made.Flag("allowManagersToOverrideSettings")), boolInt(made.Word("allowedPartiesForDownloadPrintCopy") != "ALL"),
				boolInt(!made.Flag("allowExternalUserAccess")), boolInt(!made.Flag("allowNonMemberAccess")),
				boolInt(!made.Flag("allowContentManagersToShareFolders")), driveDownloads(made.Word("allowedPartiesForDownloadPrintCopy") == "MANAGERS_ONLY")}},
		{`INSERT INTO files (id, organization_id, drive_id, name, mime_type, created_time, modified_time) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{id, person.organizationID, id, name, FolderType, now, now}},
		{`INSERT INTO permissions (id, drive_id, type, role, user_id, created_time) VALUES (?, ?, 'user', 'organizer', ?, ?)`,
			[]any{NewID(), id, person.UserID, now}},
		{`INSERT INTO changes (change_type, drive_id, removed, time) VALUES ('drive', ?, 0, ?)`, []any{id, now}},
	}
	for _, step := range steps {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (api *API) answerDrive(response http.ResponseWriter, request *http.Request, person member, id string) {
	row, err := api.loadDrive(request.Context(), api.store.DB(), person, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && row.role == "" {
		writeError(response, http.StatusNotFound, "notFound", "Shared drive not found: "+id)
		return
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	resource := row.resource()
	resource.MemberCount = api.memberCount(request.Context(), id)
	if err := api.aboutDrive(request.Context(), person, row, resource); err != nil {
		writeBackendError(response)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,id,name,themeId,colorRgb,createdTime,hidden,restrictions"
	}
	writeFields(response, fields, resource)
}

// memberCount is how many members a shared drive has: Leafen's, beside
// Google's resource, for the drive's head and list.
func (api *API) memberCount(ctx context.Context, id string) *int {
	var members int
	_ = api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM permissions WHERE drive_id = ?`, id).Scan(&members)
	return &members
}

// copiers are who may download, copy and print a shared drive's files.
func (row *driveRow) copiers() string {
	switch {
	case row.writersDontCopy:
		return "managers"
	case row.copyWriter:
		return "writers"
	}
	return "everyone"
}

// driveDownloads is download_restriction as a drive keeps it.
func driveDownloads(writers bool) any {
	if writers {
		return "writers"
	}
	return nil
}

// aboutDrive adds what one shared drive's details show beside Google's
// resource: who made it, what its files take of the storage and how many it
// holds, and what the person can't do there and why.
func (api *API) aboutDrive(ctx context.Context, person member, row *driveRow, resource *driveWire) error {
	db := api.store.DB()
	var bytes, items int64
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(bytes), 0), COALESCE(SUM(items), 0) FROM usage WHERE drive_id = ?`, row.id).Scan(&bytes, &items); err != nil {
		return err
	}
	resource.LeafenStorageUsed, resource.LeafenItemCount = strconv.FormatInt(bytes, 10), &items
	if row.creator != "" {
		resource.LeafenCreator = userOf(row.creator, row.creatorName, row.creatorMail, person)
	}
	top, err := loadFile(ctx, db, person, row.id)
	if err != nil {
		return err
	}
	resource.LeafenLimits, err = api.limitsOf(ctx, db, person, top, row.role)
	return err
}

func (api *API) getDrive(response http.ResponseWriter, request *http.Request, person member) {
	api.answerDrive(response, request, person, request.PathValue("driveId"))
}

// listDrives answers drives.list: the shared drives the person is a member
// of; q reads name (contains, =) and hidden (= true, false).
func (api *API) listDrives(response http.ResponseWriter, request *http.Request, person member) {
	size, offset, ok := pageOf(response, request, 10)
	if !ok {
		return
	}
	condition, args := "1", []any{}
	for _, term := range strings.Split(request.URL.Query().Get("q"), " and ") {
		term = strings.TrimSpace(term)
		switch {
		case term == "":
		case strings.HasPrefix(term, "name contains "):
			condition += ` AND d.name LIKE ? ESCAPE '\'`
			args = append(args, "%"+likeEscape(strings.Trim(strings.TrimPrefix(term, "name contains "), "'"))+"%")
		case strings.HasPrefix(term, "name = "):
			condition += " AND d.name = ?"
			args = append(args, strings.Trim(strings.TrimPrefix(term, "name = "), "'"))
		case term == "hidden = true" || term == "hidden = false":
			condition += " AND COALESCE(s.hidden, 0) = ?"
			args = append(args, boolInt(term == "hidden = true"))
		default:
			writeInvalid(response, "Invalid Value")
			return
		}
	}
	ctx := request.Context()
	db := api.store.DB()
	groups, err := api.groupsOf(ctx, db, person)
	if err != nil {
		writeBackendError(response)
		return
	}
	outside, err := api.isOutside(ctx, person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	membership := `EXISTS (SELECT 1 FROM permissions p WHERE p.drive_id = d.id AND (` + theirs + ` OR ` + toDomains + `))`
	if outside {
		membership += ` AND d.domain_users_only = 0`
	}
	if person.domainAdmin {
		// The administrator lists all of the organization's shared drives.
		membership = `? <> '' AND ? <> '' AND d.organization_id = ?`
	}
	// By name as a person sorts names, the reader's own script first where their
	// language has it so, as the original lists them and as files sort (store.NameKey).
	query := `SELECT d.id, d.name FROM drives d LEFT JOIN drive_user_state s ON s.drive_id = d.id AND s.user_id = ?
		WHERE d.deleted_time IS NULL AND ` + membership + ` AND ` + condition
	reached, err := api.domainsOf(ctx, person)
	if err != nil {
		writeBackendError(response)
		return
	}
	if person.domainAdmin {
		reached = person.organizationID
	}
	all := append([]any{person.UserID, person.UserID, groups, reached}, args...)
	rows, err := db.QueryContext(ctx, query, all...)
	if err != nil {
		writeBackendError(response)
		return
	}
	type named struct{ id, key string }
	var found []named
	latinAfter := api.latinAfter(ctx, person)
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		key := store.NameKey(name)
		if !latinAfter {
			key = strings.ReplaceAll(key, store.OtherScripts, "Z")
		}
		found = append(found, named{id, key})
	}
	rows.Close()
	sort.SliceStable(found, func(a, b int) bool {
		if found[a].key != found[b].key {
			return found[a].key < found[b].key
		}
		return found[a].id < found[b].id
	})
	var ids []string
	for at := offset; at < len(found) && at <= offset+size; at++ {
		ids = append(ids, found[at].id)
	}
	answer := driveListWire{Kind: "drive#driveList"}
	if len(ids) > size {
		ids = ids[:size]
		answer.NextPageToken = strconv.Itoa(offset + size)
	}
	answer.Drives = make([]*driveWire, 0, len(ids))
	for _, id := range ids {
		row, err := api.loadDrive(ctx, db, person, id)
		if err != nil {
			writeBackendError(response)
			return
		}
		resource := row.resource()
		resource.MemberCount = api.memberCount(ctx, id)
		answer.Drives = append(answer.Drives, resource)
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,nextPageToken,drives(kind,id,name,themeId,colorRgb,hidden)"
	}
	writeFields(response, fields, answer)
}
