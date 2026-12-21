package v3

import (
	"context"
	"database/sql"
	"errors"
	"sync"
)

// The roles a person can hold on an item, in Google Drive's names, ranked
// by what each allows.
var roleRank = map[string]int{"": 0, "reader": 1, "commenter": 2, "writer": 3, "fileOrganizer": 4, "organizer": 5, "owner": 6}

// atLeast says whether role allows at least what wanted does.
func atLeast(role, wanted string) bool {
	return roleRank[role] >= roleRank[wanted]
}

func better(a, b string) string {
	if roleRank[b] > roleRank[a] {
		return b
	}
	return a
}

// folderDepth is how deep folders go, as Google's: a folder a hundred
// levels below the top of My Drive or a shared drive is the deepest one;
// making or moving a folder deeper is refused (depth.go).
const folderDepth = 100

// maxDepth bounds a walk up an item's folders: from an item in the deepest
// folder to the drive's top it always arrives.
const maxDepth = folderDepth + 2

// role is the most a person may do with an item: the one boundary every
// method asks before it reads or changes one. It reads the owner; the
// person's own permissions and their groups', the organization's and
// anyone's with the link, on the item and on each folder above it up to a
// folder whose access is limited (which keeps what its own permissions give
// and no more); a folder of the person's the item is in; and, for a shared
// drive's item, what the drive itself lets in (inDrive). Someone shut from its
// owner (shutFrom) reaches nothing of theirs, nor does one a data protection
// rule keeps from what the item holds (protectedFrom). Whoever asks with no
// sign-in has anyone's alone, and reads at most (anonymous.go).
func (api *API) role(ctx context.Context, q querier, person member, item *file) (string, error) {
	if person.anonymous() {
		return api.anonymousRole(ctx, q, person, item)
	}
	return api.roleHeld(ctx, q, person, item)
}

func (api *API) roleHeld(ctx context.Context, q querier, person member, item *file) (string, error) {
	if item.Owner.Valid && item.Owner.String == person.UserID {
		return "owner", nil
	}
	if kept, err := api.protectedFrom(ctx, q, person, item); err != nil || kept {
		return "", err
	}
	if item.Drive.Valid {
		held, shut, err := api.inDrive(ctx, q, person, item.Drive.String)
		// Its managers manage all in it, a folder whose access is limited too.
		if err != nil || shut || held == "organizer" {
			return held, err
		}
	} else if shut, err := api.shutFrom(ctx, q, person, item.Owner.String); err != nil || shut {
		return "", err
	}
	best, _, err := api.heldRole(ctx, q, person, item.ID, item.Parent, item.InheritedOff, true)
	return best, err
}

// inDrive is the role a person holds as a member of a shared drive, and
// whether the drive shuts them out of all in it, whatever its items'
// permissions give: one that was deleted, until the administrator brings it
// back; one that lets no one in but its members; or one that lets no one in
// from outside the organization, by its own setting or its unit's. The
// administrator manages every other one.
func (api *API) inDrive(ctx context.Context, q querier, person member, driveID string) (role string, shut bool, err error) {
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return "", true, err
	}
	outside, err := api.isOutside(ctx, person.UserID)
	if err != nil {
		return "", true, err
	}
	domains, err := api.domainsOf(ctx, person)
	if err != nil {
		return "", true, err
	}
	var gone, membersOnly, domainOnly bool
	var unit string
	if err := q.QueryRowContext(ctx, `SELECT deleted_time IS NOT NULL, drive_members_only, domain_users_only, COALESCE(org_unit_id, ''),
		COALESCE((SELECT p.role FROM permissions p WHERE p.drive_id = drives.id AND (p.type = 'anyone' OR `+theirs+` OR `+toDomains+`)
			ORDER BY `+strongest+` LIMIT 1), '') FROM drives WHERE id = ?`, person.UserID, groups, domains, driveID).
		Scan(&gone, &membersOnly, &domainOnly, &unit, &role); err != nil {
		return "", true, err
	}
	switch {
	case gone:
		return "", true, nil
	case person.domainAdmin:
		return "organizer", false, nil
	case person.anonymous():
		// No member, whatever the drive itself gives anyone.
		if membersOnly || domainOnly {
			return "", true, nil
		}
		published, err := person.publishedOnce("drive "+driveID, func() (bool, error) { return api.publishedIn(ctx, q, driveID, unit) })
		return "", !published, err
	case domainOnly && outside, membersOnly && role == "":
		return "", true, nil
	}
	if shut, on, err := api.distrusted(ctx, func() (trusted, error) { return api.trustDrive(ctx, q, driveID) }, person.UserID); err != nil || on {
		if err != nil || shut {
			role = ""
		}
		return role, err != nil || shut, err
	}
	if outside {
		values, err := api.directory.Setting(ctx, unit, externalSharing)
		if err != nil || letsNoneOut(values) {
			return "", true, err
		}
	}
	return role, false, nil
}

