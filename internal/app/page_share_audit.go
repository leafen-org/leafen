package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who has a page also changes by ways other than a share of its own given,
// changed or taken away: its sharing cut from what is above it and linked
// again, its teamspace's owners' and members' roles there, a private page's
// owner's, an app connected to it, a database shared on its own. Each of
// those runs in auditPageSharing or auditDatabaseSharing, which reads who
// has it before and after and writes the organization's audit log what
// changed, in the change's own transaction: that the sharing was cut or
// linked, then a line for each one whose role is no longer what it was —
// the same lines, "whose, from → to", a share's own change has
// (public_mutation_audit_share.go). A change that moves nobody's access and
// cuts or links nothing leaves none.

// What a page's sharing did with what is above it, as its audit line's
// action says after "public_mutation.".
const (
	pageSharingAuditUnlinked = "unlink_sharing"
	pageSharingAuditRelinked = "relink_sharing"
)

// Whom an audit line's share names besides the principals a page is shared
// with: anyone on the web with its link, a teamspace's owners or members,
// and a connection.
const (
	auditSharePrincipalWeb              = "web"
	auditSharePrincipalTeamspaceOwners  = "teamspace_owners"
	auditSharePrincipalTeamspaceMembers = "teamspace_members"
	auditSharePrincipalConnection       = "connection"
)

// auditedRole is a role a sharing gives, and whether its people make pages
// in the database it is of.
type auditedRole struct {
	Role       string
	MakesPages bool
}

func (role auditedRole) none() bool { return role.Role == "" }

// widerAuditedRole is what someone has by two shares at once.
func widerAuditedRole(a, b auditedRole) auditedRole {
	wide := a
	if a.none() || shareRoleRank(b.Role) > shareRoleRank(a.Role) {
		wide = b
	}
	wide.MakesPages = a.MakesPages || b.MakesPages
	return wide
}

// auditedSharing is who has a page, or a database shared on its own, and
// whether its sharing is its own rather than what is above it.
type auditedSharing struct {
	Unlinked bool
	Roles    map[sharePrincipalKey]auditedRole
}

func (sharing auditedSharing) add(principal sharePrincipalKey, role string) {
	if role == "" || role == teamspacePageRoleNone {
		return
	}
	sharing.Roles[principal] = widerAuditedRole(sharing.Roles[principal], auditedRole{Role: role})
}

// sharingAuditSubject is the page whose sharing changes and who changes it,
// as its audit lines keep them.
type sharingAuditSubject struct {
	OrganizationID, WorkspaceID, PageID, ActorID string
}

func sharingAuditSubjectOf(authorization pageAuthorization) sharingAuditSubject {
	return sharingAuditSubject{
		OrganizationID: authorization.Workspace.Organization.OrganizationID, WorkspaceID: authorization.Workspace.WorkspaceID,
		PageID: authorization.Page.Id, ActorID: authorization.Workspace.PrincipalID,
	}
}

// auditPageSharing makes a change of who has a page and writes its lines.
func auditPageSharing(app core.App, authorization pageAuthorization, now time.Time, change func() error) error {
	before, err := readAuditedPageSharing(app, authorization, now)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	after, err := readAuditedPageSharing(app, authorization, now)
	if err != nil {
		return err
	}
	return writeSharingAuditLines(app, sharingAuditSubjectOf(authorization), nil, before, after, now)
}

// auditDatabaseSharing makes a change of a database's own shares and writes
// its lines, which name the database.
func auditDatabaseSharing(app core.App, authorization pageAuthorization, containerID string, now time.Time, change func() error) error {
	before, err := readAuditedDatabaseSharing(app, containerID)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	after, err := readAuditedDatabaseSharing(app, containerID)
	if err != nil {
		return err
	}
	return writeSharingAuditLines(app, sharingAuditSubjectOf(authorization), databaseAuditMetadata(app, authorization, containerID), before, after, now)
}

// auditPageMadePrivate writes the lines of a page's shares that go as it
// moves to the top of a person's private pages, read before they do: that it
// moved is said by its move's own line, and not who lost it.
func auditPageMadePrivate(app core.App, workspaceID, pageID, ownerID string, now time.Time) error {
	shares, err := loadPageShareRoles(app, workspaceID, []string{pageID}, "[[role]]")
	if err != nil || len(shares) == 0 || ownerID == "" {
		return err
	}
	subject := sharingAuditSubject{WorkspaceID: workspaceID, PageID: pageID, ActorID: ownerID}
	if err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": workspaceID}).Row(&subject.OrganizationID); err != nil {
		return err
	}
	before := auditedSharing{Roles: map[sharePrincipalKey]auditedRole{}}
	after := auditedSharing{Roles: map[sharePrincipalKey]auditedRole{}}
	for _, share := range shares {
		before.add(sharePrincipalKey{share.PrincipalType, share.PrincipalID}, share.Role)
	}
	// Whoever moves it has it in full either way.
	for _, sharing := range []auditedSharing{before, after} {
		sharing.add(sharePrincipalKey{publicMutationPrincipalUser, ownerID}, publicMutationRoleFullAccess)
	}
	return writeSharingAuditLines(app, subject, nil, before, after, now)
}

