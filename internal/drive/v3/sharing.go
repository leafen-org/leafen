package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
)

func (api *API) updatePermission(response http.ResponseWriter, request *http.Request, person member) {
	var wanted permissionInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer tx.Rollback()
	perm, err := api.changeOn(ctx, tx, person, id, request.PathValue("permissionId"), wanted, request.URL.Query())
	if !api.answerRefused(response, id, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response)
		return
	}
	api.answerPermission(response, request, person, perm)
}

// changeOn changes a permission of the item id names, as the person sees it.
func (api *API) changeOn(ctx context.Context, q querier, person member, id, permissionID string, wanted permissionInput,
	values map[string][]string) (permission, error) {
	item, role, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return permission{}, err
	}
	perm, err := api.permissionByID(ctx, q, item, permissionID)
	if err != nil {
		return permission{}, err
	}
	return api.change(ctx, q, person, item, role, perm, wanted, values)
}

// change writes a new role or end to a permission the item has of its own.
func (api *API) change(ctx context.Context, q querier, person member, item *file, role string, perm permission,
	wanted permissionInput, values map[string][]string) (permission, error) {
	membership := item.isDriveTop()
	if !mayGrant(item, role) {
		return permission{}, forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	// The ownership goes to someone who has the item by a folder above as to anyone.
	if perm.inheritedFrom != "" && wanted.Role != "owner" {
		return permission{}, forbidden("cannotModifyInheritedPermission", "A permission an item takes from a folder above is changed on that folder.")
	}
	transfer := len(values["transferOwnership"]) > 0 && values["transferOwnership"][0] == "true"
	if wanted.Role == "owner" {
		if !transfer {
			return permission{}, forbidden("forbidden", "The transferOwnership parameter must be enabled when the permission role is 'owner'.")
		}
		place := staysInPlace
		if len(values["moveToNewOwnersRoot"]) > 0 && values["moveToNewOwnersRoot"][0] == "true" {
			place = toNewOwnersRoot
		} else if len(values["leafenLeaveShortcut"]) > 0 && values["leafenLeaveShortcut"][0] == "true" {
			place = whereTheyFindIt
		}
		return api.transfer(ctx, q, person, item, role, perm.userID, place)
	}
	if perm.role == "owner" {
		return permission{}, forbidden("cannotChangeOwnerRole", "The owner's role can't be changed; transfer the ownership instead.")
	}
	if wanted.Role != "" && !(membership && driveRoles[wanted.Role] || !membership && grantable[wanted.Role]) {
		return permission{}, invalid("Invalid value for role: " + wanted.Role)
	}
	if membership && wanted.ExpirationTime != nil {
		return permission{}, invalid("A shared drive's members don't expire.")
	}
	next := perm.role
	if wanted.Role != "" {
		next = wanted.Role
	}
	for _, from := range perm.details {
		if from.inheritedFrom != "" && roleRank[next] < roleRank[from.role] {
			return permission{}, forbidden("cannotDowngradeInheritedPermission",
				"A permission lower than the one this person has from a folder above can't be set here.")
		}
	}
	expiration := any(nilIfEmpty(perm.expiration))
	if len(values["removeExpiration"]) > 0 && values["removeExpiration"][0] == "true" {
		expiration = nil
	} else if wanted.ExpirationTime != nil {
		var err error
		if expiration, err = expirationFor(item, permissionInput{permissionChangeWire: permissionChangeWire{Role: next, ExpirationTime: wanted.ExpirationTime}}); err != nil {
			return permission{}, err
		}
	}
	if _, err := q.ExecContext(ctx, `UPDATE permissions SET role = ?, expiration_time = ? WHERE id = ?`, next, expiration, perm.rowID); err != nil {
		return permission{}, err
	}
	if err := noteChange(ctx, q, item.ID); err != nil {
		return permission{}, err
	}
	if next != perm.role || expiration != nilIfEmpty(perm.expiration) {
		if err := sharingModified(ctx, q, person, item); err != nil {
			return permission{}, err
		}
	}
	changed, err := api.permissionByID(ctx, q, item, perm.id)
	if err != nil {
		return permission{}, err
	}
	return changed, api.recordPermission(ctx, q, person, item, &changed, &perm)
}

// sharingModified writes a change of who may open an item as the item's last
// one, as the original shows it: when, and by whom. A shared drive's members
// are no change of an item.
func sharingModified(ctx context.Context, q querier, person member, item *file) error {
	if item.isDriveTop() {
		return nil
	}
	now := Now()
	if _, err := q.ExecContext(ctx, `UPDATE files SET modified_time = ?, last_modifying_user_id = ? WHERE id = ?`, now, person.UserID, item.ID); err != nil {
		return err
	}
	return keepState(ctx, q, item.ID, person.UserID, "modified_by_me_time", now)
}

func nilIfEmpty(text string) any {
	if text == "" {
		return nil
	}
	return text
}

func (api *API) deletePermission(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer tx.Rollback()
	if !api.answerRefused(response, id, api.revokeOn(ctx, tx, person, id, request.PathValue("permissionId"))) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// revokeOn takes a permission off the item id names, as the person sees it:
// whoever may share it takes off anyone's, anyone their own.
func (api *API) revokeOn(ctx context.Context, q querier, person member, id, permissionID string) error {
	item, role, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return err
	}
	perm, err := api.permissionByID(ctx, q, item, permissionID)
	if err != nil {
		return err
	}
	switch {
	case perm.role == "owner":
		return forbidden("cannotDeletePermission", "The owner's permission can't be removed.")
	case perm.inheritedFrom != "":
		return forbidden("cannotDeletePermission", "A permission an item takes from a folder above is removed on that folder.")
	case !mayGrant(item, role) && perm.userID != person.UserID:
		return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM permissions WHERE id = ?`, perm.rowID); err != nil {
		return err
	}
	if err := api.recordPermission(ctx, q, person, item, nil, &perm); err != nil {
		return err
	}
	// One who leaves what was shared with them changes nothing of it.
	if perm.userID != person.UserID {
		if err := sharingModified(ctx, q, person, item); err != nil {
			return err
		}
	}
	return noteChangeTaking(ctx, q, item.ID, perm)
}

// Where an item goes as it changes owners. The API leaves it where it is, or
// moves it to the top of the new owner's My Drive (moveToNewOwnersRoot). The
// original's screens leave it only where the new owner sees the folder it is
// in; else it moves to their My Drive, with a shortcut to it left in its
// place (leafenLeaveShortcut).
type transferPlace int

const (
	staysInPlace transferPlace = iota
	toNewOwnersRoot
	whereTheyFindIt
)

// transfer makes another member of the organization an item's owner, at
// once, as Google does inside an organization: the owner before keeps it as
// an editor, and the new owner finds it in their My Drive.
func (api *API) transfer(ctx context.Context, q querier, person member, item *file, role, newOwner string, place transferPlace) (permission, error) {
	if role != "owner" {
		return permission{}, forbidden("insufficientFilePermissions", "Only the owner can transfer the ownership.")
	}
	var root string
	err := q.QueryRowContext(ctx, `SELECT root_folder_id FROM members WHERE user_id = ? AND organization_id = ?`,
		newOwner, person.organizationID).Scan(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return permission{}, forbidden("invalidSharingRequest", "Ownership can only go to a member of the organization who has opened Leafen Drive.")
	}
	if err != nil {
		return permission{}, err
	}
	if newOwner == person.UserID {
		return permission{}, invalid("The user already owns this item.")
	}
	if outside, err := api.isOutside(ctx, newOwner); err != nil || outside {
		if err == nil {
			err = forbidden("invalidSharingRequest", "Ownership can't go to someone outside the organization.")
		}
		return permission{}, err
	}
	now := Now()
	if _, err := q.ExecContext(ctx, `DELETE FROM permissions WHERE file_id = ? AND type = 'user' AND user_id IN (?, ?)`,
		item.ID, newOwner, person.UserID); err != nil {
		return permission{}, err
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, user_id, created_time) VALUES (?, ?, 'user', 'writer', ?, ?)`,
		NewID(), item.ID, person.UserID, now); err != nil {
		return permission{}, err
	}
	parent := item.Parent
	if place == whereTheyFindIt && item.Parent.Valid {
		above, err := api.rolesOf(q, member{Identity: account.Identity{UserID: newOwner}, organizationID: person.organizationID, rootFolderID: root}).on(ctx, item.Parent.String)
		if err != nil {
			return permission{}, err
		}
		if above.role != "" {
			place = staysInPlace
		}
	}
	if place != staysInPlace {
		parent = sql.NullString{String: root, Valid: true}
	}
	// A new owner's item is put where it is, not left unorganized (move.go).
	if _, err := q.ExecContext(ctx, `UPDATE files SET owner_id = ?, parent_id = ?, unorganized = 0 WHERE id = ?`, newOwner, parent, item.ID); err != nil {
		return permission{}, err
	}
	if err := api.classify(ctx, q, "", newOwner, "?", item.ID); err != nil {
		return permission{}, err
	}
	if err := keepState(ctx, q, item.ID, newOwner, "shared_with_me_time", now); err != nil {
		return permission{}, err
	}
	if err := sharingModified(ctx, q, person, item); err != nil {
		return permission{}, err
	}
	if item.Parent.Valid && parent != item.Parent {
		if err := recordMoved(ctx, q, item, item.Parent.String, parent.String); err != nil {
			return permission{}, err
		}
	}
	if err := noteChange(ctx, q, item.ID); err != nil {
		return permission{}, err
	}
	if place == whereTheyFindIt && item.Parent.Valid && !item.isShortcut() {
		kind := ShortcutType
		left := metadata{fileChangeWire: fileChangeWire{Name: &item.Name, MimeType: &kind, Parents: []string{item.Parent.String}}, unseen: true, quiet: true}
		left.ShortcutDetails = &fileShortcutChangeWire{TargetID: item.ID}
		// Where they may add nothing to the folder, the item just goes.
		var refusal *apiError
		if _, err := api.insertFile(ctx, q, person, left, nil); err != nil && !errors.As(err, &refusal) {
			return permission{}, err
		}
	}
	fresh, err := loadFile(ctx, q, person, item.ID)
	if err != nil {
		return permission{}, err
	}
	return api.permissionByID(ctx, q, fresh, newOwner)
}

// accountOf is the account an address names, as the server's sign-in finds
// one: only an address the server has proven its account's, of an account
// that may act. Without the server's lookup it names no one, so a share
// waits rather than reach an address someone only claimed.
func (api *API) accountOf(ctx context.Context, email string) (string, bool, error) {
	if api.checks.AccountByEmail == nil {
		return "", false, nil
	}
	return api.checks.AccountByEmail(ctx, strings.TrimSpace(email))
}

// personFor is the account a key names to a person who shares something with
// them or asks them something: an address, when the server has proven it an
// account's (accountOf), or, with no "@" in it, an account's ID. An ID is
// what the people the drive suggests are picked by: the address an account
// was made with may be one nobody has proven — on a server that sends no mail
// none is — and naming the account takes nobody's word for an address. Only
// someone the person finds in the directory, so one whom its administrators
// let them see, is named so.
func (api *API) personFor(ctx context.Context, person member, key string) (string, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" || strings.Contains(key, "@") {
		return api.accountOf(ctx, key)
	}
	if key == person.UserID {
		return key, true, nil
	}
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		return "", false, err
	}
	found, err := sight.ByID(ctx, key)
	if err != nil {
		return "", false, err
	}
	_, known := found[key]
	return key, known, nil
}

