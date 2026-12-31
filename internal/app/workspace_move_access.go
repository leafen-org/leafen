package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// Who could open what, carried along when a workspace moves to another
// Leafen server: the people paired with accounts there keep their page
// shares and teamspace places, a page shared with every member, a group or
// an address stays so, the groups and the settings on its people, its
// owners among them, go too (workspace_move_groups.go), what keeps people
// from pages and values stays (workspace_move_page_limits.go), and the
// public links and sites are told to the new server to offer turning on
// again at its address — none goes public by itself. The bundle
// (docs/bundle.md) stays the content alone; this goes beside it as a file
// of lines (workspace_move_access_lines.go) and goes in once the pages are
// in.

// workspaceMoveAccess is what a move carries beside the bundle.
type workspaceMoveAccess struct {
	Permissions []workspaceMovePermission      `json:"permissions,omitempty"`
	Teamspaces  []workspaceMoveTeamspaceMember `json:"teamspaces,omitempty"`
	Links       []workspaceMoveLink            `json:"links,omitempty"`
	Sites       []workspaceMoveSite            `json:"sites,omitempty"`
	Forms       []workspaceMoveForm            `json:"forms,omitempty"`
	// What keeps people from pages and values (workspace_move_page_limits.go).
	PageRoles      []workspaceMovePlaceRoles     `json:"pageRoles,omitempty"`
	Unlinks        []string                      `json:"unlinks,omitempty"`
	PropertyAccess []workspaceMovePropertyAccess `json:"propertyAccess,omitempty"`
	// The groups and the settings on the workspace's people (workspace_move_groups.go).
	Groups            []workspaceMoveGroup            `json:"groups,omitempty"`
	TeamspaceSettings *workspaceMoveTeamspaceSettings `json:"teamspaceSettings,omitempty"`
	Restricted        []string                        `json:"restricted,omitempty"`
	Owners            []string                        `json:"owners,omitempty"`
	// Applied is set once the shares went in, so a job run again skips them.
	Applied bool `json:"applied,omitempty"`
	// File holds all of it but Links, Sites and Forms, which the moved workspace's
	// summary reads, where the old server sent it apart; the lists above
	// are an older job's or an older server's.
	File *workspaceMoveAccessFile `json:"file,omitempty"`
}

// workspaceMovePermission is a page share: to a person (by the old server's
// account), an address not signed up yet, a group, or the workspace's members.
type workspaceMovePermission struct {
	PageID        string `db:"page_id" json:"pageId"`
	PrincipalType string `db:"principal_type" json:"principalType"`
	PrincipalID   string `db:"principal_id" json:"principalId,omitempty"`
	Role          string `db:"role" json:"role"`
	// MakesPages lets a database's readers make pages in it (share_page_making.go).
	MakesPages bool `db:"makes_pages" json:"makesPages,omitempty"`
}

type workspaceMoveTeamspaceMember struct {
	TeamspaceID string `db:"teamspace_id" json:"teamspaceId"`
	// UserID is the person's account there, or the group's ID where
	// PrincipalType is "group" (which an older server reads as no one it paired).
	UserID        string `db:"user_id" json:"userId"`
	PrincipalType string `db:"principal_type" json:"principalType,omitempty"`
	Role          string `db:"role" json:"role"`
	// PageRole is the member's own role on the teamspace's pages, if any.
	PageRole string `db:"page_role" json:"pageRole,omitempty"`
}

// workspaceMoveLink is a page open to anyone with its link on the old server.
type workspaceMoveLink struct {
	PageID    string `db:"page_id" json:"pageId"`
	ExpiresAt string `db:"expires_at" json:"expiresAt,omitempty"`
}

// workspaceMoveSite is a page published as a site on the old server.
type workspaceMoveSite struct {
	PageID string `db:"page_id" json:"pageId"`
	Slug   string `db:"slug" json:"slug"`
}

// collectWorkspaceMoveAccess reads, on the old server, what the move
// carries, all at once, for a new server that takes no file of it.
func collectWorkspaceMoveAccess(app core.App, workspaceID string) (workspaceMoveAccess, error) {
	access := workspaceMoveAccess{}
	if err := writeWorkspaceMoveAccessLines(app, workspaceID, func(line workspaceMoveAccessLine) error {
		switch {
		case line.Group != nil:
			access.Groups = append(access.Groups, *line.Group)
		case line.Restricted != "":
			access.Restricted = append(access.Restricted, line.Restricted)
		case line.Owner != "":
			access.Owners = append(access.Owners, line.Owner)
		case line.TeamspaceSettings != nil:
			access.TeamspaceSettings = line.TeamspaceSettings
		case line.Teamspace != nil:
			access.Teamspaces = append(access.Teamspaces, *line.Teamspace)
		case line.PageRole != nil:
			access.PageRoles = append(access.PageRoles, *line.PageRole)
		case line.Unlink != "":
			access.Unlinks = append(access.Unlinks, line.Unlink)
		case line.Property != nil:
			access.PropertyAccess = append(access.PropertyAccess, *line.Property)
		case line.Permission != nil:
			access.Permissions = append(access.Permissions, *line.Permission)
		case line.Link != nil:
			access.Links = append(access.Links, *line.Link)
		case line.Site != nil:
			access.Sites = append(access.Sites, *line.Site)
		case line.Form != nil:
			access.Forms = append(access.Forms, *line.Form)
		}
		return nil
	}); err != nil {
		return access, err
	}
	return access, nil
}

