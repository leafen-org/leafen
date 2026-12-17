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
// (readWorkspacePermissionGroupMembers). The lead's time is the line's last
// change; each of the others keeps its own change's time.

// pagePermissionLine is a line in whoever changed a page's shares' own
// updates: its lead notice and when the line began, the lead's first writing
// — every notice under it was written since. The zero value is none.
type pagePermissionLine struct {
	Lead  string `db:"id"`
	Begun int64  `db:"created_at"`
}

// pagePermissionGroupLead is the line in whoever changed a page's shares'
// own updates that a change made now joins: its last change within
// pagePermissionNoticeMerge. The zero value for none.
func pagePermissionGroupLead(app core.App, workspaceID, pageID, actorID string, now time.Time) (pagePermissionLine, error) {
	var line pagePermissionLine
	err := app.DB().NewQuery(`
		SELECT [[id]],[[created_at]] FROM {{leafen_notifications}}
		WHERE [[workspace_id]]={:workspace} AND [[user_id]]={:actor} AND [[actor_id]]={:actor}
			AND [[page_id]]={:page} AND [[kind]]='system' AND [[archived_at]]=0 AND [[block_id]]=''
			AND [[occurred_at]]>={:since} AND [[activity_key]] NOT LIKE '%:` + pagePermissionRestricted + `:%'
			AND [[activity_key]] NOT LIKE '%:` + pagePermissionRestored + `'
		ORDER BY [[occurred_at]] DESC LIMIT 1`).Bind(dbx.Params{
		"workspace": workspaceID, "actor": actorID, "page": pagePermissionNoticePrefix + pageID,
		"since": now.Add(-pagePermissionNoticeMerge).UnixMilli(),
	}).One(&line)
	if errors.Is(err, sql.ErrNoRows) {
		return pagePermissionLine{}, nil
	}
	return line, err
}

// A line's notices are all of one page, so they are found by the page's
// key and the lead (pagePermissionNoticePrefix and the page's id): a lead
// matched alone, across every notice's pages, read the whole notice table
// at each change of a share.

// touchPagePermissionGroup brings the line its lead leads up to time at,
// unread: the lead alone, whose time the feed lists the line by and a change
// joins it by (pagePermissionGroupLead). Every notice of the line brought up
// with it made each change of a page's shares made one after another rewrite
// the whole line (2026-12-15: 2,400 shares made in a row spent 8.5% of the
// server's time there).
func touchPagePermissionGroup(app core.App, lead string, at int64) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_notifications}} SET [[occurred_at]]={:at}, [[read_at]]=0, [[updated_at]]={:at}
		WHERE [[id]]={:lead}`).Bind(dbx.Params{"lead": lead, "at": at}).Execute()
	return err
}

// leavePagePermissionGroup takes a notice of the page going away out of its
// line: one that leads others hands the line to the first of them, with the
// line's last change.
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
		UPDATE {{leafen_notifications}} SET [[block_id]]=CASE WHEN [[id]]={:next} THEN '' ELSE {:next} END,
			[[occurred_at]]=CASE WHEN [[id]]={:next} THEN max([[occurred_at]],
				COALESCE((SELECT [[occurred_at]] FROM {{leafen_notifications}} WHERE [[id]]={:lead}), 0)) ELSE [[occurred_at]] END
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
