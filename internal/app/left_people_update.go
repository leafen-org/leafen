package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whoever left a workspace before leaving closed what its page rules gave
// (page_rule_closings.go) holds those shares still. The update that brings
// this closes them where they were taken out or left by themselves: only what
// a rule gave them before they went. Whoever someone shared a page with by
// hand since keeps them, for they may be meant to go on; so does one made a
// guest, and whoever nothing says how or when they left. The workspace's
// owner chooses there.
// The owner is shown each (left_people_pages.go). All of it is the update's
// one transaction: it is done whole or not at all.

// leftMemberFound is someone who isn't in a workspace any more and holds
// shares its rules gave.
type leftMemberFound struct {
	WorkspaceID    string `db:"workspace_id"`
	OrganizationID string `db:"organization_id"`
	UserID         string `db:"user_id"`
	// Leaving is whether a job settled their leaving, Actor whose it is, and
	// from Queued to Settled is when that was.
	Leaving bool   `db:"leaving"`
	Actor   string `db:"actor"`
	Queued  int64  `db:"queued"`
	Settled int64  `db:"settled"`

	way    string
	leftAt int64
	// sure says leftAt is when they left, not only near it.
	sure bool
}

// leftMembersHoldingRuleShares are those people, not an app's account.
func leftMembersHoldingRuleShares(app core.App) ([]leftMemberFound, error) {
	found := []leftMemberFound{}
	err := app.DB().NewQuery(`
		WITH [[holder]] AS (
			SELECT DISTINCT [[share]].[[workspace_id]], [[share]].[[principal_id]] AS [[user_id]] FROM {{leafen_page_permissions}} [[share]]
			WHERE [[share]].[[rule_id]] != '' AND [[share]].[[principal_type]] = 'user'
		), [[leaving]] AS (
			SELECT [[workspace_id]], [[page_id]] AS [[user_id]], [[owner]], [[created]], MAX([[updated]]) AS [[updated]]
			FROM {{leafen_jobs}} WHERE [[kind]] = {:kind} GROUP BY [[workspace_id]], [[page_id]]
		)
		SELECT [[holder]].[[workspace_id]], [[workspace]].[[organization]] AS [[organization_id]], [[holder]].[[user_id]],
			[[leaving]].[[user_id]] IS NOT NULL AS [[leaving]], COALESCE([[leaving]].[[owner]], '') AS [[actor]],
			COALESCE([[leaving]].[[created]], 0) AS [[queued]], COALESCE([[leaving]].[[updated]], 0) AS [[settled]]
		FROM [[holder]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[holder]].[[workspace_id]]
			AND [[workspace]].[[deletion_job_id]] = '' AND [[workspace]].[[workspace_owner]] != [[holder]].[[user_id]]
		JOIN {{users}} [[account]] ON [[account]].[[id]] = [[holder]].[[user_id]]
		LEFT JOIN [[leaving]] ON [[leaving]].[[workspace_id]] = [[holder]].[[workspace_id]] AND [[leaving]].[[user_id]] = [[holder]].[[user_id]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[member]]
				WHERE [[member]].[[workspace_id]] = [[holder]].[[workspace_id]] AND [[member]].[[user_id]] = [[holder]].[[user_id]])
			AND NOT ` + integrationAccountSQL("[[holder]].[[user_id]]") + `
		ORDER BY [[holder]].[[workspace_id]], [[holder]].[[user_id]]
	`).Bind(dbx.Params{"kind": workspaceMembershipRevocationJobKind}).All(&found)
	return found, err
}

// leavingAuditSlack is how much later than its job an audit line of the same
// leaving may be.
const leavingAuditSlack = int64(time.Minute / time.Millisecond)

// leavingsAudited are the audit lines that say how people left workspaces.
type leavingAudited struct {
	Action         string `db:"action"`
	WorkspaceID    string `db:"workspace_id"`
	OrganizationID string `db:"organization_id"`
	UserID         string `db:"user_id"`
	At             int64  `db:"created"`
}

func leavingsAudited(app core.App) (map[string][]leavingAudited, error) {
	lines := []leavingAudited{}
	if err := app.DB().NewQuery(`
		SELECT [[action]], [[workspace_id]], [[organization_id]], [[subject_id]] AS [[user_id]], [[created]] FROM {{leafen_organization_audit_events}}
		WHERE [[action]] IN ('workspace_member.remove', 'workspace_member.remove_by_managing_organization', 'workspace_member.leave')
		UNION ALL
		SELECT [[action]], '', [[organization_id]], COALESCE(json_extract([[metadata_json]], '$.userId'), ''), [[created]] FROM {{leafen_organization_audit_events}}
		WHERE [[action]] = 'organization_settings.member_role' AND json_extract([[metadata_json]], '$.to') = '` + organizationRoleGuest + `'
	`).All(&lines); err != nil {
		return nil, err
	}
	byPerson := map[string][]leavingAudited{}
	for _, line := range lines {
		byPerson[line.UserID] = append(byPerson[line.UserID], line)
	}
	return byPerson, nil
}

