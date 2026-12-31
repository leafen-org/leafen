package app

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account's history: a
// person's sign-ins, reads, edits, permission changes, tokens and
// connections and agent work, newest first in one list, from the sign-in
// records and the organization's audit events, which journal the workspaces'
// activity too (workspace.activity.*).
// Who sees what is the server's to say:
//   - the account itself: all of it, and what others did to it;
//   - those who keep the organization's audit log: the same;
//   - anyone else of the organization, unless it turned this off
//     (account_history_policy.go): of the account's work on pages, that on
//     pages they have full access to; sign-ins and the organization's own
//     matters they don't see.
// Opening another's history goes in the audit log; they aren't told, so it
// isn't in their own.

const (
	// accountHistoryFetch is how much of each source a pass reads, and
	// accountHistoryPasses how many passes a page of history takes at most.
	accountHistoryFetch  = 200
	accountHistoryPasses = 5
)

type accountHistoryCursor struct {
	At   int64
	Kind string
	ID   string
}

func (cursor accountHistoryCursor) String() string {
	if cursor.Kind == "" {
		return ""
	}
	return strconv.FormatInt(cursor.At, 10) + ":" + cursor.Kind + ":" + cursor.ID
}

func parseAccountHistoryCursor(raw string) (accountHistoryCursor, bool) {
	if raw == "" {
		return accountHistoryCursor{}, true
	}
	at, rest, ok := strings.Cut(raw, ":")
	kind, id, ok2 := strings.Cut(rest, ":")
	value, err := strconv.ParseInt(at, 10, 64)
	if !ok || !ok2 || err != nil || value < 0 || kind == "" || id == "" || len(raw) > organizationAuditMaxCursorBytes {
		return accountHistoryCursor{}, false
	}
	return accountHistoryCursor{At: value, Kind: kind, ID: id}, true
}

// older says an item comes after the cursor, newest first.
func (cursor accountHistoryCursor) older(item accountHistoryItem) bool {
	if cursor.Kind == "" {
		return true
	}
	if item.At != cursor.At {
		return item.At < cursor.At
	}
	if item.Kind != cursor.Kind {
		return item.Kind < cursor.Kind
	}
	return item.ID < cursor.ID
}

func readAccountHistoryRoute(event *core.RequestEvent) error {
	viewer, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	userID := strings.TrimSpace(event.Request.PathValue("userId"))
	notFound := func() error {
		return apiError(event, http.StatusNotFound, errorCodeOrganizationAuditNotFound, "No history to show.")
	}
	membership, err := authorizeOrganization(event.App, viewer.Id, organizationID, permissionOrganizationActive)
	if err != nil {
		return refusalUnlessStorage(err, notFound)
	}
	if member, err := accountOfOrganization(event.App, organizationID, userID); err != nil {
		return organizationAuditError(event, err, "account-history-member")
	} else if !member {
		return notFound()
	}
	scope := ""
	audit, err := authorizedOrganizationAudit(event.App, viewer.Id, organizationID)
	if err != nil {
		return organizationAuditError(event, err, "account-history-audit")
	}
	switch {
	case viewer.Id == userID:
		scope = "self"
	case audit:
		scope = "all"
	default:
		policy, err := accountHistoryPolicyOf(event.App, organizationID)
		if err != nil {
			return organizationAuditError(event, err, "account-history-policy")
		}
		if !policy.ScopedView {
			return notFound()
		}
		scope = "scoped"
	}
	limit := accountHistoryPerPage
	if raw := strings.TrimSpace(event.Request.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > accountHistoryPerPage {
			return apiError(event, http.StatusBadRequest, errorCodeOrganizationAuditInvalid, refusalMessage("Check the history query.",
				queryCountProblem("limit", accountHistoryPerPage, raw)))
		}
		limit = parsed
	}
	cursor, ok := parseAccountHistoryCursor(strings.TrimSpace(event.Request.URL.Query().Get("cursor")))
	if !ok {
		return apiError(event, http.StatusBadRequest, errorCodeOrganizationAuditInvalid, refusalMessage("Check the history query.", queryCursorProblem))
	}
	// Reads gathered in the last second show too (read_log_buffer.go).
	flushReadLog(event.App)
	// Someone without a name goes by their address to whom the organization's people are listed with theirs.
	emailShown := audit
	if !audit && membership.Role != organizationRoleGuest {
		_, narrow, err := organizationPeopleOfRestricted(event.App, viewer.Id, organizationID, membership.Role)
		if err != nil {
			return organizationAuditError(event, err, "account-history-people")
		}
		emailShown = !narrow
	}
	reader := accountHistoryReader{app: event.App, organizationID: organizationID, userID: userID, viewerID: viewer.Id, scope: scope, emailShown: emailShown,
		full: map[string]bool{}, readable: map[string]bool{}, titles: map[string]*string{}}
	items, next, err := reader.page(cursor, limit)
	if err != nil {
		return organizationAuditError(event, err, "account-history-read")
	}
	if viewer.Id != userID && cursor.Kind == "" {
		if err := insertOrganizationAuditEvent(event.App, organizationAuditEvent{OrganizationID: organizationID, ActorID: viewer.Id,
			Action: "account_history.view", TargetType: "user", TargetID: userID, Metadata: map[string]any{"scope": scope}}); err != nil {
			return organizationAuditError(event, err, "account-history-view")
		}
	}
	return event.JSON(http.StatusOK, accountHistoryResponse{UserID: userID, Name: userDisplayName(event.App, userID, emailShown || viewer.Id == userID),
		Scope: scope, Items: items, NextCursor: next})
}