// databaseAuditMetadata names the database a line of its page is about
// (organizationAuditTargetNameSQL): the page around it was said, and not
// which of its databases.
func databaseAuditMetadata(app core.App, authorization pageAuthorization, containerID string) map[string]any {
	metadata := map[string]any{"databaseId": containerID}
	names, err := databaseContainerNamesFor(app, readerCloser(app, authorization.Workspace.PrincipalID), []string{containerID})
	// dropped read: names the database on the audit line only; unread, the line names its page
	if err == nil && names[containerID].Title != "" {
		metadata["name"] = names[containerID].Title
	}
	return metadata
}

// readAuditedPageSharing is who has a page: by its own shares and those of
// the pages above it follows, its teamspace, owning it as a private page,
// its web link or the one it opens by, and the connections that reach it.
func readAuditedPageSharing(app core.App, authorization pageAuthorization, now time.Time) (auditedSharing, error) {
	page, workspaceID := authorization.Page, authorization.Workspace.WorkspaceID
	sharing := auditedSharing{Roles: map[sharePrincipalKey]auditedRole{}}
	var err error
	if sharing.Unlinked, err = pageShareUnlinked(app, page.Id); err != nil {
		return sharing, err
	}
	if !sharing.Unlinked {
		if sharing.Unlinked, err = pageTeamspaceDefaultUnlinked(app, workspaceID, page); err != nil {
			return sharing, err
		}
	}
	ids, err := loadPageAccessAncestorIDs(app, workspaceID, page.Id)
	if err != nil || len(ids) == 0 {
		return sharing, err
	}
	inherited, err := pageInheritedShareRoles(app, page, workspaceID, ids[1:])
	if err != nil {
		return sharing, err
	}
	for principal, role := range inherited {
		sharing.add(principal, publicMutationRoleFor(role))
	}
	own, err := loadPageShareRoles(app, workspaceID, []string{page.Id}, "[[role]]")
	if err != nil {
		return sharing, err
	}
	for _, row := range own {
		sharing.add(sharePrincipalKey{row.PrincipalType, row.PrincipalID}, row.Role)
	}
	if err := sharing.addTeamspace(app, workspaceID, page); err != nil {
		return sharing, err
	}
	if owner := page.GetString(privatePageOwnerField); ownsPrivatePageRecord(page, owner) {
		role, _, err := privatePageOwnerRole(app, workspaceID, page.Id, owner)
		if err != nil {
			return sharing, err
		}
		sharing.add(sharePrincipalKey{publicMutationPrincipalUser, owner}, publicMutationRoleFor(role))
	}
	web, err := pageWebLinkRole(app, workspaceID, ids, now)
	if err != nil {
		return sharing, err
	}
	sharing.add(sharePrincipalKey{auditSharePrincipalWeb, ""}, web)
	return sharing, sharing.addConnections(app, workspaceID, page)
}