// read says how and when they left, from their leaving's job and the audit
// lines about them.
func (left *leftMemberFound) read(lines []leavingAudited) {
	if !left.Leaving {
		return
	}
	// The job is one for all the times they left: it says when by itself only
	// where it was settled as it was made.
	left.leftAt = left.Queued
	left.sure = left.Settled <= left.Queued+leavingAuditSlack
	if left.Actor == left.UserID {
		left.way = workspaceLeftBySelf
	}
	last := leavingAudited{}
	for _, line := range lines {
		here := line.WorkspaceID == left.WorkspaceID || line.WorkspaceID == "" && line.OrganizationID == left.OrganizationID
		if here && line.At <= left.Settled+leavingAuditSlack && line.At >= last.At {
			last = line
		}
	}
	switch {
	case last.At == 0:
		return
	case last.Action == "workspace_member.leave":
		left.way = workspaceLeftBySelf
	case last.WorkspaceID != "":
		left.way = workspaceLeftRemoved
	default:
		left.way = workspaceLeftDemoted
	}
	left.leftAt, left.sure = last.At, true
}

// closeWhatLeftPeopleHeld is the update's step.
func closeWhatLeftPeopleHeld(app core.App) error {
	found, err := leftMembersHoldingRuleShares(app)
	if err != nil || len(found) == 0 {
		return err
	}
	audited, err := leavingsAudited(app)
	if err != nil {
		return err
	}
	// A hundred thousand shares touch far more pages than a connection's cache
	// holds, each read and written again and again: nothing else runs yet, so
	// the step takes a wider one for its while.
	limit, _ := serverMemoryLimit()
	if err := leftPeopleStep(app, fmt.Sprintf(`PRAGMA cache_size = -%d`, max(min(limit/8, 256<<20)>>10, sqlitePageCacheKiB()))); err != nil {
		return err
	}
	defer func() { _ = leftPeopleStep(app, fmt.Sprintf(`PRAGMA cache_size = -%d`, sqlitePageCacheKiB())) }()
	now := time.Now().UTC().UnixMilli()
	workspaces := map[string][]leftMemberFound{}
	for _, left := range found {
		left.read(audited[left.UserID])
		workspaces[left.WorkspaceID] = append(workspaces[left.WorkspaceID], left)
	}
	for _, workspaceID := range slices.Sorted(maps.Keys(workspaces)) {
		if err := leftPeopleStep(app, `SAVEPOINT leafen_left_people`); err != nil {
			return err
		}
		err := closeWhatLeftPeopleHeldIn(app, workspaceID, workspaces[workspaceID], now)
		if storageFailure(err) {
			return err
		}
		if err != nil {
			// What couldn't be counted closes nothing: its owner chooses.
			app.Logger().Warn("people who left: what page rules open to them couldn't be counted, so nothing of it closed", "workspaceId", workspaceID, "error", err)
			if err := leftPeopleStep(app, `ROLLBACK TO leafen_left_people`); err != nil {
				return err
			}
			for _, left := range workspaces[workspaceID] {
				left.way, left.leftAt = "", 0
				if err := keepLeftMemberFound(app, left, workspaceLeftAsksOpen); err != nil {
					return err
				}
			}
		}
		if err := leftPeopleStep(app, `RELEASE leafen_left_people`); err != nil {
			return err
		}
	}
	return nil
}

func leftPeopleStep(app core.App, statement string) error {
	_, err := app.DB().NewQuery(statement).Execute()
	return err
}