// accountOfOrganization is whether someone is a member of the organization.
func accountOfOrganization(app core.App, organizationID, userID string) (bool, error) {
	found := 0
	_, err := queryRow(app.DB().NewQuery(`SELECT
		EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} WHERE [[organization]] = {:organization} AND [[user]] = {:user})`).
		Bind(dbx.Params{"organization": organizationID, "user": userID}), &found)
	return found == 1, err
}

// authorizedOrganizationAudit is whether the viewer reads the organization's
// whole audit log; err is the check the database failed, not a refusal.
func authorizedOrganizationAudit(app core.App, viewerID, organizationID string) (bool, error) {
	_, err := authorizeOrganization(app, viewerID, organizationID, permissionOrganizationAuditLog)
	if storageFailure(err) {
		return false, err
	}
	return err == nil, nil
}

type accountHistoryReader struct {
	app                                     core.App
	organizationID, userID, viewerID, scope string
	full, readable                          map[string]bool
	titles                                  map[string]*string
	// emailShown: the viewer is shown the addresses of the organization's people.
	emailShown bool
}

// page is the history after a cursor, as many items as the viewer may see up
// to limit, and where the next page starts.
func (reader accountHistoryReader) page(cursor accountHistoryCursor, limit int) ([]accountHistoryItem, string, error) {
	shown := []accountHistoryItem{}
	position := cursor
	for pass := 0; pass < accountHistoryPasses; pass++ {
		batch, safe, more, err := reader.batch(position)
		if err == nil && reader.scope == "self" {
			err = reader.learnOpens(batch)
		}
		if err != nil {
			return nil, "", err
		}
		for _, item := range batch {
			// Past the safe cut a source may have more not read yet.
			if more && safe.older(item) {
				break
			}
			position = accountHistoryCursor{At: item.At, Kind: item.Kind, ID: item.ID}
			seen, ok, err := reader.seen(item)
			if err != nil {
				return nil, "", err
			}
			if ok {
				if shown = append(shown, seen); len(shown) > limit {
					break
				}
			}
		}
		if len(shown) > limit {
			break
		}
		if !more {
			return shown, "", nil
		}
	}
	if len(shown) > limit {
		last := shown[limit-1]
		return shown[:limit], accountHistoryCursor{At: last.At, Kind: last.Kind, ID: last.ID}.String(), nil
	}
	// Passes ran out with nothing more to show yet: go on from where they got.
	return shown, position.String(), nil
}