// strongest orders permissions p by their role, the one that allows most first.
const strongest = `CASE p.role WHEN 'owner' THEN 6 WHEN 'organizer' THEN 5 WHEN 'fileOrganizer' THEN 4
	WHEN 'writer' THEN 3 WHEN 'commenter' THEN 2 ELSE 1 END DESC`

// rankOf is a role's rank in SQL (roleRank), of the column given.
func rankOf(column string) string {
	return `CASE ` + column + ` WHEN 'owner' THEN 6 WHEN 'organizer' THEN 5 WHEN 'fileOrganizer' THEN 4
	WHEN 'writer' THEN 3 WHEN 'commenter' THEN 2 ELSE 1 END`
}

// inDomains are the domains whose permissions reach one person, read once for
// a request.
type inDomains struct {
	once   sync.Once
	listed string
	err    error
}

// domainsOf are the domains whose permissions reach a person, as a JSON list
// for the permissions' conditions (toDomains): their organization, by its ID,
// and the target audiences they are in (directory.AudienceDomains). None
// reach someone outside the organization: "[]".
func (api *API) domainsOf(ctx context.Context, person member) (string, error) {
	if person.domains == nil {
		return api.readDomainsOf(ctx, person)
	}
	person.domains.once.Do(func() { person.domains.listed, person.domains.err = api.readDomainsOf(ctx, person) })
	return person.domains.listed, person.domains.err
}

func (api *API) readDomainsOf(ctx context.Context, person member) (string, error) {
	if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside || person.organizationID == "" {
		return "[]", err
	}
	audiences, err := api.directory.AudienceDomains(ctx, person.UserID)
	if err != nil {
		return "[]", err
	}
	return listed(append([]string{person.organizationID}, audiences...)), nil
}

// toDomains is the SQL condition, on a permission p, for one given to the
// organization or a target audience: it takes the person's domains (domainsOf).
const toDomains = `(p.type = 'domain' AND p.domain IN (SELECT value FROM json_each(?)))`

// heldRole walks up from an item, reading the role permissions give the
// person; with self false the item's own permissions are left out, for
// what the folders above give.
func (api *API) heldRole(ctx context.Context, q querier, person member, id string, parent sql.NullString, limited, self bool) (string, string, error) {
	best, from := "", ""
	now := Now()
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return "", "", err
	}
	domains, err := api.domainsOf(ctx, person)
	if err != nil {
		return "", "", err
	}
	for depth := 0; depth < maxDepth; depth++ {
		if self || depth > 0 {
			var held sql.NullString
			// A shared drive's members hold their role on its top folder,
			// whose ID is the drive's.
			err := q.QueryRowContext(ctx, `SELECT p.role FROM permissions p WHERE (p.file_id = ? OR p.drive_id = ?)
				AND (p.expiration_time IS NULL OR p.expiration_time > ?)
				AND (p.type = 'anyone' OR `+theirs+` OR `+toDomains+`)
				ORDER BY `+strongest+` LIMIT 1`,
				id, id, now, person.UserID, groups, domains).Scan(&held)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return "", "", err
			}
			if held.Valid && roleRank[held.String] > roleRank[best] {
				best, from = held.String, id
			}
		}
		if limited || !parent.Valid {
			break
		}
		id = parent.String
		var owner sql.NullString
		if err := q.QueryRowContext(ctx, `SELECT parent_id, owner_id, inherited_permissions_disabled FROM files WHERE id = ?`,
			id).Scan(&parent, &owner, &limited); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			return "", "", err
		}
		// A folder of someone they are shut from gives nothing, nor do those
		// above it through it: they have no role there to hand down (roles.of).
		if shut, err := api.shutFrom(ctx, q, person, owner.String); err != nil {
			return "", "", err
		} else if shut {
			break
		}
		// What others put in a person's folder, its owner may edit.
		if owner.Valid && owner.String == person.UserID && roleRank["writer"] > roleRank[best] {
			best, from = "writer", id
		}
	}
	return best, from, nil
}

// mayShare answers whether a person may change who has access to an item:
// in a person's drive its owner, or an editor while editors may share; in a
// shared drive a contributor or more shares a file, and a folder its content
// managers, or its managers alone where the drive keeps that to them.
func mayShare(item *file, role string) bool {
	switch {
	case item.Drive.Valid && item.isFolder() && !item.isDriveTop():
		return role == "organizer" || role == "fileOrganizer" && !item.Rules.has(ruleFoldersByManagers)
	case item.Drive.Valid:
		return atLeast(role, "writer")
	}
	return role == "owner" || atLeast(role, "writer") && item.WritersCanShare
}

