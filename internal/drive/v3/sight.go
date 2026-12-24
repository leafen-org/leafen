package v3

import (
	"context"
	"database/sql"
	"errors"
)

// What a person may find without a folder to look in is their own items,
// and what others' items they reach (sight): those of the shared drives they
// are members of; those given to them or to a group they are in, and those
// they came to by a link and kept something of; what others keep in their
// folders; and all in the
// folders these open, at any depth, down to a folder whose access is
// limited. Each list and search starts from these, so it reads what the person
// may see, never every item on the server, and each item it shows is asked its
// role (roles), so one no longer theirs drops out.
type sight struct {
	// domains are the organization and the target audiences whose permissions
	// reach them, as a JSON list, "[]" for someone outside it (domainsOf): what
	// these may find is theirs to find too.
	domains string
	drives  []string // shared drives they are a member of
	folders []string // others' folders whose items they see
	items   []string // others' items they see in no such folder, or the folder itself
	loose   []string // their own items in a folder they don't see, which their My Drive shows
	beside  []string // the folders of the items they see without a permission on the item itself
}

// openFolders are the folders of others a person sees into: those given to
// them, those others keep in theirs, and every folder in these whose access
// isn't limited — but for one in their spam, and what is in it. It takes the
// person's ID, their groups (groupsOf) and the time now.
const openFolders = `WITH RECURSIVE open(id) AS (
	SELECT p.file_id FROM permissions p JOIN files f ON f.id = p.file_id
		WHERE (p.user_id = ?1 OR p.group_id IN (SELECT value FROM json_each(?2))) AND (p.expiration_time IS NULL OR p.expiration_time > ?3)
		AND NOT EXISTS (SELECT 1 FROM file_user_state s WHERE s.file_id = p.file_id AND s.user_id = ?1 AND s.spam_time IS NOT NULL)
		AND f.mime_type = 'application/vnd.google-apps.folder'
	UNION SELECT g.file_id FROM guests g JOIN files f ON f.id = g.file_id WHERE g.host_id = ?1 AND f.inherited_permissions_disabled = 0
		AND f.mime_type = 'application/vnd.google-apps.folder'
	UNION SELECT c.id FROM open JOIN files c INDEXED BY files_folders ON c.parent_id = open.id
		WHERE c.mime_type = 'application/vnd.google-apps.folder' AND c.inherited_permissions_disabled = 0)
	SELECT id FROM open`

func (api *API) sightOf(ctx context.Context, q querier, person member) (*sight, error) {
	if person.run != nil {
		// An app has its own place, and no more (place.go).
		return &sight{domains: "[]", drives: []string{person.rootFolderID}}, nil
	}
	now := Now()
	domains, err := api.domainsOf(ctx, person)
	if err != nil {
		return nil, err
	}
	seen := &sight{domains: domains}
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return nil, err
	}
	if seen.drives, err = idsOf(ctx, q, `SELECT DISTINCT p.drive_id FROM permissions p JOIN drives d ON d.id = p.drive_id
		WHERE `+theirs+` AND d.deleted_time IS NULL`, person.UserID, groups); err != nil {
		return nil, err
	}
	if seen.folders, err = idsOf(ctx, q, openFolders, person.UserID, groups, now); err != nil {
		return nil, err
	}
	if seen.items, err = idsOf(ctx, q, `SELECT p.file_id FROM permissions p WHERE p.file_id IS NOT NULL
			AND (p.user_id = ?1 OR p.group_id IN (SELECT value FROM json_each(?3)))
			AND (p.expiration_time IS NULL OR p.expiration_time > ?2)
		UNION SELECT g.file_id FROM guests g WHERE g.host_id = ?1
		UNION SELECT k.file_id FROM file_user_state k JOIN files f ON f.id = k.file_id WHERE k.user_id = ?1 AND k.others = 1 AND k.removed = 0
			AND f.owner_id IS NOT ?1 AND NOT EXISTS (SELECT 1 FROM permissions m WHERE m.drive_id = f.drive_id
				AND (m.user_id = ?1 OR m.group_id IN (SELECT value FROM json_each(?3))))`,
		person.UserID, now, groups); err != nil {
		return nil, err
	}
	if seen.beside, err = idsOf(ctx, q, `SELECT DISTINCT f.parent_id FROM json_each(?) j CROSS JOIN files f ON f.id = j.value
		WHERE f.parent_id IS NOT NULL AND f.drive_id IS NULL AND NOT EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = f.id)`,
		listed(seen.items)); err != nil {
		return nil, err
	}
	seen.loose, err = api.looseOf(ctx, q, person, seen.folders)
	return seen, err
}