// userKey is the person a userKey names, as the Admin SDK takes one: their
// ID, or an address the server has proven someone's (accountOf) — never a
// member's address as they gave it. Empty when it names no one.
func (api *API) userKey(ctx context.Context, key string) (string, error) {
	if !strings.Contains(key, "@") {
		return key, nil
	}
	id, found, err := api.accountOf(ctx, key)
	if err != nil || !found {
		return "", err
	}
	return id, nil
}

// seenAs is whom an address, or an ID, names to a person where naming them
// gives them nothing — a query's owner, someone a comment calls or is given
// to, who has to open the file already: the account the server has proven
// the address of, or someone the person finds in the directory by it, as the
// drive shows them, though nobody has proven it.
func (api *API) seenAs(ctx context.Context, person member, key string) (string, error) {
	id, err := api.userKey(ctx, key)
	if err != nil || id != "" {
		return id, err
	}
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		return "", err
	}
	found, err := sight.Find(ctx, key, 8)
	for _, each := range found {
		if strings.EqualFold(each.Email, strings.TrimSpace(key)) {
			return each.ID, err
		}
	}
	return "", err
}

// takeWaitingShares gives a person the permissions waiting for their
// address, and shows those items in their Shared with me — only when the
// server has proven the address theirs.
func (api *API) takeWaitingShares(ctx context.Context, q querier, identity account.Identity, now string) error {
	if identity.Email == "" {
		return nil
	}
	if owner, found, err := api.accountOf(ctx, identity.Email); err != nil || !found || owner != identity.UserID {
		return err
	}
	return api.giveWaiting(ctx, q, waitingAddress, identity.Email, identity.UserID, now)
}

