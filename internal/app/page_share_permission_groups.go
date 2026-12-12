package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// One person's changes to several shares of a page made close together are
// one line in their own updates: "본인 〈page〉의 권한을 업데이트했습니다."
// with each share's person and roles under it, in the order they were first
// changed. A change joins the line while the
// line's last change is within pagePermissionNoticeMerge. Each share keeps a
// notice of its own, so its own later changes join it and a role put back
// takes it away as before (mergePagePermissionNotice); the line's first
// notice leads it, the others name it in their block_id — no block is ever
// one of these notices' — and the feed lists the lead with the rest under it
// (readWorkspacePermissionGroupMembers).

// pagePermissionGroupLead is the lead notice of the line in whoever changed
// a page's shares' own updates that a change made now joins: its last change
// within pagePermissionNoticeMerge. "" for none.
func pagePermissionGroupLead(app core.App, workspaceID, pageID, actorID string, now time.Time) (string, error) {
	var lead string
	err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_notifications}}
		WHERE [[workspace_id]]={:workspace} AND [[user_id]]={:actor} AND [[actor_id]]={:actor}
			AND [[page_id]]={:page} AND [[kind]]='system' AND [[archived_at]]=0 AND [[block_id]]=''
			AND [[occurred_at]]>={:since} AND [[activity_key]] NOT LIKE '%:` + pagePermissionRestricted + `:%'
			AND [[activity_key]] NOT LIKE '%:` + pagePermissionRestored + `'
		ORDER BY [[occurred_at]] DESC LIMIT 1`).Bind(dbx.Params{
		"workspace": workspaceID, "actor": actorID, "page": pagePermissionNoticePrefix + pageID,
		"since": now.Add(-pagePermissionNoticeMerge).UnixMilli(),
	}).Row(&lead)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return lead, err
}

// A line's notices are all of one page, so they are found by the page's
// key and the lead (pagePermissionNoticePrefix and the page's id): a lead
// matched alone, across every notice's pages, read the whole notice table
// at each change of a share.

// touchPagePermissionGroup brings the line holding a notice of the page up
// to time at, unread: every notice of it, so the line's last change is each
// one's.
func touchPagePermissionGroup(app core.App, noticeID, lead, pageID string, at int64) error {
	if lead == "" {
		lead = noticeID
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_notifications}} SET [[occurred_at]]={:at}, [[read_at]]=0, [[updated_at]]={:at}
		WHERE [[page_id]]={:page} AND ([[id]]={:lead} OR [[block_id]]={:lead})`).
		Bind(dbx.Params{"lead": lead, "at": at, "page": pagePermissionNoticePrefix + pageID}).Execute()
	return err
}

// leavePagePermissionGroup takes a notice of the page going away out of its
// line: one that leads others hands the line to the first of them.
func leavePagePermissionGroup(app core.App, noticeID, pageID string) error {
	params := dbx.Params{"lead": noticeID, "page": pagePermissionNoticePrefix + pageID}
	members := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_notifications}}
		WHERE [[page_id]]={:page} AND [[block_id]]={:lead}
		ORDER BY [[created_at]], [[id]]`).Bind(params).Column(&members); err != nil || len(members) == 0 {
		return err
	}
	params["next"] = members[0]
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_notifications}} SET [[block_id]]=CASE WHEN [[id]]={:next} THEN '' ELSE {:next} END
		WHERE [[page_id]]={:page} AND [[block_id]]={:lead}`).Bind(params).Execute()
	return err
}

// readWorkspacePermissionGroupMembers reads the notices under the lines a
// feed turn shows, by their lead, each line's in the order first written.
func readWorkspacePermissionGroupMembers(app core.App, leads []storedWorkspacePermissionNotice) (map[string][]storedWorkspacePermissionNotice, error) {
	members := map[string][]storedWorkspacePermissionNotice{}
	if len(leads) == 0 {
		return members, nil
	}
	ids, pages := make([]string, 0, len(leads)), make([]string, 0, len(leads))
	for _, lead := range leads {
		ids, pages = append(ids, lead.ID), append(pages, lead.PageID)
	}
	params, placeholders := pageDuplicationIDParams("lead", ids)
	pageParams, pagePlaceholders := pageDuplicationIDParams("page", pages)
	for key, value := range pageParams {
		params[key] = value
	}
	rows := []storedWorkspacePermissionNotice{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[activity_key]],[[page_id]],[[actor_id]],[[title]],[[occurred_at]],[[created_at]],[[block_id]]
		FROM {{leafen_notifications}}
		WHERE [[page_id]] IN (` + joinSQL(pagePlaceholders) + `) AND [[block_id]] IN (` + joinSQL(placeholders) + `)
		ORDER BY [[created_at]], [[id]]`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		members[row.Lead] = append(members[row.Lead], row)
	}
	return members, nil
}