// seesInto says whether a person sees into a folder as openFolders finds
// it, walking up from the folder rather than down from all they see: it,
// or a folder above it with nothing limiting access between them, given to
// them or their groups (not in their spam), or another's kept in a folder of
// theirs. It takes the person's ID, their groups (groupsOf), the time now
// and the folder.
const seesInto = `WITH RECURSIVE up(id, parent, climbs) AS (
	SELECT f.id, f.parent_id, f.mime_type = 'application/vnd.google-apps.folder' AND f.inherited_permissions_disabled = 0 FROM files f WHERE f.id = ?4
	UNION SELECT f.id, f.parent_id, f.mime_type = 'application/vnd.google-apps.folder' AND f.inherited_permissions_disabled = 0
		FROM up JOIN files f ON f.id = up.parent WHERE up.climbs)
	SELECT EXISTS (SELECT 1 FROM up JOIN files f ON f.id = up.id WHERE f.mime_type = 'application/vnd.google-apps.folder' AND (
		EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = up.id
			AND (p.user_id = ?1 OR p.group_id IN (SELECT value FROM json_each(?2))) AND (p.expiration_time IS NULL OR p.expiration_time > ?3)
			AND NOT EXISTS (SELECT 1 FROM file_user_state s WHERE s.file_id = up.id AND s.user_id = ?1 AND s.spam_time IS NOT NULL))
		OR (f.inherited_permissions_disabled = 0 AND EXISTS (SELECT 1 FROM guests g WHERE g.file_id = up.id AND g.host_id = ?1))))`

// keptAway is an item a person keeps in another's folder, and that folder.
type keptAway struct{ id, parent string }