// batch reads each source's next items after a position, newest first; safe
// is the oldest item every source has been read to, when some had more.
func (reader accountHistoryReader) batch(position accountHistoryCursor) ([]accountHistoryItem, accountHistoryCursor, bool, error) {
	own, err := reader.audits(position, false)
	if err != nil {
		return nil, accountHistoryCursor{}, false, err
	}
	sources := [][]accountHistoryItem{own}
	if reader.scope != "scoped" {
		toMe, err := reader.audits(position, true)
		if err != nil {
			return nil, accountHistoryCursor{}, false, err
		}
		signIns, err := reader.signIns(position)
		if err != nil {
			return nil, accountHistoryCursor{}, false, err
		}
		sources = append(sources, toMe, signIns)
	}
	merged := []accountHistoryItem{}
	safe, more := accountHistoryCursor{}, false
	for _, items := range sources {
		merged = append(merged, items...)
		if len(items) == accountHistoryFetch {
			last := items[len(items)-1]
			cut := accountHistoryCursor{At: last.At, Kind: last.Kind, ID: last.ID}
			// The newest of the cut points: past it some source may have more.
			if !more || !safe.older(last) {
				safe, more = cut, true
			}
		}
	}
	sort.Slice(merged, func(a, b int) bool {
		left, right := merged[a], merged[b]
		if left.At != right.At {
			return left.At > right.At
		}
		if left.Kind != right.Kind {
			return left.Kind > right.Kind
		}
		return left.ID > right.ID
	})
	return merged, safe, more, nil
}

// after is the SQL for a source's items of a kind after a position.
func accountHistoryAfter(position accountHistoryCursor, kind, at, id string, params dbx.Params) string {
	if position.Kind == "" {
		return "1"
	}
	params["cursorAt"], params["cursorId"] = position.At, strings.TrimPrefix(position.ID, kind+":")
	switch {
	case kind < position.Kind:
		return at + " <= {:cursorAt}"
	case kind == position.Kind:
		return "(" + at + " < {:cursorAt} OR (" + at + " = {:cursorAt} AND " + id + " < {:cursorId}))"
	}
	return at + " < {:cursorAt}"
}

// accountHistoryAboutSQL is whether an audit line is about the account
// {:user}: its subject, the member a line of the organization's settings or a
// SCIM update was about (metadata's userId — an admin role given or taken, a
// role changed, a member removed), the member a group or a page's share took
// or lost (memberId), or the person a teamspace's membership changed
// (principalId). Before, only the subject counted, so what was done to a
// person through their membership or a group never reached their history.
const accountHistoryAboutSQL = `([[subject_id]] = {:user}
	OR json_extract([[metadata_json]], '$.userId') = {:user}
	OR json_extract([[metadata_json]], '$.memberId') = {:user}
	OR (json_extract([[metadata_json]], '$.principalType') = 'user' AND json_extract([[metadata_json]], '$.principalId') = {:user}))`

// audits are the organization's audit events the account did, or, toMe,
// those others did to it.
func (reader accountHistoryReader) audits(position accountHistoryCursor, toMe bool) ([]accountHistoryItem, error) {
	kind, who := "audit", "[[actor_id]] = {:user}"
	if toMe {
		kind, who = "to_me", accountHistoryAboutSQL+" AND [[actor_id]] != {:user}"
		// Who opened one's history one isn't told.
		if reader.scope == "self" {
			who += " AND [[action]] != 'account_history.view'"
		}
	}
	params := dbx.Params{"organization": reader.organizationID, "user": reader.userID, "limit": accountHistoryFetch}
	rows := []storedOrganizationAuditEvent{}
	if err := queryAll(reader.app.DB().NewQuery(`SELECT [[id]], [[organization_id]], [[workspace_id]], [[actor_id]], [[action]], [[subject_type]],
		[[subject_id]], [[metadata_json]], [[created]], `+organizationAuditTargetNameSQL+` AS [[target_name]], `+organizationAuditGonePeopleSQL+` FROM {{leafen_organization_audit_events}}
		WHERE [[organization_id]] = {:organization} AND `+who+` AND `+accountHistoryAfter(position, kind, "[[created]]", "[[id]]", params)+`
		ORDER BY [[created]] DESC, [[id]] DESC LIMIT {:limit}`).Bind(params), &rows); err != nil {
		return nil, err
	}
	items, lines := make([]accountHistoryItem, 0, len(rows)), make([]organizationAuditLine, 0, len(rows))
	for _, row := range rows {
		metadata := map[string]any{}
		_ = json.Unmarshal([]byte(row.MetadataJSON), &metadata)
		nameOrganizationAuditPeople(metadata, row)
		lines = append(lines, organizationAuditLine{Action: row.Action, TargetType: row.TargetType, TargetID: row.TargetID,
			WorkspaceID: row.WorkspaceID, Metadata: metadata})
		item := accountHistoryItem{ID: kind + ":" + row.ID, Kind: kind, Action: row.Action, At: row.OccurredAt, WorkspaceID: row.WorkspaceID,
			TargetType: row.TargetType, TargetID: row.TargetID, Metadata: metadata}
		if toMe {
			item.ActorID, item.ActorName = row.ActorID, userDisplayName(reader.app, row.ActorID, reader.emailShown || row.ActorID == reader.viewerID)
			// Who asked for one, one isn't told.
			if reader.scope == "self" {
				delete(metadata, organizationAuditAskedByKey)
				delete(metadata, organizationAuditAskedByNameKey)
			}
		}
		switch row.TargetType {
		case "page", "row", "database_row":
			item.PageID = row.TargetID
		case "scope":
			// A read log's page, whose lines a member who isn't told of the log stays untold of.
			if page, ok := strings.CutPrefix(row.TargetID, "page:"); ok && reader.scope != "scoped" {
				item.PageID = page
			}
		default:
			item.PageID, _ = metadata["pageId"].(string)
		}
		if item.PageID == "" && (accountHistoryNamesTarget(row.TargetType) || reader.scope == "all" && accountHistoryNamesPlace(row.TargetType)) &&
			row.TargetName.Valid && !row.PersonGone {
			item.TargetName = &row.TargetName.String
		}
		items = append(items, item)
	}
	if err := readOrganizationAuditLines(reader.app, lines); err != nil {
		return nil, err
	}
	for _, item := range items {
		reader.leaveUnnamed(item)
	}
	return items, nil
}

