package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
)

// Giving access: whom a share names and how far the drive, the organization
// and the sharer's own role let it go, and the permission it makes.

// permissionInput is a permission as a client writes it
// (contracts/drive-permissions-wire.json), with what the drive asks of the
// share beside it.
type permissionInput struct {
	permissionChangeWire
	// account is whom a request accepted was for: an account itself,
	// whatever is known of its address.
	account string
	// notify and message are the request's sendNotificationEmail and
	// emailMessage: a person granted access is told, with the message.
	notify  bool
	message string
	// unlisted leaves no line on the Activity page of those it reaches: what
	// an import brought shared again as it was, which no one shares with them
	// now and may be every file of an organization, or a file of which they
	// are told another way (a signature asked for).
	unlisted bool
	// warn asks to be told, in place of sharing, that this goes outside the
	// organization where its settings, or what a data protection rule found in
	// the item, warn of that (leafenWarnOutside).
	warn bool
	// gallery is the template gallery opening a template to the organization,
	// which it is for, whatever audiences the person is offered.
	gallery bool
	// raiseOnly is a link's giving (LinkShare), which only adds: what the
	// person holds on the item itself stays when it is as much or more, and
	// is raised keeping when it ends when less; one that ended is given anew.
	raiseOnly bool
}

// grantable are the roles any item is shared in.
var grantable = map[string]bool{"writer": true, "commenter": true, "reader": true}

// driveRoles are a shared drive's members' roles: manager, content manager,
// contributor, commenter and viewer.
var driveRoles = map[string]bool{"organizer": true, "fileOrganizer": true, "writer": true, "commenter": true, "reader": true}

// mayHold says whether a permission of a type may have a role on an item: on
// any, a viewer's, a commenter's or an editor's; on a folder of a shared
// drive, a content manager's too, of what the folder holds — to people, groups
// and the organization, not to whoever has its link; and on the drive itself,
// its members'. A manager is the whole drive's alone.
func mayHold(item *file, kind, role string) bool {
	if item.isDriveTop() {
		return driveRoles[role]
	}
	return grantable[role] || role == "fileOrganizer" && kind != "anyone" && item.Drive.Valid && item.isFolder()
}

// recipient is whom a share reaches: an account, an address waiting for one,
// a group, the organization, or anyone with the link.
type recipient struct {
	userID, address, group, organization string
	// outside is someone outside the organization, whom shown names to whoever
	// shares: their address, or their name where none is known.
	outside bool
	shown   string
}

// accountToReach is the account a user's permission is for: whom an accepted
// request was for, the one its emailAddress names (personFor), or one the item or a folder
// above it is already shared with, named by the ID that permission has.
func (api *API) accountToReach(ctx context.Context, q querier, person member, item *file, wanted permissionInput) (string, bool, error) {
	if wanted.account != "" {
		may := true
		var err error
		if api.checks.MayAct != nil {
			may, err = api.checks.MayAct(ctx, wanted.account)
		}
		return wanted.account, may, err
	}
	reached, known, err := api.personFor(ctx, person, wanted.EmailAddress)
	if err != nil || known || strings.Contains(wanted.EmailAddress, "@") {
		return reached, known, err
	}
	perms, err := api.permissionsOf(ctx, q, item)
	for _, perm := range perms {
		if perm.kind == "user" && perm.userID != "" && perm.userID == reached {
			return reached, true, err
		}
	}
	return "", false, err
}

// driveAllows applies a shared drive's settings to sharing one of its items,
// or the drive itself: no one outside the organization when it keeps to that
// — anyone with the link may be — and its items only with its members when it
// keeps to them.
func (api *API) driveAllows(ctx context.Context, q querier, person member, item *file, wanted permissionInput, reached recipient) error {
	if item.Rules.has(ruleDomainOnly) && (reached.outside || wanted.Type == "anyone") {
		return forbidden("sharingNotSupported", "This shared drive's items can't be shared outside the organization.")
	}
	if item.isDriveTop() || !item.Rules.has(ruleMembersOnly) {
		return nil
	}
	held := ""
	if reached.userID != "" {
		role, _, err := api.inDrive(ctx, q, member{Identity: account.Identity{UserID: reached.userID}, organizationID: person.organizationID}, item.Drive.String)
		if err != nil {
			return err
		}
		held = role
	}
	if reached.group != "" {
		_ = q.QueryRowContext(ctx, `SELECT role FROM permissions WHERE drive_id = ? AND group_id = ?`, item.Drive.String, reached.group).Scan(&held)
	}
	if held == "" {
		return forbidden("sharingNotSupported", "This shared drive's items are shared only with its members.")
	}
	return nil
}