// waitingAddress picks the permissions that wait for an address, which is
// the account's only when the server has proven it theirs.
const waitingAddress = `email_address = ? COLLATE NOCASE`

// giveWaiting gives an account the waiting permissions a condition picks by
// its one value, and shows them those items. Where they have one there
// already, of their own, the stronger of the two stays: what the address was
// given is never lowered by what the account was given meanwhile.
func (api *API) giveWaiting(ctx context.Context, q querier, which, value, userID, now string) error {
	const waiting = `type = 'user' AND user_id IS NULL AND email_address IS NOT NULL AND `
	// Whoever was asked to sign by the address signs by the account it came with.
	if _, err := q.ExecContext(ctx, `UPDATE signature_signers SET user_id = ?, address = '' WHERE user_id IS NULL AND permission_id IN
		(SELECT id FROM permissions WHERE `+waiting+which+`)`, userID, value); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM permissions WHERE user_id = ? AND EXISTS (SELECT 1 FROM permissions w WHERE `+waiting+which+`
		AND w.file_id IS permissions.file_id AND w.drive_id IS permissions.drive_id AND `+rankOf("w.role")+` > `+rankOf("permissions.role")+`)`,
		userID, value); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM permissions WHERE `+waiting+which+` AND EXISTS (SELECT 1 FROM permissions o WHERE o.user_id = ?
		AND o.file_id IS permissions.file_id AND o.drive_id IS permissions.drive_id)`, value, userID); err != nil {
		return err
	}
	// A shared drive's waiting members have no item to show.
	files, err := idsOf(ctx, q, `SELECT file_id FROM permissions WHERE `+waiting+which+` AND file_id IS NOT NULL`, value)
	if err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE permissions SET user_id = ?, email_address = NULL WHERE `+waiting+which, userID, value); err != nil {
		return err
	}
	for _, id := range files {
		if err := keepState(ctx, q, id, userID, "shared_with_me_time", now); err != nil {
			return err
		}
		// Their search and others' clients hear of it.
		if err := noteChange(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// people answers people.list (contracts/drive-people-wire.json): the people
// a person may share with, by the beginning of a word of their name or of an
// address: Leafen's resource beside Google's, for the share dialog's
// suggestions — those of the organization the person finds
// (directory.Visible), whether or not they have opened the drive.
func (api *API) people(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	if strings.TrimSpace(request.URL.Query().Get("query")) == "" {
		// Before anything is typed these are suggestions, the organization's to turn off.
		suggests, err := api.suggestsPeople(ctx, person.UserID)
		if err != nil {
			writeBackendError(response)
			return
		}
		if !suggests {
			writeFields(response, "*", personListWire{Kind: "drive#personList", People: []personWire{}})
			return
		}
	}
	// One more than shown, as the person themselves may be among them.
	found, err := sight.Find(ctx, request.URL.Query().Get("query"), 9)
	if err != nil {
		writeBackendError(response)
		return
	}
	list := []personWire{}
	for _, each := range found {
		// Someone with no address is picked by their account, as anyone is.
		if each.ID == person.UserID || len(list) == 8 {
			continue
		}
		list = append(list, personWire{Kind: "drive#person", PermissionID: each.ID, DisplayName: each.Name, EmailAddress: each.Email, PhotoLink: each.Photo})
	}
	// The company's groups come beside them, by name, once something is
	// typed: a share with one names it by its ID.
	named := []groupWire{}
	if text := request.URL.Query().Get("query"); strings.TrimSpace(text) != "" {
		groups, err := sight.Groups(ctx, text, 5)
		if err != nil {
			writeBackendError(response)
			return
		}
		for _, group := range groups {
			named = append(named, groupWire{Kind: "drive#group", GroupID: group.ID, DisplayName: group.Name, MemberCount: group.Members})
		}
	}
	writeFields(response, "*", personListWire{Kind: "drive#personList", People: list, Groups: named})
}