// leaveUnnamed takes from a line what the history names on its own, or not
// at all: a read log's page is named, or not, as any page's line is (seen),
// and one's own history, which outlives being where it was done, names no
// workspace, teamspace or database, nor the page a setting took.
func (reader accountHistoryReader) leaveUnnamed(item accountHistoryItem) {
	if item.TargetType == "scope" && (reader.scope == "self" || reader.title(item.PageID) != nil) {
		delete(item.Metadata, "name")
	}
	if reader.scope != "self" {
		return
	}
	delete(item.Metadata, "workspace")
	if item.TargetType == "database_property" {
		delete(item.Metadata, "name")
		delete(item.Metadata, "database")
	}
	changes, _ := item.Metadata["changes"].([]any)
	for _, change := range changes {
		if change, ok := change.(map[string]any); ok && accountHistoryPlaceSettings[change["setting"]] {
			delete(change, "from")
			delete(change, "to")
		}
	}
}

// accountHistoryPlaceSettings are the settings whose value is what a place or
// a page is called: one's own history says only that they changed it.
var accountHistoryPlaceSettings = map[any]bool{"name": true, "domain": true, "landingPage": true}

// accountHistoryNamesTarget says whether a line's target is a person or an
// invitation, whom the history names as the audit log does: a member's
// removal said only that someone was removed. A workspace or a teamspace is
// left unnamed, as one's own history outlives being in it.
func accountHistoryNamesTarget(targetType string) bool {
	switch targetType {
	case "user", "workspace_member", "workspace_owner", "organization_owner", "organization_settings",
		"organization_membership", "workspace_invitation", "workspace_name_invitation":
		return true
	}
	return false
}

// accountHistoryNamesPlace says whether a line's target is a place or a
// group whoever reads the organization's audit log is told by name there, as
// they are in a person's history: a role changed said neither where nor in
// what (2026-12-28).
func accountHistoryNamesPlace(targetType string) bool {
	switch targetType {
	case "workspace", "teamspace", "permission_group", "permission_group_member", "organization":
		return true
	}
	return false
}