// collectWorkspaceMovePublicPages reads the pages public on the old server,
// and the forms open to the web there.
func collectWorkspaceMovePublicPages(app core.App, workspaceID string, access *workspaceMoveAccess) error {
	if err := app.DB().NewQuery(`
		SELECT [[root_page_id]] AS page_id, [[expires_at]] AS expires_at FROM {{leafen_public_share_links}}
		WHERE [[workspace_id]] = {:workspace} AND [[web_enabled]] = 1 ORDER BY [[root_page_id]]`).
		Bind(dbx.Params{"workspace": workspaceID}).All(&access.Links); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], [[view_id]] FROM {{leafen_form_links}}
		WHERE [[workspace_id]] = {:workspace} AND [[enabled]] = 1 AND [[audience]] = {:web} ORDER BY [[page_id]], [[view_id]]`).
		Bind(dbx.Params{"workspace": workspaceID, "web": formAudienceWeb}).All(&access.Forms); err != nil {
		return err
	}
	return app.DB().NewQuery(`
		SELECT [[root_page_id]] AS page_id, [[slug]] AS slug FROM {{leafen_public_sites}}
		WHERE [[workspace_id]] = {:workspace} AND [[published]] = 1 ORDER BY [[root_page_id]]`).
		Bind(dbx.Params{"workspace": workspaceID}).All(&access.Sites)
}

// applyWorkspaceMoveAccess puts the carried shares in on the new server: a
// person's only when they were paired with an account here, a guest's not
// paired by their email (workspace_move_guests.go), a group's when it was
// made here, an address's and the members' as they were, on the pages that
// came in — a file's a turn's window from where the last turn stopped, saying
// when none are left; an older job's lists at once. Teamspace places and
// groups went in with the pages (applyWorkspaceMovePageLimits).
func applyWorkspaceMoveAccess(app core.App, workspaceID, ownerID string, access *workspaceMoveAccess,
	people []workspaceImportPerson) (bool, error) {
	paired := map[string]string{}
	for _, person := range people {
		if person.TargetID != "" && person.PairOf == "" {
			paired[person.SourceID] = person.TargetID
		}
	}
	addresses := workspaceMoveGuestAddresses(people)
	guests, err := newWorkspaceMoveAddressGuests(app, workspaceID, ownerID)
	if err != nil {
		return false, err
	}
	now := time.Now().UTC().UnixMilli()
	rules := newWorkspaceMoveRulesIn(app, workspaceID, ownerID, people, now)
	from, shares, read, ruled, done := int64(0), 0, int64(0), false, true
	waiting := []workspaceMoveOwnSettings{}
	if access.File != nil {
		from = access.File.Offset
	}
	err = eachWorkspaceMoveAccessLine(app.DataDir(), access, from, func(line workspaceMoveAccessLine, next int64) (bool, error) {
		if access.File != nil {
			read, access.File.Offset = next-from, next
		}
		if err := applyWorkspaceMoveImport(app, workspaceID, line, paired); err != nil {
			return false, err
		}
		if len(line.Identities) > 0 {
			shares += len(line.Identities) / 10
			if err := rules.identities(line.Identities); err != nil {
				return false, err
			}
		}
		if line.OwnSettings != nil {
			// A line's places go in at once, each far cheaper than a share.
			shares += 1 + len(line.OwnSettings.Places)/10 + len(line.OwnSettings.Requests)
			if len(line.OwnSettings.Requests) > 0 {
				waiting = append(waiting, *line.OwnSettings)
			} else if err := rules.ownSettings(*line.OwnSettings); err != nil {
				return false, err
			}
		}
		if line.Permission != nil {
			shares++
			if err := applyWorkspaceMoveShare(app, workspaceID, ownerID, *line.Permission, paired, addresses, guests, now); err != nil {
				return false, err
			}
		}
		if line.LeftPerson != nil {
			if err := rules.left(*line.LeftPerson); err != nil {
				return false, err
			}
		}
		if line.RuleShare != nil {
			shares++
			if err := rules.put(*line.RuleShare); err != nil {
				return false, err
			}
		}
		if line.PageRule != nil {
			// The rules go in in one turn with what finishes them.
			ruled = true
			if err := rules.rule(*line.PageRule); err != nil {
				return false, err
			}
		}
		if access.File != nil && !ruled && (shares >= workspaceMoveAccessTurnShares || read >= workspaceMoveAccessTurnBytes) {
			done = false
			return false, nil
		}
		return true, nil
	})
	if err == nil && done {
		err = rules.finish()
	}
	// What people wait for is asked once all that opens the pages is in.
	for _, settings := range waiting {
		if err == nil {
			err = rules.ownSettings(settings)
		}
	}
	return done, err
}

// applyWorkspaceMoveShare puts one carried share in, an address's letting in
// the account that proved it (workspaceMoveAddressGuests).
func applyWorkspaceMoveShare(app core.App, workspaceID, ownerID string, share workspaceMovePermission, paired, addresses map[string]string,
	guests *workspaceMoveAddressGuests, now int64) error {
	principal := share.PrincipalID
	switch share.PrincipalType {
	case "user":
		principal = paired[share.PrincipalID]
		if address := addresses[share.PrincipalID]; principal == "" && address != "" {
			share.PrincipalType, principal = "email", address
		}
	case "workspace":
		principal = workspaceID
	case "email", "group":
	default:
		return nil
	}
	if principal == "" {
		return nil
	}
	// A person's share of a page that is their own private page here, or
	// the owner's of a teamspace page, which they open anyway, goes
	// without: a page shared with whoever moved it may now be its own
	// person's private page, and the share is what opens it to them.
	result, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_permissions}}
			([[id]],[[workspace_id]],[[page_id]],[[principal_type]],[[principal_id]],[[role]],[[makes_pages]],[[created_by]],[[created_at]],[[updated_at]])
		SELECT {:id},{:workspace},[[id]],{:type},{:principal},{:role},{:makesPages},{:owner},{:now},{:now}
		FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace}
			AND NOT ({:type} = 'user' AND ([[private_owner_id]] = {:principal} OR ({:principal} = {:owner} AND [[teamspace_id]] != '')))
			AND ({:type} != 'group' OR ` + workspaceMoveGroupHere("{:principal}") + `)
		ON CONFLICT ([[page_id]],[[principal_type]],[[principal_id]]) DO NOTHING`).
		Bind(dbx.Params{"id": security.RandomString(15), "workspace": workspaceID, "page": share.PageID,
			"type": share.PrincipalType, "principal": principal, "role": share.Role, "owner": ownerID, "now": now,
			"makesPages": share.MakesPages && sharePageMakingRole(share.Role)}).
		Execute()
	if err != nil || share.PrincipalType != "email" {
		return err
	}
	if added, err := result.RowsAffected(); err != nil || added == 0 {
		return err
	}
	return guests.admit(normalizePageShareEmail(principal))
}