// looseOf are a person's own items in folders of others they don't see
// into: one whose ownership came to them, or in a folder no longer shared
// with them. open are the folders shared with them or their groups; a folder
// they see otherwise — open to the organization or to whoever has its link —
// keeps what is theirs in it.
func (api *API) looseOf(ctx context.Context, q querier, person member, open []string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT f.id, f.parent_id FROM guests g JOIN files f ON f.id = g.file_id WHERE g.owner_id = ?`, person.UserID)
	if err != nil {
		return nil, err
	}
	var all []keptAway
	for rows.Next() {
		var one keptAway
		if err := rows.Scan(&one.id, &one.parent); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sees := map[string]bool{}
	for _, id := range open {
		sees[id] = true
	}
	return api.looseAmong(ctx, q, person, all, func(folder string) (bool, error) { return sees[folder], nil })
}

// looseAmong are those of a person's items in others' folders that are loose
// (looseOf): in a folder they don't see into (sees) and hold no role on.
func (api *API) looseAmong(ctx context.Context, q querier, person member, kept []keptAway, sees func(folder string) (bool, error)) ([]string, error) {
	var loose []string
	known := api.rolesOf(q, person)
	for _, one := range kept {
		seen, err := sees(one.parent)
		if err != nil {
			return nil, err
		}
		if seen {
			continue
		}
		held, err := known.on(ctx, one.parent)
		if err != nil {
			return nil, err
		}
		if held.role == "" {
			loose = append(loose, one.id)
		}
	}
	return loose, nil
}

// roles reads a person's role on many items, each folder above them asked
// once: what a list, a search or a history shows is asked the same question
// as any one item (role), without walking up from each.
type roles struct {
	api    *API
	q      querier
	person member
	held   map[string]heldOn
	// asks is whether the person may ask for approvals on what an owner has, by the owner.
	asks map[string]bool
}

// heldOn is the person's role on an item, whether it lets them see whom the
// item is shared with (mayReadSharing), and whether the item is there.
type heldOn struct {
	role    string
	sharing bool
	there   bool
}

func (api *API) rolesOf(q querier, person member) *roles {
	return &roles{api: api, q: q, person: person, held: map[string]heldOn{}, asks: map[string]bool{}}
}

// mayAskApproval is approvalsAllowed, each owner's files asked of once.
func (known *roles) mayAskApproval(ctx context.Context, item *file) (bool, error) {
	if allowed, read := known.asks[item.Owner.String]; read {
		return allowed, nil
	}
	allowed, err := known.api.approvalsAllowed(ctx, known.person.UserID, item)
	if err == nil {
		known.asks[item.Owner.String] = allowed
	}
	return allowed, err
}

// on is the person's role on the item with an ID.
func (known *roles) on(ctx context.Context, id string) (heldOn, error) {
	if held, read := known.held[id]; read {
		return held, nil
	}
	item := file{ID: id}
	err := known.q.QueryRowContext(ctx, `SELECT f.owner_id, f.parent_id, f.drive_id, f.inherited_permissions_disabled, f.trashed, f.mime_type, f.shortcut_target_id, `+rulesOfDrive+`
		FROM files f WHERE f.id = ?`, id).
		Scan(&item.Owner, &item.Parent, &item.Drive, &item.InheritedOff, &item.Trashed, &item.MimeType, &item.ShortcutTarget, &item.Rules)
	if errors.Is(err, sql.ErrNoRows) {
		known.held[id] = heldOn{}
		return heldOn{}, nil
	}
	if err != nil {
		return heldOn{}, err
	}
	role, err := known.of(ctx, &item)
	if err != nil {
		return heldOn{}, err
	}
	known.held[id] = heldOn{role: role, sharing: role != "" && mayReadSharing(&item, role), there: true}
	return known.held[id], nil
}

// of is the person's role on an item, as role finds it: the item's own
// permissions, and what its folder gives — a role on it, or an editor's
// when the folder is the person's.
func (known *roles) of(ctx context.Context, item *file) (string, error) {
	// An app's place says it of each item whole, its folders' access counted.
	if placed, role, err := known.api.placeRole(ctx, known.q, known.person, item); err != nil || placed {
		return role, err
	}
	alone := *item
	alone.InheritedOff = true
	role, err := known.api.role(ctx, known.q, known.person, &alone)
	if err != nil || role == "owner" || item.InheritedOff || !item.Parent.Valid {
		return role, err
	}
	if hidden, err := known.api.hiddenFrom(ctx, known.person, item); err != nil || hidden {
		return "", err
	}
	// Nor does it to what a data protection rule keeps them from.
	if kept, err := known.api.protectedFrom(ctx, known.q, known.person, item); err != nil || kept {
		return "", err
	}
	// What a person is shut from with its owner, its folder doesn't let them in to.
	if !item.Drive.Valid {
		if shut, err := known.api.shutFrom(ctx, known.q, known.person, item.Owner.String); err != nil || shut {
			return "", err
		}
	}
	above, err := known.on(ctx, item.Parent.String)
	if err != nil {
		return "", err
	}
	if above.role == "owner" {
		above.role = "writer"
	}
	return better(role, above.role), nil
}

// less are those of many items the person's role on is less than wanted, an
// editor's at most. An item with nothing of its own to say who has it — no
// permission on it, its access not limited, its owner its folder's or its
// drive the owner, no data protection rule holding for it — is had as its
// folder is (of), so a folder answers once for all such items in it.
func (known *roles) less(ctx context.Context, ids []string, wanted string) ([]string, error) {
	rows, err := known.q.QueryContext(ctx, `SELECT f.id, CASE WHEN f.inherited_permissions_disabled = 0 AND (f.drive_id IS NOT NULL OR p.owner_id IS f.owner_id)
			AND NOT EXISTS (SELECT 1 FROM permissions own WHERE own.file_id = f.id)
			AND NOT EXISTS (SELECT 1 FROM protection_findings g WHERE g.file_id = f.id AND g.holds = 1) THEN COALESCE(p.id, f.id) ELSE f.id END
		FROM json_each(?) j CROSS JOIN files f ON f.id = j.value LEFT JOIN files p ON p.id = f.parent_id`, listed(ids))
	if err != nil {
		return nil, err
	}
	asked := map[string]string{}
	for rows.Next() {
		var id, by string
		if err := rows.Scan(&id, &by); err != nil {
			rows.Close()
			return nil, err
		}
		asked[id] = by
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var less []string
	for _, id := range ids {
		held := heldOn{}
		if by, there := asked[id]; there {
			if held, err = known.on(ctx, by); err != nil {
				return nil, err
			}
		}
		if !atLeast(held.role, wanted) {
			less = append(less, id)
		}
	}
	return less, nil
}