func (api *API) createPermission(response http.ResponseWriter, request *http.Request, person member) {
	if person.run != nil {
		api.giveViewer(response, request, person, request.PathValue("fileId"))
		return
	}
	var wanted permissionInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	values := request.URL.Query()
	wanted.notify = values.Get("sendNotificationEmail") != "false"
	wanted.message = values.Get("emailMessage")
	wanted.warn = values.Get("leafenWarnOutside") == "true"
	perm, err := api.grantOn(ctx, tx, person, id, wanted, values.Get("transferOwnership") == "true", values.Get("moveToNewOwnersRoot") == "true")
	if !api.answerRefused(response, id, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerPermission(response, request, person, perm)
}

// grantOn gives a permission on the item id names, as the person sees it.
func (api *API) grantOn(ctx context.Context, q querier, person member, id string, wanted permissionInput,
	transfer, toRoot bool) (permission, error) {
	item, role, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return permission{}, err
	}
	return api.grant(ctx, q, person, item, role, wanted, transfer, toRoot)
}

// grant gives a permission on an item, or changes the one the same person,
// the organization or the link already has there.
func (api *API) grant(ctx context.Context, q querier, person member, item *file, role string, wanted permissionInput,
	transfer, toRoot bool) (permission, error) {
	if !mayGrant(item, role) {
		if mayShare(item, role) {
			// A shared drive's member who isn't one of its managers.
			return permission{}, forbidden("insufficientFilePermissions", "Only a manager of the shared drive can manage its members.")
		}
		return permission{}, forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	if wanted.Role == "owner" {
		if !transfer {
			return permission{}, forbidden("forbidden", "The transferOwnership parameter must be enabled when the permission role is 'owner'.")
		}
		newOwner, _, err := api.personFor(ctx, person, wanted.EmailAddress)
		if err != nil {
			return permission{}, err
		}
		place := staysInPlace
		if toRoot {
			place = toNewOwnersRoot
		}
		return api.transfer(ctx, q, person, item, role, newOwner, place)
	}
	// A shared drive's managers add its members: mayGrant.
	membership := item.isDriveTop()
	if !mayHold(item, wanted.Type, wanted.Role) {
		return permission{}, invalid("Invalid value for role: " + wanted.Role)
	}
	if membership && wanted.ExpirationTime != nil {
		return permission{}, invalid("A shared drive's members don't expire.")
	}
	expiration, err := expirationFor(item, wanted)
	if err != nil {
		return permission{}, err
	}
	var to recipient
	switch wanted.Type {
	case "user":
		// An address reaches its account now when the server has proven it
		// that account's; otherwise the share waits for it. Someone picked
		// from the people the drive suggests comes by their account's ID.
		address := strings.TrimSpace(wanted.EmailAddress)
		reached, known, err := api.accountToReach(ctx, q, person, item, wanted)
		if err != nil {
			return permission{}, err
		}
		if !known && !strings.Contains(address, "@") {
			return permission{}, invalid("A user's permission needs an emailAddress, or the ID of someone in the directory.")
		}
		if !known {
			to.address, to.outside, to.shown = strings.ToLower(address), true, address
			break
		}
		if item.Owner.Valid && reached == item.Owner.String {
			return permission{}, invalid("The user already owns this item.")
		}
		to.userID = reached
		if to.outside, err = api.isOutside(ctx, reached); err != nil {
			return permission{}, err
		}
		if to.shown = address; !strings.Contains(address, "@") {
			known := api.userRecordByID(ctx, q, reached, person)
			if to.shown = known.EmailAddress; to.shown == "" {
				to.shown = known.DisplayName
			}
		}
		if blocked, err := api.blockedBetween(ctx, q, person, reached); err != nil || blocked {
			if err == nil {
				err = about(forbidden("sharingNotSupported", "This item can't be shared with "+to.shown+"."), to.shown)
			}
			return permission{}, err
		}
		// A person can't be given less here than a folder above gives them.
		above, _, err := api.heldRole(ctx, q, member{Identity: account.Identity{UserID: reached}, organizationID: person.organizationID},
			item.ID, item.Parent, item.InheritedOff, false)
		if err != nil {
			return permission{}, err
		}
		if roleRank[wanted.Role] < roleRank[above] {
			return permission{}, forbidden("cannotDowngradeInheritedPermission",
				"A permission lower than the one this person has from a folder above can't be set here.")
		}
	case "domain":
		if to.organization = wanted.Domain; to.organization == "" {
			to.organization = person.organizationID
		}
		if _, known, err := api.directory.AudienceOfDomain(ctx, to.organization); err != nil || !known {
			if err == nil {
				err = forbidden("invalidSharingRequest", "Only this server's organization and its target audiences can be given access.")
			}
			return permission{}, err
		}
	case "anyone":
	case "group":
		key := wanted.GroupID
		if key == "" {
			key = wanted.EmailAddress
		}
		group, err := api.groupFor(ctx, person, key)
		if err != nil {
			return permission{}, err
		}
		to.group = group.ID
	default:
		return permission{}, invalid("Invalid value for type: " + wanted.Type)
	}
	if expiration != nil && wanted.Type != "user" && wanted.Type != "group" {
		return permission{}, invalid("Only a person's or a group's permission can expire.")
	}
	if item.Drive.Valid {
		if err := api.driveAllows(ctx, q, person, item, wanted, to); err != nil {
			return permission{}, err
		}
	}
	// The organization's sharing settings decide what goes outside it.
	unasked := wanted
	unasked.warn = false
	if err := api.sharingAllows(ctx, q, person, item, unasked, to); err != nil {
		return permission{}, err
	}
	// Its data protection rules decide by what the item holds, and what they
	// warn of is told before that it goes outside at all.
	if err := api.protectionAllows(ctx, q, person, item, wanted, to); err != nil {
		return permission{}, err
	}
	if err := api.sharingAllows(ctx, q, person, item, wanted, to); err != nil {
		return permission{}, err
	}
	target := "file_id"
	if membership {
		target = "drive_id"
	}
	var existing sql.NullString
	err = q.QueryRowContext(ctx, `SELECT id FROM permissions WHERE `+target+` = ? AND type = ? AND COALESCE(user_id, '') = ?
		AND COALESCE(email_address, '') = ? AND COALESCE(domain, '') = ? AND COALESCE(group_id, '') = ?`, item.ID, wanted.Type,
		to.userID, to.address, to.organization, to.group).Scan(&existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return permission{}, err
	}
	now := Now()
	// One the same person has already as this role — shared again, after a
	// warning or by a program sending it twice — is told of no more.
	had, ended, same := "", false, false
	if existing.Valid {
		var ends sql.NullString
		if err := q.QueryRowContext(ctx, `SELECT role, expiration_time FROM permissions WHERE id = ?`, existing.String).Scan(&had, &ends); err != nil {
			return permission{}, err
		}
		ended = ends.Valid && ends.String <= now
		if wanted.raiseOnly && !ended {
			wanted.Role = better(had, wanted.Role)
			expiration = nil
			if ends.Valid {
				expiration = ends.String
			}
		}
	}
	if !membership && (!existing.Valid || ended) && (wanted.Type == "user" || wanted.Type == "group") {
		if err := oneMoreShared(ctx, q, item.ID); err != nil {
			return permission{}, err
		}
	}
	if existing.Valid {
		if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM permissions WHERE id = ? AND role = ? AND expiration_time IS ? AND allow_file_discovery = ?)`,
			existing.String, wanted.Role, expiration, boolInt(wanted.AllowFileDiscovery)).Scan(&same); err != nil {
			return permission{}, err
		}
		if _, err := q.ExecContext(ctx, `UPDATE permissions SET role = ?, expiration_time = ?, allow_file_discovery = ? WHERE id = ?`,
			wanted.Role, expiration, boolInt(wanted.AllowFileDiscovery), existing.String); err != nil {
			return permission{}, err
		}
	} else {
		existing = sql.NullString{String: NewID(), Valid: true}
		if _, err := q.ExecContext(ctx, `INSERT INTO permissions (id, `+target+`, type, role, user_id, email_address, domain, group_id,
			allow_file_discovery, expiration_time, created_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, existing.String, item.ID, wanted.Type,
			wanted.Role, nilIfEmpty(to.userID), nilIfEmpty(to.address), nilIfEmpty(to.organization), nilIfEmpty(to.group),
			boolInt(wanted.AllowFileDiscovery), expiration, now); err != nil {
			return permission{}, err
		}
	}
	people, err := api.reachedBy(ctx, q, to)
	if err != nil {
		return permission{}, err
	}
	if !membership {
		if err := showShared(ctx, q, item.ID, person.UserID, people, now); err != nil {
			return permission{}, err
		}
	}
	if !same && !wanted.unlisted && !wanted.gallery {
		if err := sharingModified(ctx, q, person, item); err != nil {
			return permission{}, err
		}
	}
	if err := noteChange(ctx, q, item.ID); err != nil {
		return permission{}, err
	}
	fresh, err := loadFile(ctx, q, person, item.ID)
	if err != nil {
		return permission{}, err
	}
	granted, err := api.permissionByID(ctx, q, fresh, permissionID(permission{kind: wanted.Type, rowID: existing.String,
		userID: to.userID, groupID: to.group, domain: to.organization}))
	if err != nil {
		return permission{}, err
	}
	// The item shows on their Activity page either way; mail and push only when the sharer notifies.
	if (had != granted.role || ended) && !wanted.unlisted {
		for _, userID := range people {
			if err := tell(ctx, q, notice{user: userID, kind: "share", file: item.ID, actor: person.UserID,
				role: granted.role, message: wanted.message, quiet: !wanted.notify}); err != nil {
				return permission{}, err
			}
		}
		if wanted.notify && to.address != "" {
			if err := api.invite(ctx, q, person, existing.String, item.ID, to.address, granted.role, wanted.message); err != nil {
				return permission{}, err
			}
		}
	}
	return granted, api.recordPermission(ctx, q, person, item, &granted, nil)
}