// applyWorkspaceMoveAccessTurn puts a turn of the carried shares in once the
// moved workspace's pages and history are in, and notes how far in the job.
func (r *durableJobRunner) applyWorkspaceMoveAccessTurn(job storedJob, payload workspaceImportJobPayload) error {
	return r.app.RunInTransaction(func(txApp core.App) error {
		current, err := loadStoredJob(txApp, job.ID, job.Owner)
		if err != nil || current.Status != durableJobStatusQueued {
			return err
		}
		applied := *payload.MoveAccess
		if applied.File != nil {
			file := *applied.File
			applied.File = &file
		}
		done, err := applyWorkspaceMoveAccess(txApp, current.WorkspaceID, current.Owner, &applied, payload.People)
		if err != nil {
			return err
		}
		applied.Applied = done
		payload.MoveAccess = &applied
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		now := r.clock.now().UnixMilli()
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_jobs}} SET [[payload_json]] = {:payload}, [[not_before]] = {:notBefore}, [[updated]] = {:updated}
			WHERE [[id]] = {:id} AND [[owner]] = {:owner} AND [[status]] = 'queued'
		`).Bind(dbx.Params{
			"id": current.ID, "owner": current.Owner, "payload": string(encoded),
			"notBefore": now + durableJobReadyDelay.Milliseconds(), "updated": now,
		}).Execute()
		return err
	})
}

// workspaceMovedSummary is what the new server offers once a moved workspace
// is in: the people who weren't paired with an account here, to invite, and
// the pages that were public there and the forms open to the web there, to
// turn on again here.
type workspaceMovedSummary struct {
	People []workspaceMovedPerson `json:"people"`
	Links  []workspaceMovedPage   `json:"links"`
	Sites  []workspaceMovedPage   `json:"sites"`
	Forms  []workspaceMovedForm   `json:"forms"`
}

type workspaceMovedPerson struct {
	Name  string `db:"name" json:"name"`
	Email string `db:"email" json:"email"`
}

type workspaceMovedPage struct {
	PageID string `json:"pageId"`
	Title  string `json:"title"`
}

// readWorkspaceMovedSummary reads it from the people the move kept and the
// last move's finished job, its pages named as its reader reads them; nil
// when the workspace didn't move here.
func readWorkspaceMovedSummary(app core.App, readerID, workspaceID string) *workspaceMovedSummary {
	summary := workspaceMovedSummary{People: []workspaceMovedPerson{}, Links: []workspaceMovedPage{}, Sites: []workspaceMovedPage{}, Forms: []workspaceMovedForm{}}
	// dropped read: what a moved workspace's screen shows only; unread, it
	// lists none of the people left to invite. Each one's account is found by
	// the accounts' lowered-address index (the kept address lowered already,
	// without its column's text affinity, so the index takes it): compared
	// lowered on the fly, each one read every account on the server.
	_ = queryAll(app.DB().NewQuery(`
		SELECT m.[[name]] AS name, m.[[email]] AS email FROM {{leafen_workspace_moved_people}} m
		WHERE m.[[workspace_id]] = {:workspace} AND m.[[email]] != ''
			AND NOT EXISTS (SELECT 1 FROM {{users}} u WHERE lower(trim(u.[[email]])) = +m.[[email]]
				AND EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} w WHERE w.[[workspace_id]] = {:workspace} AND w.[[user_id]] = u.[[id]]))
		ORDER BY m.[[name]], m.[[email]]`).Bind(dbx.Params{"workspace": workspaceID}), &summary.People)
	var raw string
	// dropped read: a summary's words only; unread, it goes without the move's
	if err := app.DB().NewQuery(`
		SELECT [[payload_json]] FROM {{leafen_jobs}}
		WHERE [[workspace_id]] = {:workspace} AND [[kind]] = {:kind} AND [[request_id]] LIKE 'workspace-move:%' AND [[status]] = 'completed'
		ORDER BY [[updated]] DESC LIMIT 1`).Bind(dbx.Params{"workspace": workspaceID, "kind": workspaceImportJobKind}).Row(&raw); err != nil {
		if len(summary.People) == 0 {
			return nil
		}
		return &summary
	}
	payload := workspaceImportJobPayload{}
	if json.Unmarshal([]byte(raw), &payload) == nil {
		summary.People = workspaceMovedInvitees(summary.People, payload.People)
	}
	if payload.MoveAccess != nil {
		title := func(pageID string) (string, bool) {
			var value string
			err := app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:id} AND [[workspace]] = {:workspace}`).
				Bind(dbx.Params{"id": pageID, "workspace": workspaceID}).Row(&value)
			// dropped read: words only; unread, the page goes untitled in the summary
			return value, err == nil
		}
		on := func(table, pageID, live string) bool {
			var count int
			// dropped read: shown only, as above; unread, the page is listed
			// as one whose sharing is left to open again.
			_, _ = queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{`+table+`}} WHERE [[root_page_id]] = {:id} AND [[workspace_id]] = {:workspace} AND `+live).
				Bind(dbx.Params{"id": pageID, "workspace": workspaceID}), &count)
			return count > 0
		}
		for _, link := range payload.MoveAccess.Links {
			if value, ok := title(link.PageID); ok && !on("leafen_public_share_links", link.PageID, "[[web_enabled]] = 1") {
				summary.Links = append(summary.Links, workspaceMovedPage{PageID: link.PageID, Title: value})
			}
		}
		for _, site := range payload.MoveAccess.Sites {
			if value, ok := title(site.PageID); ok && !on("leafen_public_sites", site.PageID, "[[published]] = 1") {
				summary.Sites = append(summary.Sites, workspaceMovedPage{PageID: site.PageID, Title: value})
			}
		}
		summary.Forms = workspaceMovedForms(app, workspaceID, payload.MoveAccess.Forms)
	}
	if len(summary.People)+len(summary.Links)+len(summary.Sites)+len(summary.Forms) == 0 {
		return nil
	}
	names := newListedNames()
	for _, moved := range [][]workspaceMovedPage{summary.Links, summary.Sites} {
		for index := range moved {
			names.page(moved[index].PageID, &moved[index].Title)
		}
	}
	names.asRead(app, readerID)
	return &summary
}

// workspaceMovePageRole is the member's own role on a teamspace's pages a
// move keeps: a member's only, and one this server knows.
func workspaceMovePageRole(place workspaceMoveTeamspaceMember) string {
	if place.Role != teamspaceMemberRoleMember || !validTeamspacePageRole(place.PageRole) {
		return ""
	}
	return place.PageRole
}
