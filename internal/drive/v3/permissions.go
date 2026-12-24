package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
)

// A permission as the API names it: a person's is their ID, the same on
// every item, as the Drive API's permission IDs are; the link's is
// "anyoneWithLink"; the organization's is its ID, and a group's the group's;
// one waiting for an address no account has yet keeps an ID of its own.
type permission struct {
	id, kind, role                          string
	userID, email, name, domain, expiration string
	discoverable, pendingOwner              bool
	inheritedFrom                           string
	rowID                                   string
	groupID                                 string
	members                                 int // how many are in the group
	// gone is a target audience's that its administrators deleted.
	gone bool
	// details are where the person's access on the item comes from: its own
	// permission and the folders' it inherits, the role shown the highest.
	details []detail
	// ownsFolder is someone whose folder the item is in, who edits what others
	// put there: no one takes that from them while it is in there.
	ownsFolder bool
}

// detail is one place an access comes from: the item itself, or a folder
// above it, unseen where who asks doesn't see that folder; and whether it is
// membership of the item's shared drive.
type detail struct {
	role, inheritedFrom string
	unseen, member      bool
}

const anyoneID = "anyoneWithLink"

func (perm permission) resource(person member) permissionWire {
	resource := permissionWire{Kind: "drive#permission", ID: perm.id, Type: perm.kind, Role: perm.role,
		Deleted: perm.gone, PendingOwner: perm.pendingOwner, ExpirationTime: perm.expiration, LeafenOwnsFolder: perm.ownsFolder}
	switch perm.kind {
	case "user":
		resource.EmailAddress = perm.email
		if perm.name != "" {
			resource.DisplayName = &perm.name
		}
		resource.PendingInvite = perm.userID == ""
	case "group":
		resource.DisplayName, resource.MemberCount = &perm.name, &perm.members
	case "domain":
		resource.Domain = &perm.domain
		if perm.name != "" {
			resource.DisplayName = &perm.name
		}
		resource.AllowFileDiscovery = &perm.discoverable
	case "anyone":
		resource.AllowFileDiscovery = &perm.discoverable
	}
	details := perm.details
	if len(details) == 0 {
		details = []detail{{role: perm.role, inheritedFrom: perm.inheritedFrom}}
	}
	resource.PermissionDetails = make([]permissionDetailWire, len(details))
	for i, from := range details {
		resource.PermissionDetails[i] = permissionDetailWire{PermissionType: "file", Role: from.role, Inherited: from.inheritedFrom != ""}
		if from.member {
			resource.PermissionDetails[i].PermissionType = "member"
		}
		if !from.unseen {
			resource.PermissionDetails[i].InheritedFrom = from.inheritedFrom
		}
	}
	return resource
}

// shown are permissions as the API answers them to a person: one that comes
// from a folder they don't see — their file in a folder no longer shared with
// them, or one given to them alone — says that it is inherited, not from where.
func (known *roles) shown(ctx context.Context, perms []permission) ([]permissionWire, error) {
	list := make([]permissionWire, len(perms))
	for at, perm := range perms {
		perm.details = slices.Clone(perm.details)
		for i := range perm.details {
			from := &perm.details[i]
			if from.inheritedFrom == "" {
				continue
			}
			above, err := known.on(ctx, from.inheritedFrom)
			if err != nil {
				return nil, err
			}
			from.unseen = above.role == ""
		}
		list[at] = perm.resource(known.person)
	}
	return list, nil
}

// answerPermission answers one permission as a person is shown it.
func (api *API) answerPermission(response http.ResponseWriter, request *http.Request, person member, perm permission) {
	list, err := api.rolesOf(api.store.DB(), person).shown(request.Context(), []permission{perm})
	if err != nil {
		writeBackendError(response, err)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,id,type,role"
	}
	writeFields(response, fields, list[0])
}