// addTeamspace adds what a page's teamspace gives on it: its owners and
// members theirs, everyone else in the workspace what an open one lets them
// have, and each member with a role of their own on its pages that role,
// while the page takes the teamspace's.
func (sharing auditedSharing) addTeamspace(app core.App, workspaceID string, page *core.Record) error {
	teamspaceID := page.GetString("teamspace_id")
	if teamspaceID == "" {
		return nil
	}
	teamspace := storedTeamspace{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[access]],[[member_page_role]],[[open_page_role]],[[outside_access]] FROM {{leafen_teamspaces}}
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0
	`).Bind(dbx.Params{"id": teamspaceID, "workspaceId": workspaceID}).One(&teamspace)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	owners, members, err := pageTeamspaceGroupRoles(app, workspaceID, teamspace, page.Id)
	if err != nil {
		return err
	}
	everyone, err := pageTeamspaceOutsideRole(app, workspaceID, teamspace, page.Id)
	if err != nil {
		return err
	}
	sharing.add(sharePrincipalKey{auditSharePrincipalTeamspaceOwners, teamspaceID}, owners)
	sharing.add(sharePrincipalKey{auditSharePrincipalTeamspaceMembers, teamspaceID}, members)
	sharing.add(sharePrincipalKey{publicMutationPrincipalWorkspace, workspaceID}, everyone)
	if _, held, err := pageTeamspaceRoles(app, workspaceID, teamspaceID, page.Id); err != nil || held {
		return err
	}
	named := []storedTeamspaceMember{}
	if err := app.DB().NewQuery(`
		SELECT [[principal_type]],[[principal_id]],[[page_role]] FROM {{leafen_teamspace_members}}
		WHERE [[teamspace_id]]={:teamspaceId} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0
			AND [[role]]='member' AND [[page_role]]!=''
	`).Bind(dbx.Params{"teamspaceId": teamspaceID, "workspaceId": workspaceID}).All(&named); err != nil {
		return err
	}
	for _, member := range named {
		sharing.add(sharePrincipalKey{member.PrincipalType, member.PrincipalID}, member.PageRole)
	}
	return nil
}

// addConnections adds the connections that reach the page, which have no
// role there but what each may do anywhere.
func (sharing auditedSharing) addConnections(app core.App, workspaceID string, page *core.Record) error {
	chain, err := pageNotionReachChain(app, page)
	if err != nil {
		return err
	}
	grants, err := pageNotionGrantsIn(app, workspaceID, chain)
	for _, grant := range grants {
		sharing.add(sharePrincipalKey{auditSharePrincipalConnection, grant}, auditSharePrincipalConnection)
	}
	return err
}

// pageWebLinkRole is the role anyone with a web link has on the page whose
// path of sharing is given, itself first: that of the nearest page on it
// whose link is on, "" for none. It reads the path rather than the links'
// page graphs, which settle after a change (public_share_graph_upkeep.go).
func pageWebLinkRole(app core.App, workspaceID string, ids []string, now time.Time) (string, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return "", err
	}
	links := []struct {
		PageID    string `db:"root_page_id"`
		Role      string `db:"role"`
		ExpiresAt string `db:"expires_at"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[root_page_id]],[[role]],[[expires_at]] FROM {{leafen_public_share_links}}
		WHERE [[workspace_id]]={:workspaceId} AND [[web_enabled]]=1 AND [[root_container_id]]=''
			AND [[root_page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
	`).Bind(dbx.Params{"workspaceId": workspaceID, "pages": string(encoded)}).All(&links); err != nil {
		return "", err
	}
	for _, id := range ids {
		for _, link := range links {
			if link.PageID == id && !publicVisibilityExpired(link.ExpiresAt, now) {
				return link.Role, nil
			}
		}
	}
	return "", nil
}

// readAuditedDatabaseSharing is who a database is shared with on its own.
func readAuditedDatabaseSharing(app core.App, containerID string) (auditedSharing, error) {
	sharing := auditedSharing{Roles: map[sharePrincipalKey]auditedRole{}}
	rows := []storedPublicMutationPermission{}
	if err := app.DB().NewQuery(`
		SELECT [[principal_type]],[[principal_id]],[[role]],[[makes_pages]] FROM {{leafen_database_shares}} WHERE [[container_id]]={:containerId}
	`).Bind(dbx.Params{"containerId": containerID}).All(&rows); err != nil {
		return sharing, err
	}
	for _, row := range rows {
		sharing.Roles[sharePrincipalKey{row.PrincipalType, row.PrincipalID}] = auditedRole{
			Role: row.Role, MakesPages: row.MakesPages && sharePageMakingRole(row.Role),
		}
	}
	return sharing, nil
}

// writeSharingAuditLines writes what differs between who had a page or a
// database and who has it now. The lines share the change's time and an id
// that keeps them together in the log's order, the cut or the link first.
func writeSharingAuditLines(
	app core.App, subject sharingAuditSubject, about map[string]any, before, after auditedSharing, now time.Time,
) error {
	shares, err := auditedShareChanges(app, subject.WorkspaceID, before.Roles, after.Roles)
	if err != nil {
		return err
	}
	type auditLine struct {
		action string
		share  *publicMutationAuditShare
	}
	lines := []auditLine{}
	if before.Unlinked != after.Unlinked {
		action := pageSharingAuditRelinked
		if after.Unlinked {
			action = pageSharingAuditUnlinked
		}
		lines = append(lines, auditLine{action: action})
	}
	for _, share := range shares {
		lines = append(lines, auditLine{action: share.auditAction(), share: share})
	}
	operationID := securityRandomID()
	for index, line := range lines {
		metadata := maps.Clone(about)
		if metadata == nil {
			metadata = map[string]any{}
		}
		metadata["operationId"] = operationID
		publicMutationAuditShareMetadata(metadata, line.share)
		if err := insertOrganizationAuditEvent(app, organizationAuditEvent{
			ID:             fmt.Sprintf("%s-%06d", operationID, len(lines)-index),
			OrganizationID: subject.OrganizationID, WorkspaceID: subject.WorkspaceID,
			ActorID: subject.ActorID, Action: "public_mutation." + line.action,
			TargetType: "page", TargetID: subject.PageID, Metadata: metadata, OccurredAt: now.UnixMilli(),
		}); err != nil {
			return err
		}
	}
	return nil
}

// auditAction is the action a share's audit line has: given, changed or
// taken away, the web link's own for anyone on the web.
func (share *publicMutationAuditShare) auditAction() string {
	switch {
	case share.PrincipalType == auditSharePrincipalWeb:
		return publicMutationActionSetWebSharing
	case share.From == "":
		return publicMutationActionGrantPermission
	case share.To == "":
		return publicMutationActionRemovePermission
	}
	return publicMutationActionUpdatePermission
}

// auditedShareChanges is each one whose role differs, named, in the order
// the share window lists them. Someone shared with by their account and by
// their address is one person, with the wider role.
func auditedShareChanges(
	app core.App, workspaceID string, before, after map[sharePrincipalKey]auditedRole,
) ([]*publicMutationAuditShare, error) {
	if maps.Equal(before, after) {
		return nil, nil
	}
	principals := slices.Collect(maps.Keys(before))
	for principal := range after {
		if _, had := before[principal]; !had {
			principals = append(principals, principal)
		}
	}
	named, err := nameAuditedPrincipals(app, workspaceID, principals)
	if err != nil {
		return nil, err
	}
	type changed struct {
		share    *publicMutationAuditShare
		from, to auditedRole
	}
	people := map[sharePrincipalKey]*changed{}
	for _, principal := range principals {
		share := named[principal]
		who := principal
		if share.UserID != "" {
			who = sharePrincipalKey{publicMutationPrincipalUser, share.UserID}
		}
		if people[who] == nil || principal == who {
			held := changed{share: share}
			if people[who] != nil {
				held.from, held.to = people[who].from, people[who].to
			}
			people[who] = &held
		}
		people[who].from = widerAuditedRole(people[who].from, before[principal])
		people[who].to = widerAuditedRole(people[who].to, after[principal])
	}
	shares := []*publicMutationAuditShare{}
	for _, person := range people {
		if person.from == person.to {
			continue
		}
		person.share.From, person.share.FromMakesPages = person.from.Role, person.from.MakesPages
		person.share.To, person.share.ToMakesPages = person.to.Role, person.to.MakesPages
		shares = append(shares, person.share)
	}
	order := []string{auditSharePrincipalWeb, publicMutationPrincipalWorkspace, auditSharePrincipalTeamspaceOwners,
		auditSharePrincipalTeamspaceMembers, publicMutationPrincipalGroup, publicMutationPrincipalUser, publicMutationPrincipalEmail,
		auditSharePrincipalConnection}
	slices.SortFunc(shares, func(a, b *publicMutationAuditShare) int {
		return cmp.Or(
			cmp.Compare(slices.Index(order, a.PrincipalType), slices.Index(order, b.PrincipalType)),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.PrincipalID, b.PrincipalID),
		)
	})
	return shares, nil
}

// nameAuditedPrincipals names those a sharing names as an audit line does.
func nameAuditedPrincipals(app core.App, workspaceID string, principals []sharePrincipalKey) (map[sharePrincipalKey]*publicMutationAuditShare, error) {
	encoded, err := json.Marshal(principals)
	if err != nil {
		return nil, err
	}
	rows := []storedPublicMutationPermission{}
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[principal_type]],[[permission]].[[principal_id]],` + publicMutationPrincipalColumnsSQL + `
		FROM (SELECT {:workspaceId} AS [[workspace_id]], json_extract([[value]],'$.Type') AS [[principal_type]],
				json_extract([[value]],'$.ID') AS [[principal_id]]
			FROM json_each({:principals})) [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
	`).Bind(dbx.Params{"workspaceId": workspaceID, "principals": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	named := make(map[sharePrincipalKey]*publicMutationAuditShare, len(rows))
	for _, row := range rows {
		named[sharePrincipalKey{row.PrincipalType, row.PrincipalID}] = auditShareNamed(app, row)
	}
	return named, nil
}