// recordPermission writes a permission change to the item's activity.
func (api *API) recordPermission(ctx context.Context, q querier, person member, item *file, added, removed *permission) error {
	detail := map[string]any{}
	for name, perm := range map[string]*permission{"addedPermissions": added, "removedPermissions": removed} {
		if perm != nil {
			detail[name] = []any{activityPermission(perm)}
		}
	}
	if err := writeLog(ctx, q, sharingLogged(person, item, added, removed)); err != nil {
		return err
	}
	return api.record(ctx, q, person, item, "permissionChange", detail)
}

// expirationFor reads a permission's end: in the future, no more than a
// year ahead, and on a folder only for a viewer, as the Drive API allows it.
// The year runs to the end of the day a year from now, as a calendar shows that
// day whole in whatever time zone it is read.
func expirationFor(item *file, wanted permissionInput) (any, error) {
	if wanted.ExpirationTime == nil || *wanted.ExpirationTime == "" {
		return nil, nil
	}
	when, err := writeTime(*wanted.ExpirationTime)
	if err != nil {
		return nil, err
	}
	if when <= Now() {
		return nil, invalid("The expiration time must be in the future.")
	}
	if when > time.Now().UTC().AddDate(1, 0, 1).Format(timeLayout) {
		return nil, invalid("The expiration time cannot be more than one year in the future.")
	}
	if item.isFolder() && wanted.Role != "reader" {
		return nil, invalid("On a folder only a viewer's access can expire.")
	}
	return when, nil
}