// permissionsOf reads an item's permissions as its share dialog lists
// them: its owner, its own, then those it takes from the folders above it
// up to a folder whose access is limited, whose owners edit what is in them.
func (api *API) permissionsOf(ctx context.Context, q querier, item *file) ([]permission, error) {
	var list []permission
	if item.Owner.Valid {
		list = append(list, permission{id: item.Owner.String, kind: "user", role: "owner", userID: item.Owner.String,
			email: item.OwnerEmail, name: item.OwnerName})
	}
	at := map[string]int{}
	// put adds one to the list; the same person, link or organization again
	// from a folder above is one row: its highest role, with where each comes from.
	put := func(perm permission) {
		if item.Owner.Valid && perm.userID == item.Owner.String {
			return
		}
		index, ok := at[perm.id]
		if !ok {
			at[perm.id] = len(list)
			list = append(list, perm)
			return
		}
		kept := &list[index]
		kept.details, kept.ownsFolder = append(kept.details, perm.details...), kept.ownsFolder || perm.ownsFolder
		if roleRank[perm.role] > roleRank[kept.role] {
			kept.role = perm.role
		}
	}
	// add puts the permissions on an item or a shared drive in the list: those
	// of a folder above, or the drive, as inherited from it.
	add := func(id, inherited, only string) error {
		rows, err := q.QueryContext(ctx, `SELECT p.id, p.type, p.role, COALESCE(p.user_id, ''), COALESCE(p.email_address, m.email_address, ''),
			COALESCE(m.display_name, ''), COALESCE(p.domain, ''), COALESCE(p.group_id, ''), COALESCE(p.expiration_time, ''), p.allow_file_discovery, p.pending_owner, p.drive_id IS NOT NULL
			FROM permissions p LEFT JOIN members m ON m.user_id = p.user_id
			WHERE (p.file_id = ? OR p.drive_id = ?) AND (p.expiration_time IS NULL OR p.expiration_time > ?) AND (? = '' OR p.role = ?)
			ORDER BY p.created_time, p.id`, id, id, Now(), only, only)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var perm permission
			var member bool
			if err := rows.Scan(&perm.rowID, &perm.kind, &perm.role, &perm.userID, &perm.email, &perm.name, &perm.domain,
				&perm.groupID, &perm.expiration, &perm.discoverable, &perm.pendingOwner, &member); err != nil {
				return err
			}
			perm.inheritedFrom = inherited
			perm.id = permissionID(perm)
			perm.details = []detail{{role: perm.role, inheritedFrom: inherited, member: member}}
			put(perm)
		}
		return rows.Err()
	}
	// Whoever owns the nearest folder edits by it what is in it: those above it that are theirs too, up to the top of
	// their drive, give them nothing more.
	owners := map[string]bool{}
	id, parent, limited := item.ID, item.Parent, item.InheritedOff
	for depth := 0; depth < maxDepth; depth++ {
		inherited := ""
		if depth > 0 {
			inherited = id
		}
		if err := add(id, inherited, ""); err != nil {
			return nil, err
		}
		if limited && item.Drive.Valid {
			// A shared drive's managers keep access to its limited folders.
			if err := add(item.Drive.String, item.Drive.String, "organizer"); err != nil {
				return nil, err
			}
		}
		if limited || !parent.Valid {
			break
		}
		id = parent.String
		above := permission{kind: "user", role: "writer", inheritedFrom: id, ownsFolder: true, details: []detail{{role: "writer", inheritedFrom: id}}}
		if err := q.QueryRowContext(ctx, `SELECT f.parent_id, f.inherited_permissions_disabled, COALESCE(f.owner_id, ''), COALESCE(m.email_address, ''), COALESCE(m.display_name, '')
			FROM files f LEFT JOIN members m ON m.user_id = f.owner_id WHERE f.id = ?`, id).
			Scan(&parent, &limited, &above.userID, &above.email, &above.name); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			return nil, err
		}
		if above.id = above.userID; above.userID != "" && !owners[above.userID] {
			owners[above.userID] = true
			put(above)
		}
	}
	return list, api.nameThem(ctx, list)
}

// mayReadSharing says whether a role sees whom an item is shared with: an
// editor's or more, and none who may only read or comment; a shared drive's
// members are every member's to see.
func mayReadSharing(item *file, role string) bool {
	return item.isDriveTop() || atLeast(role, "writer")
}

func permissionID(perm permission) string {
	switch {
	case perm.kind == "anyone":
		return anyoneID
	case perm.kind == "domain":
		return perm.domain
	case perm.kind == "group":
		return perm.groupID
	case perm.userID != "":
		return perm.userID
	}
	return perm.rowID
}

func (api *API) listPermissions(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	if of, err := api.inAppPlace(ctx, api.store.DB(), person, id); err != nil {
		writeBackendError(response, err)
		return
	} else if of {
		api.listViewers(response, request, person, id)
		return
	}
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if err == nil && !mayReadSharing(item, role) {
		err = errInsufficient
	}
	if !api.answerFind(response, id, err) {
		return
	}
	perms, err := api.permissionsOf(ctx, api.store.DB(), item)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	// As in the Drive API: the whole list, until a page's size is asked for.
	size, offset, ok := pageOf(response, request, len(perms)+1)
	if !ok {
		return
	}
	perms, next := pageFrom(perms, size, offset)
	answer := permissionListWire{Kind: "drive#permissionList", NextPageToken: next}
	if answer.Permissions, err = api.rolesOf(api.store.DB(), person).shown(ctx, perms); err != nil {
		writeBackendError(response, err)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,nextPageToken,permissions(kind,id,type,role)"
	}
	writeFields(response, fields, answer)
}

func (api *API) getPermission(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	// Anyone sees what is theirs.
	if err == nil && !mayReadSharing(item, role) && request.PathValue("permissionId") != person.UserID {
		err = errInsufficient
	}
	if !api.answerFind(response, id, err) {
		return
	}
	perm, err := api.permissionByID(ctx, api.store.DB(), item, request.PathValue("permissionId"))
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.answerPermission(response, request, person, perm)
}

// permissionByID is the item's permission an ID names. One that waited for
// an address takes its person's ID once they come by its invitation
// (giveWaiting keeps the row): a list read before then names it still by the
// ID it had, which names the person's now.
func (api *API) permissionByID(ctx context.Context, q querier, item *file, permissionID string) (permission, error) {
	perms, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return permission{}, err
	}
	for _, perm := range perms {
		if perm.id == permissionID {
			return perm, nil
		}
	}
	for _, perm := range perms {
		if perm.kind == "user" && perm.userID != "" && perm.rowID == permissionID {
			return perm, nil
		}
	}
	return permission{}, &apiError{status: http.StatusNotFound, reason: "notFound", message: "Permission not found: " + permissionID + "."}
}
