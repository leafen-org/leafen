package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A notice says the line it is about as it stands now (noticeLinesNow), and
// an inbox open meanwhile follows the line: whose notices a change of the
// line or the comment touches has their open screens read again, as a new
// notice does. A mention's notice comes while its line is still being
// written, and an open inbox kept the words as they were at that moment —
// the start of a page's name looked for, say — until it was opened again.

// followedLine is a line's words now, and its mentions as a notice of one on
// it keeps them: Kept a mention's (sourceLineSpans), Whole a reminder's
// (reminderPreviewSpans).
type followedLine struct {
	Preview string `json:"preview"`
	Kept    string `json:"kept"`
	Whole   string `json:"whole"`
}

// followNoticeLines keeps the notices of a page's lines that mention someone
// or remind at those lines' words now, by which a change is told from a
// reading that found none, and has the people they are for read them again.
// The words go with the mentions in them: a page named on the line since is
// closed to some of those people, and a push, a mail or a desktop notice
// still to be sent says the words kept, a closed page's name among them where
// nothing says it is a mention. Their place, their read state and what was
// sent of them stay.
func followNoticeLines(
	ctx context.Context, app core.App, pageID, workspaceID string,
	mentions map[string]blockPersonMentions, reminders map[string]projectedReminder,
) error {
	lines := make(map[string]followedLine, len(mentions)+len(reminders))
	follow := func(blockID, preview string, line []graphTextSpan) {
		lines[blockID] = followedLine{Preview: preview, Kept: keptLineSpans("block", line), Whole: encodeNotificationLineSpans(line)}
	}
	for _, reminder := range reminders {
		follow(reminder.BlockID, reminder.Preview, reminder.Line)
	}
	for blockID, block := range mentions {
		follow(blockID, block.Preview, block.Line)
	}
	if len(lines) == 0 {
		return nil
	}
	encoded, err := json.Marshal(lines)
	if err != nil {
		return err
	}
	spans := "CASE {{leafen_notifications}}.[[kind]] WHEN 'reminder' THEN json_extract([[line]].[[value]], '$.whole') ELSE json_extract([[line]].[[value]], '$.kept') END"
	people := []string{}
	if err := app.DB().NewQuery(`
		UPDATE {{leafen_notifications}} SET [[preview]] = json_extract([[line]].[[value]], '$.preview'), [[preview_spans]] = ` + spans + `
		FROM json_each({:lines}) AS [[line]]
		WHERE {{leafen_notifications}}.[[page_id]] = {:pageId} AND {{leafen_notifications}}.[[block_id]] = [[line]].[[key]]
			AND {{leafen_notifications}}.[[kind]] IN ('mention','reminder') AND {{leafen_notifications}}.[[comment_id]] = ''
			AND ({{leafen_notifications}}.[[preview]] != json_extract([[line]].[[value]], '$.preview')
				OR {{leafen_notifications}}.[[preview_spans]] != ` + spans + `)
		RETURNING [[user_id]]
	`).WithContext(ctx).Bind(dbx.Params{"lines": string(encoded), "pageId": pageID}).Column(&people); err != nil {
		return err
	}
	noteInboxesOf(app, workspaceID, people)
	return nil
}

// followCommentWords keeps a comment's notices, and one still on its way, at
// what the comment says once edited, as a mention's keep to their line; whose
// they are read them again with the rest of the discussion's
// (noteCommentNotices).
func followCommentWords(app core.App, comment storedComment) error {
	projection, err := commentNotificationBodyProjection(json.RawMessage(comment.BodyJSON))
	if err != nil {
		return err
	}
	body := struct {
		Rich []graphTextSpan `json:"rich"`
	}{}
	if err := json.Unmarshal([]byte(comment.BodyJSON), &body); err != nil {
		return err
	}
	params := dbx.Params{"preview": projection.Preview, "id": comment.ID, "pageId": comment.PageID, "spans": keptLineSpans("comment", body.Rich)}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_notifications}} SET [[preview]] = {:preview}, [[preview_spans]] = {:spans}
		WHERE [[page_id]] = {:pageId} AND [[comment_id]] = {:id} AND [[kind]] IN ('comment','mention')
	`).Bind(params).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_notification_events}} SET [[preview]] = {:preview}
		WHERE [[source_kind]] = 'comment' AND [[source_id]] = {:id} AND [[status]] = 'pending'
	`).Bind(params).Execute()
	return err
}

// noteCommentNotices has whoever has a notice of a comment's discussion read
// it again, as the comment is edited, resolved, opened again or deleted.
func noteCommentNotices(app core.App, comment storedComment) error {
	people := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[notification]].[[user_id]] FROM {{leafen_notifications}} [[notification]]
		WHERE [[notification]].[[page_id]] = {:pageId} AND [[notification]].[[archived_at]] = 0 AND [[notification]].[[personal]] = 1
			AND [[notification]].[[comment_id]] IN (
				SELECT [[id]] FROM {{leafen_comments}} WHERE [[id]] IN ({:id}, {:root})
				UNION ALL
				SELECT [[id]] FROM {{leafen_comments}} WHERE [[workspace_id]] = {:workspaceId}
					AND [[target_kind]] = {:targetKind} AND [[target_id]] = {:targetId} AND [[parent_id]] = {:root}
			)
	`).Bind(dbx.Params{
		"pageId": comment.PageID, "id": comment.ID, "root": firstNonempty(comment.ParentID, comment.ID),
		"workspaceId": comment.WorkspaceID, "targetKind": comment.TargetKind, "targetId": comment.TargetID,
	}).Column(&people); err != nil {
		return err
	}
	noteInboxesOf(app, comment.WorkspaceID, people)
	return nil
}

// noteInboxesOf has these people's open inboxes in a workspace read again.
func noteInboxesOf(app core.App, workspaceID string, people []string) {
	inboxes := make(map[[2]string]struct{}, len(people))
	for _, userID := range people {
		inboxes[[2]string{workspaceID, userID}] = struct{}{}
	}
	noteWorkspaceNotices(app, inboxes)
}