func closeWhatLeftPeopleHeldIn(app core.App, workspaceID string, people []leftMemberFound, now int64) error {
	closes, asked := map[string]leftMemberFound{}, []leftMemberFound{}
	for _, left := range people {
		since, err := sharedByHandSince(app, workspaceID, left)
		if err != nil {
			return err
		}
		if since && !left.Leaving {
			// Nothing says they were ever a member.
			continue
		}
		if since && !left.sure {
			// Their leaving was settled by then, whenever it was.
			left.leftAt, left.sure = left.Settled, true
		}
		shares, err := loadPageRuleShares(app, workspaceID, []string{left.UserID})
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(shares, func(share pageRuleShare) bool { return !left.sure || share.CreatedAt <= left.leftAt }) {
			// Named by whoever has worked there since.
			continue
		}
		if !since && left.sure && (left.way == workspaceLeftRemoved || left.way == workspaceLeftBySelf) {
			closes[left.UserID] = left
			continue
		}
		if !left.sure {
			left.leftAt = 0
		}
		asked = append(asked, left)
	}
	for _, left := range asked {
		if err := keepLeftMemberFound(app, left, workspaceLeftAsksOpen); err != nil {
			return err
		}
	}
	if len(closes) == 0 {
		return nil
	}
	times := make(map[string]int64, len(closes))
	for id, left := range closes {
		times[id] = left.leftAt
	}
	rows, err := pageRuleRowsToClose(app, workspaceID, times)
	if err != nil {
		return err
	}
	// The rows come last: each statement after them, however small, would walk
	// all the savepoint keeps of the pages they touched.
	for _, id := range slices.Sorted(maps.Keys(closes)) {
		left := closes[id]
		if err := keepLeftMemberFound(app, left, workspaceLeftAsksClosed); err != nil {
			return err
		}
		if err := auditLeftPersonPages(app, left.OrganizationID, workspaceID, leafenSystemAuthorID, leftPersonPagesClosedAction, id, rows.open[id]); err != nil {
			return err
		}
	}
	if err := keepPageRuleClosings(app, workspaceID, rows.closings, now); err != nil {
		return err
	}
	if err := deleteManyPageRuleShares(app, rows.gone); err != nil {
		return err
	}
	app.Logger().Info("people who left: what page rules had open to them closed",
		"workspaceId", workspaceID, "people", len(closes), "pages", len(rows.gone), "took", time.Since(time.UnixMilli(now)).Round(time.Millisecond).String())
	return nil
}

// sharedByHandSince says whether someone has a page of the workspace shared
// with them by hand that isn't from before they left; one who never was a
// member, by what is known, whether they have any.
func sharedByHandSince(app core.App, workspaceID string, left leftMemberFound) (bool, error) {
	after, shared := int64(-1), false
	if left.sure {
		after = left.leftAt
	} else if left.Leaving {
		after = left.Settled
	}
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_page_permissions}}
		WHERE +[[workspace_id]] = {:workspaceId} AND [[rule_id]] = '' AND [[created_at]] > {:after} AND ` + pageShareNamesAccountSQL("userId") + `)`).
		Bind(dbx.Params{"workspaceId": workspaceID, "after": after, "userId": left.UserID}).Row(&shared)
	return shared, err
}

func keepLeftMemberFound(app core.App, left leftMemberFound, asks string) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_left_members}} ([[workspace_id]], [[user_id]], [[left_at]], [[way]], [[asks]])
		VALUES ({:workspaceId}, {:userId}, {:leftAt}, {:way}, {:asks})
		ON CONFLICT ([[workspace_id]], [[user_id]]) DO UPDATE SET [[left_at]] = excluded.[[left_at]], [[way]] = excluded.[[way]], [[asks]] = excluded.[[asks]]
	`).Bind(dbx.Params{
		"workspaceId": left.WorkspaceID, "userId": left.UserID, "leftAt": left.leftAt, "way": left.way, "asks": asks,
	}).Execute()
	return err
}

// deleteManyPageRuleShares deletes a workspace's shares with what follows
// each of them left to the last. Six triggers follow every share that goes,
// all but one saying of the workspace what one share says as well as a
// hundred thousand: they stand aside for all but the last, made again from
// their own SQL, and the one that marks each row changed for a copy of the
// server is answered at once.
func deleteManyPageRuleShares(app core.App, ids []string) error {
	if len(ids) < pageRuleRowsAtOnce {
		return deletePageRuleShares(app, ids)
	}
	triggers := []struct {
		Name string `db:"name"`
		SQL  string `db:"sql"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[name]], [[sql]] FROM [[sqlite_master]]
		WHERE [[type]] = 'trigger' AND [[tbl_name]] = 'leafen_page_permissions' AND upper([[sql]]) LIKE '%AFTER DELETE ON%' ORDER BY [[name]]`).
		All(&triggers); err != nil {
		return err
	}
	for part := range slices.Chunk(ids, pageRuleRowsAtOnce) {
		encoded, err := json.Marshal(part)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_instance_product_export_source_revisions}} SET [[changed]] = 1
			WHERE [[table_name]] = 'leafen_page_permissions' AND [[row_id]] IN (
				SELECT [[rowid]] FROM {{leafen_page_permissions}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})))`).
			Bind(dbx.Params{"ids": string(encoded)}).Execute(); err != nil {
			return err
		}
	}
	for _, trigger := range triggers {
		if err := leftPeopleStep(app, `DROP TRIGGER [[`+trigger.Name+`]]`); err != nil {
			return err
		}
	}
	if err := deletePageRuleShares(app, ids[1:]); err != nil {
		return err
	}
	for _, trigger := range triggers {
		if err := leftPeopleStep(app, trigger.SQL); err != nil {
			return err
		}
	}
	return deletePageRuleShares(app, ids[:1])
}