// mayGrant answers whether a person may give, change or take away another's
// access to an item — and so hand on the link of an invitation waiting there,
// which lets its holder in as that grant would: whoever may share it, but a
// shared drive's own members, whom its managers alone add, change and remove.
func mayGrant(item *file, role string) bool {
	return mayShare(item, role) && (!item.isDriveTop() || role == "organizer")
}

// mayTakeContent says whether a person holding role may take an item's
// content out of where it is — download it, copy it, unpack it or put it in
// another file, by the API, WebDAV or an import — the one judgment every such
// door asks: not a file only its writers may copy, by its own setting
// (copyRequiresWriterPermission), its shared drive's or a data protection
// rule's, for someone who may only read or comment on it.
func mayTakeContent(item *file, role string) bool {
	if role == "" {
		return false
	}
	// Restricted for writers too, only its owner or a shared drive's
	// managers may.
	if item.WritersRestricted || item.Rules.has(ruleWritersDontCopy|ruleProtectedFromWriters) {
		return role == "owner" || item.Drive.Valid && role == "organizer"
	}
	return !item.CopyNeedsWriter && !item.Rules.has(ruleReadersDontCopy|ruleProtectedFromReaders) || atLeast(role, "writer")
}

// mayTakeVersion is mayTakeContent for a version of a file's content named
// by its ID — an earlier one, or the current one so named —, which only its
// writers read: the one judgment every door that hands out a version's bytes
// asks (revisions' media, content addresses, downloads).
func mayTakeVersion(item *file, role, revision string) bool {
	return mayTakeContent(item, role) && (revision == "" || atLeast(role, "writer"))
}

// driveRules are what holds for an item beside its own settings: its shared
// drive's, and what the data protection rules found in it (protection.go),
// read with each item (rulesOfDrive).
type driveRules int

const (
	// Its readers and commenters, or its writers too, may not download,
	// copy or print.
	ruleReadersDontCopy driveRules = 1 << iota
	ruleWritersDontCopy
	// Only its managers share its folders.
	ruleFoldersByManagers
	// Its items are its members' alone, or the organization's.
	ruleMembersOnly
	ruleDomainOnly
	// What the organization's data protection rules found in the file: its
	// readers and commenters, or its writers too, may not download, copy or
	// print it; no one outside the organization has it, or no one a rule's
	// sharing condition keeps out; and sharing it outside is asked about.
	ruleProtectedFromReaders
	ruleProtectedFromWriters
	ruleProtectedInside
	ruleProtectedBySharing
	ruleProtectedWarns
)

func (rules driveRules) has(rule driveRules) bool { return rules&rule != 0 }

// rulesOfDrive is the SQL of the rules that hold for a file f: its shared
// drive's, none in My Drive, and those of the data protection rules, each of
// which is one bit (protection_rules.does).
const rulesOfDrive = `COALESCE((SELECT (d.copy_requires_writer_permission <> 0) + 2 * (COALESCE(d.download_restriction, '') = 'writers')
	+ 4 * (d.sharing_folders_requires_organizer_permission <> 0) + 8 * (d.drive_members_only <> 0) + 16 * (d.domain_users_only <> 0)
	FROM drives d WHERE d.id = f.drive_id), 0) + COALESCE((SELECT SUM(DISTINCT r.does) FROM protection_findings g JOIN protection_rules r ON r.id = g.rule_id
	WHERE g.file_id = f.id AND g.holds = 1 AND r.state = 'ACTIVE'), 0)`

// manages says whether a role may move, trash and restore an item: its
// owner, or in a shared drive a content manager or manager.
func manages(item *file, role string) bool {
	return role == "owner" || item.Drive.Valid && atLeast(role, "fileOrganizer")
}

// find loads an item and the person's role on it, answering for them when
// it isn't there or they may not see it — Google says not found for both —
// or when their role is less than wanted.
func (api *API) find(ctx context.Context, q querier, person member, id, wanted string) (*file, string, error) {
	item, err := loadFile(ctx, q, person, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", errNotFound
	}
	if err != nil {
		return nil, "", err
	}
	role, err := api.role(ctx, q, person, item)
	if err != nil {
		return nil, "", err
	}
	if role == "" {
		return nil, "", errNotFound
	}
	if !atLeast(role, wanted) {
		return item, role, errInsufficient
	}
	return item, role, nil
}

var (
	errNotFound     = errors.New("not found")
	errInsufficient = errors.New("insufficient permissions")
)
