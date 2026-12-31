package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A notice's comment thread, for an agent (leafen_inbox_item): the
// discussion the comment is in, as notion-get-comments reads it — its
// thread, or for a comment left on the page itself the page's own
// discussion, all its threads (comment_page_discussion.go) — a window of it
// — its newest comments, reaching back to the one the notice is about when
// that is older, as many as the answer holds as get-comments' window does
// (mcpDiscussionWindow.fill) — with how many it leaves out before and after,
// and the discussion's name, which notion-get-comments reads whole.

const mcpInboxThreadWindow = 50

type storedMCPInboxThreadComment struct {
	ID       string `db:"id"`
	AuthorID string `db:"author_id"`
	Author   string `db:"author"`
	Email    string `db:"author_email"`
	Body     string `db:"body_json"`
	Created  string `db:"created_at"`
}

// readMCPInboxThread reads a notice's thread as the agent reads it: a
// mention closed to it "Untitled" (mcp_reader_mentions.go), and each
// comment's time on the person's clock as the notice's own (personClockStamp;
// 2026-11-29: a thread's times came as stored, in UTC to the microsecond,
// beside the notice's at with the person's offset).
// A suggested edit's thread begins with the words its card says, settled or
// not (suggestion_thread_words.go), not an empty comment.
func readMCPInboxThread(app core.App, closed searchMentionCloser, clock *time.Location, language, readerID string, notice mcpInboxNotice, output *leafenMCPInboxItemOutput) error {
	about := storedComment{}
	err := app.DB().NewQuery(`SELECT [[id]], [[workspace_id]], [[target_kind]], [[target_id]], [[block_id]], [[parent_id]],
		[[body_json]], [[notion_discussion_id]], [[created_at]]
		FROM {{leafen_comments}} WHERE [[id]] = {:id} AND [[page_id]] = {:pageId}`).
		Bind(dbx.Params{"id": notice.CommentID, "pageId": notice.PageID}).One(&about)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	root := struct {
		ID          string `db:"id"`
		BlockID     string `db:"block_id"`
		TargetID    string `db:"target_id"`
		WorkspaceID string `db:"workspace_id"`
	}{ID: about.ID}
	if about.ParentID != "" {
		root.ID = about.ParentID
	}
	if err := app.DB().NewQuery(`SELECT [[id]], [[block_id]], [[target_id]], [[workspace_id]] FROM {{leafen_comments}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": root.ID}).One(&root); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	in := `[[comment]].[[page_id]] = {:pageId} AND ([[comment]].[[id]] = {:root} OR [[comment]].[[parent_id]] = {:root})`
	if onPage, err := commentThreadOnPage(app, about); err != nil {
		return err
	} else if onPage {
		in = `[[comment]].[[workspace_id]] = {:workspaceId} AND [[comment]].[[target_kind]] = {:targetKind}
			AND [[comment]].[[target_id]] = {:targetId} AND [[comment]].[[block_id]] = '' AND ` + commentInPageDiscussionSQL("[[comment]]")
	}
	thread := ` FROM {{leafen_comments}} [[comment]] WHERE ` + in
	comments := `SELECT [[comment]].[[id]], [[comment]].[[author_id]], COALESCE(` + accountNameSQL("user") + `, '') AS [[author]],
		COALESCE(` + accountEmailSQL("user") + `, '') AS [[author_email]],
		[[comment]].[[body_json]], [[comment]].[[created_at]]
		FROM {{leafen_comments}} [[comment]] LEFT JOIN {{users}} [[user]] ON [[user]].[[id]] = [[comment]].[[author_id]]
		WHERE ` + in
	params := dbx.Params{
		"pageId": notice.PageID, "root": root.ID, "at": about.CreatedAt, "id": about.ID, "limit": mcpInboxThreadWindow,
		"workspaceId": about.WorkspaceID, "targetKind": about.TargetKind, "targetId": about.TargetID,
	}
	newer := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*)` + thread + `
		AND ([[comment]].[[created_at]] > {:at} OR ([[comment]].[[created_at]] = {:at} AND [[comment]].[[id]] > {:id}))`).
		Bind(params).Row(&newer); err != nil {
		return err
	}
	rows := []storedMCPInboxThreadComment{}
	if newer < mcpInboxThreadWindow {
		// The newest comments hold the one the notice is about.
		if err := app.DB().NewQuery(comments + `
			ORDER BY [[comment]].[[created_at]] DESC, [[comment]].[[id]] DESC LIMIT {:limit}`).Bind(params).All(&rows); err != nil {
			return err
		}
		slices.Reverse(rows)
	} else if err := app.DB().NewQuery(comments + `
		AND ([[comment]].[[created_at]] > {:at} OR ([[comment]].[[created_at]] = {:at} AND [[comment]].[[id]] >= {:id}))
		ORDER BY [[comment]].[[created_at]], [[comment]].[[id]] LIMIT {:limit}`).Bind(params).All(&rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	total, earlier := 0, 0
	if err := app.DB().NewQuery(`SELECT COUNT(*)` + thread).Bind(params).Row(&total); err != nil {
		return err
	}
	params["firstAt"], params["firstId"] = rows[0].Created, rows[0].ID
	if err := app.DB().NewQuery(`SELECT COUNT(*)` + thread + `
		AND ([[comment]].[[created_at]] < {:firstAt} OR ([[comment]].[[created_at]] = {:firstAt} AND [[comment]].[[id]] < {:firstId}))`).
		Bind(params).Row(&earlier); err != nil {
		return err
	}
	noticed := len(rows) - 1
	emailed := readerEmails(app, true, readerID, notice.WorkspaceID, nil)
	suggestions := newSuggestionReader(app, func() searchMentionCloser { return closed }, false)
	for _, row := range rows {
		if row.ID == about.ID {
			noticed = len(output.Thread)
		}
		body, err := decodeNotionCommentProjectionBody(row.Body)
		if err != nil {
			continue
		}
		var text strings.Builder
		for _, span := range body.Rich {
			text.WriteString(searchMentionWords(closed, graphTextSpan{
				Text: span.Text, Mention: span.Mention, PageID: span.PageID, BlockID: span.BlockID, DatabaseID: span.DatabaseID,
			}))
		}
		if row.ID == root.ID && text.Len() == 0 {
			if facts, suggested := suggestions.facts(commentRecord{
				ID: row.ID, PageID: firstNonempty(root.TargetID, notice.PageID), BlockID: root.BlockID, Body: json.RawMessage(row.Body),
			}); suggested {
				text.WriteString(suggestionThreadLine(language, facts))
			}
		}
		if row.Author == "" && row.Email != "" && emailed(row.AuthorID) {
			row.Author = row.Email
		}
		output.Thread = append(output.Thread, leafenMCPInboxThreadComment{From: cmp.Or(row.Author, personWithoutName(row.AuthorID, language)), Text: text.String(), At: personClockRestamp(row.Created, clock)})
	}
	if root.TargetID != "" {
		output.DiscussionID = mcpDiscussionID(app, root.WorkspaceID, root.TargetID, root.BlockID, root.ID)
		output.DiscussionPage = root.TargetID
	}
	from, to, err := mcpInboxThreadFitting(*output, min(noticed, len(output.Thread)-1))
	if err != nil {
		return err
	}
	shown := len(output.Thread)
	output.Thread = output.Thread[from:to]
	output.ThreadEarlier, output.ThreadLater = earlier+from, max(total-earlier-len(rows), 0)+shown-to
	return nil
}

// mcpInboxThreadFitting is the part of a thread read (from, to) the answer
// holds: its newest comments, as many as fit in Notion's answer length
// (mcpNotionAnswerLength) with the rest of the answer, when they reach back
// to the comment the notice is about (noticed); else that comment and those
// after it that fit — at least that one.
func mcpInboxThreadFitting(output leafenMCPInboxItemOutput, noticed int) (int, int, error) {
	thread := output.Thread
	if len(thread) == 0 {
		return 0, 0, nil
	}
	around := output
	around.Thread, around.ThreadEarlier, around.ThreadLater = []leafenMCPInboxThreadComment{}, 999999, 999999
	used, err := mcpAnswerLength(around)
	if err != nil {
		return 0, 0, err
	}
	sizes := make([]int, len(thread))
	for index, comment := range thread {
		if sizes[index], err = mcpAnswerLength(comment); err != nil {
			return 0, 0, err
		}
		sizes[index]++ // the comma before or after it
	}
	from, held := len(thread)-1, used+sizes[len(thread)-1]
	for from > 0 && held+sizes[from-1] <= mcpNotionAnswerLength {
		from--
		held += sizes[from]
	}
	if from <= max(noticed, 0) {
		return from, len(thread), nil
	}
	to, held := noticed+1, used+sizes[noticed]
	for to < len(thread) && held+sizes[to] <= mcpNotionAnswerLength {
		held += sizes[to]
		to++
	}
	return noticed, to, nil
}