// signIns are the account's sign-in attempts.
func (reader accountHistoryReader) signIns(position accountHistoryCursor) ([]accountHistoryItem, error) {
	params := dbx.Params{"user": reader.userID, "limit": accountHistoryFetch}
	// Sign-ins keep their time in nanoseconds.
	after := "1"
	if position.Kind != "" {
		params["from"], params["to"], params["cursorId"] = position.At*1_000_000, (position.At+1)*1_000_000, strings.TrimPrefix(position.ID, "sign_in:")
		switch {
		case "sign_in" < position.Kind:
			after = "[[occurred_at]] < {:to}"
		case "sign_in" == position.Kind:
			after = "([[occurred_at]] < {:from} OR ([[occurred_at]] < {:to} AND [[occurred_at]] >= {:from} AND [[id]] < {:cursorId}))"
		default:
			after = "[[occurred_at]] < {:from}"
		}
	}
	rows := []storedAuthAuditEvent{}
	if err := queryAll(reader.app.DB().NewQuery(`SELECT [[id]], [[method]], [[phase]], [[outcome]], [[reason_code]], [[reason_status]], [[diagnostic_reference]], [[user_agent]], [[ip]], [[occurred_at]]
		FROM {{leafen_auth_audit_events}} WHERE [[owner_id]] = {:user} AND `+after+`
		ORDER BY [[occurred_at]] DESC, [[id]] DESC LIMIT {:limit}`).Bind(params), &rows); err != nil {
		return nil, err
	}
	items := make([]accountHistoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, accountHistoryItem{ID: "sign_in:" + row.ID, Kind: "sign_in", Action: row.Method, At: row.OccurredAt / 1_000_000,
			Outcome: row.Outcome, Reason: row.ReasonCode, ReasonStatus: row.ReasonStatus, Method: row.Method, Phase: row.Phase, Device: row.UserAgent})
	}
	return items, nil
}

// seen is an item as the viewer may see it, or not at all. One's own history
// keeps its lines of a page closed to them — one they left, or the page
// holding a database shared with them alone — without the page's name, now or
// as the line kept it; a read's line of a page gone since keeps none either,
// as the page may have been closed to them.
func (reader accountHistoryReader) seen(item accountHistoryItem) (accountHistoryItem, bool, error) {
	if item.PageID != "" && item.TargetName == nil {
		item.TargetName = reader.title(item.PageID)
		if reader.scope == "self" && !reader.readable[item.PageID] {
			delete(item.Metadata, "title")
			if item.TargetName != nil {
				item.TargetName, item.Masked = nil, true
				delete(item.Metadata, "name")
				delete(item.Metadata, "previousName")
			}
		}
		// The name it had as the line was kept, with the names of the pages it
		// mentions in it, is a page gone's alone: this one says its own now, as
		// its reader reads it.
		if item.TargetName != nil {
			delete(item.Metadata, "title")
		}
	}
	if reader.scope != "scoped" {
		return item, true, nil
	}
	if item.PageID == "" {
		return item, false, nil
	}
	full, err := reader.hasFull(item.PageID)
	return item, full, err
}

// hasFull is whether the viewer has full access to a page; err is the check
// the database failed, not a refusal.
func (reader accountHistoryReader) hasFull(pageID string) (bool, error) {
	if known, ok := reader.full[pageID]; ok {
		return known, nil
	}
	_, err := authorizeRequestedPageRole(reader.app, reader.viewerID, pageID, pageAccessRoleFullAccess)
	if storageFailure(err) {
		return false, err
	}
	reader.full[pageID] = err == nil
	return err == nil, nil
}

// learnOpens works out together which of the items' pages the viewer may
// open now.
func (reader accountHistoryReader) learnOpens(items []accountHistoryItem) error {
	asked := []string{}
	for _, item := range items {
		if _, known := reader.readable[item.PageID]; !known && item.PageID != "" {
			reader.readable[item.PageID] = false
			asked = append(asked, item.PageID)
		}
	}
	if len(asked) == 0 {
		return nil
	}
	open, err := personReader(reader.viewerID).opensAbove(reader.app, asked)
	for id := range open {
		reader.readable[id] = open[id]
	}
	return err
}

// title is a page's title now, "" for one without, or nil for a page gone,
// which the screen names as gone ("삭제됨") and an untitled one "제목 없음".
func (reader accountHistoryReader) title(pageID string) *string {
	if title, ok := reader.titles[pageID]; ok {
		return title
	}
	var title *string
	// dropped read: the item's words only; unread, it reads as a page gone
	if page, err := reader.app.FindRecordById(pagesCollection, pageID); err == nil {
		// Read by whoever reads the history, not the person it is of.
		name := pageTitleAsRead(reader.app, reader.viewerID, page)
		title = &name
	}
	reader.titles[pageID] = title
	return title
}
