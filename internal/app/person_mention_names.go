package app

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/reearth/ygo/crdt"
)

// A person mention reads "@" and the person's name now, which follows the
// person's renames (2026-10-20): wherever the
// server writes a page's text out — a public page, an agent's read, the
// search index, an export. The name it was written with stands for a person
// who isn't the workspace's anymore or has no name.

const personMentionNamesBatch = 100

// personMentionNames are the names of those of userIDs who are the
// workspace's owner, members or guests — anyone of its people as its API
// reads them (notionPersonInWorkspaceSQL), someone a page there is shared with
// among them, a former guest by the name they had then — or the bots of its connections and personal access tokens
// (notion_people_value_bots.go), by ID: a bot by its connection's or token's
// name now ("@" and the integration's name in an export). An ID a mention
// kept as a
// person's public ID names them by it (personMentionUserID).
func personMentionNames(app core.App, workspaceID string, userIDs []string) (map[string]string, error) {
	names := map[string]string{}
	seen := map[string]bool{}
	unique := []string{}
	// The IDs mentions keep by each person's own, where they differ.
	kept := map[string][]string{}
	for _, id := range userIDs {
		if id = strings.TrimSpace(id); id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if own := personMentionUserID(id); own != id {
			kept[own] = append(kept[own], id)
			if seen[own] {
				continue
			}
			seen[own], id = true, own
		}
		unique = append(unique, id)
	}
	for start := 0; start < len(unique); start += personMentionNamesBatch {
		chunk := unique[start:min(start+personMentionNamesBatch, len(unique))]
		params := dbx.Params{"workspaceId": workspaceID}
		placeholders := make([]string, 0, len(chunk))
		for index, id := range chunk {
			key := fmt.Sprintf("user%d", index)
			params[key] = id
			placeholders = append(placeholders, "{:"+key+"}")
		}
		rows := []struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[user]].[[id]], COALESCE([[former]].[[name]], [[user]].[[name]]) AS [[name]] FROM {{users}} [[user]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = {:workspaceId}
			` + formerPersonJoinSQL + `
			WHERE [[user]].[[id]] IN (` + strings.Join(placeholders, ", ") + `)
				AND ([[user]].[[id]] = [[workspace]].[[workspace_owner]] OR EXISTS (
					SELECT 1 FROM {{leafen_workspace_memberships}} [[membership]]
					WHERE [[membership]].[[workspace_id]] = [[workspace]].[[id]] AND [[membership]].[[user_id]] = [[user]].[[id]]
				) OR ` + notionPersonInWorkspaceSQL + `)
		`).Bind(params).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			if name := strings.TrimSpace(row.Name); name != "" {
				names[row.ID] = name
				for _, id := range kept[row.ID] {
					names[id] = name
				}
			}
		}
	}
	bots, err := loadPeopleValueBots(app, workspaceID, unique)
	if err != nil {
		return nil, err
	}
	for id, bot := range bots {
		if name := strings.TrimSpace(bot.Name); name != "" {
			names[id] = name
		}
	}
	return names, nil
}

// personMentionText is a person mention's text now.
func personMentionText(names map[string]string, userID, written string) string {
	if name := names[strings.TrimSpace(userID)]; name != "" {
		return "@" + name
	}
	return written
}

// Search's words are a page's words without its page and database mentions:
// no page is found by the title of a page or database it
// mentions, nor shows that title in a result's line or highlights, whoever
// searches — the mentioned page's reader as well ("Ref line end" for "Ref
// line @page end"). A mention keeps its target's title as
// written, which would name to every reader of the page a page they may not
// read (mcp_reader_mentions.go).

// searchMentionHasNoWords reports a page or database mention, whose words
// search leaves out.
func searchMentionHasNoWords(mention string) bool {
	return mention == "page" || mention == "database"
}

// searchMentionCloser says how what a page or database mention names stands
// to a reader (mention "page" or "database", and its target's ID), or, for a
// sub-page's line of its page, the sub-page (mention "page"): open to them,
// closed, or missing (mcp_reader_mentions.go).
type searchMentionCloser func(mention, targetID string) mentionReach

// searchMentionWords are a page or database mention's words for a reader
// through an API or MCP: "Untitled" for a target they can't open
// (unnamedMentionWords).
func searchMentionWords(closed searchMentionCloser, span graphTextSpan) string {
	if reach := spanMentionReach(closed, span); reach != mentionOpens {
		return unnamedMentionWords(reach, false)
	}
	return cmp.Or(mentionNameNow(closed, span.Mention, span.PageID, span.DatabaseID, span.Text, false), span.Text)
}

// spansAsRead is spans' words as a reader reads them, and whether a mention
// among them was closed to it.
func spansAsRead(closed searchMentionCloser, spans []graphTextSpan) (string, bool) {
	hid := false
	var words strings.Builder
	for _, span := range spans {
		read := searchMentionWords(closed, span)
		hid = hid || read != span.Text
		words.WriteString(read)
	}
	return words.String(), hid
}

// searchMentionClosed reports a page or database mention its reader can't
// open: closed to them, or missing.
func searchMentionClosed(closed searchMentionCloser, mention, pageID, databaseID string) bool {
	return !searchMentionReach(closed, mention, pageID, databaseID, "").opens()
}

// searchMentionReach is how what a page or database mention names stands to
// a reader; any other mention opens. One of a block (blockID, "" for none)
// that opens stands by the block's words (mention_names_inside.go).
func searchMentionReach(closed searchMentionCloser, mention, pageID, databaseID, blockID string) mentionReach {
	switch {
	case closed == nil:
		return mentionOpens
	case mention == "page" && pageID != "":
		reach := closed(mention, pageID)
		// One of a comment keeps its page's title (comment_page_links.go).
		if _, comment := mentionedCommentID(blockID); blockID != "" && !comment && reach.opens() {
			return closed(blockWordsMention, pageID+"#"+blockID)
		}
		return reach
	case mention == "database" && databaseID != "":
		return closed(mention, databaseID)
	}
	return mentionOpens
}

// spanMentionReach is searchMentionReach of a span's mention.
func spanMentionReach(closed searchMentionCloser, span graphTextSpan) mentionReach {
	return searchMentionReach(closed, span.Mention, span.PageID, span.DatabaseID, span.BlockID)
}

// attributesMentionReach is searchMentionReach of the mention a run of a text
// is formatted as.
func attributesMentionReach(closed searchMentionCloser, attributes map[string]any) mentionReach {
	mention, pageID, databaseID := textAttributesMention(attributes)
	return searchMentionReach(closed, mention, pageID, databaseID, mapString(attributes, "blockId"))
}

// searchTextReader reads a block's text as search keeps it: as it stands, a
// person mention with the person's name now, a page or database mention
// without its words, a custom emoji the workspace never had without its
// ":?:" ("w284 lineprobe ", that emoji and " omega" read as one with no
// emoji).
func searchTextReader(app core.App, workspaceID string) func(*crdt.YText) string {
	return searchTextReaderSaying(app, workspaceID, nil)
}

// searchTextReaderSaying is searchTextReader with each date mention said by
// date, as its words where it says nothing; nil keeps their words.
func searchTextReaderSaying(app core.App, workspaceID string, date func(graphTextSpan) string) func(*crdt.YText) string {
	names := map[string]string{}
	return func(text *crdt.YText) string {
		deltas := textDeltaAsItStands(text.ToDelta(), false)
		missing := []string{}
		for _, delta := range deltas {
			if userID := personMentionDeltaUser(delta); userID != "" {
				if _, known := names[userID]; !known {
					missing = append(missing, userID)
				}
			}
		}
		if len(missing) > 0 {
			found, err := personMentionNames(app, workspaceID, missing)
			for _, userID := range missing {
				if err == nil {
					names[userID] = found[userID]
				}
			}
		}
		var result strings.Builder
		for _, delta := range deltas {
			content, ok := delta.Insert.(string)
			if !ok {
				continue
			}
			if mention, _ := delta.Attributes["mention"].(string); searchMentionHasNoWords(mention) {
				continue
			}
			if customEmojiDeltaNeverHad(delta, content) {
				continue
			}
			if userID := personMentionDeltaUser(delta); userID != "" {
				content = personMentionText(names, userID, content)
			}
			if mention, _ := delta.Attributes["mention"].(string); mention == "date" && date != nil {
				if spans := graphTextSpansFromDelta([]crdt.Delta{delta}); len(spans) == 1 && date(spans[0]) != "" {
					content = date(spans[0])
				}
			}
			result.WriteString(content)
		}
		return result.String()
	}
}

// searchSpansText is spans' words as search keeps them, a person mention
// with the person's name now, a page or database mention without its words,
// a custom emoji the workspace never had without its ":?:", a date mention in
// full in English (workspace_search_date_words.go);
// and shown, the words as a database page's title shows them in a result, a
// page or database mention's as written, or "Untitled" for one closed to the
// reader (closed; nil for the index). names keeps the names read.
func searchSpansText(
	app core.App, workspaceID string, spans []graphTextSpan, names map[string]string, closed searchMentionCloser,
) (searched, shown string) {
	missing := []string{}
	for _, span := range spans {
		if _, known := names[span.UserID]; span.Mention == "person" && span.UserID != "" && !known {
			missing = append(missing, span.UserID)
		}
	}
	if len(missing) > 0 {
		// dropped read: names only; unread, the people go as kept
		if found, err := personMentionNames(app, workspaceID, missing); err == nil {
			for _, userID := range missing {
				names[userID] = found[userID]
			}
		}
	}
	var words, read strings.Builder
	for _, span := range spans {
		text := span.Text
		if span.Mention == "person" {
			text = personMentionText(names, span.UserID, text)
		}
		said := span
		said.Text = text
		read.WriteString(searchMentionWords(closed, said))
		if !searchMentionHasNoWords(span.Mention) && !customEmojiSpanNeverHad(span) {
			words.WriteString(searchDateMentionSpanWords(span, text))
		}
	}
	return words.String(), read.String()
}

// customEmojiDeltaNeverHad reports text of a custom emoji mention of one the
// workspace never had (customEmojiSpanNeverHad).
func customEmojiDeltaNeverHad(delta crdt.Delta, content string) bool {
	if mention, _ := delta.Attributes["mention"].(string); mention != "custom_emoji" {
		return false
	}
	id, _ := delta.Attributes["customEmojiId"].(string)
	return customEmojiSpanNeverHad(graphTextSpan{Text: content, Mention: "custom_emoji", CustomEmojiID: id})
}

func personMentionDeltaUser(delta crdt.Delta) string {
	if mention, _ := delta.Attributes["mention"].(string); mention != "person" {
		return ""
	}
	userID, _ := delta.Attributes["userId"].(string)
	return strings.TrimSpace(userID)
}

// registerPersonRenameHooks makes every change of a person's name one
// rename, once it is saved, whatever made it: their settings, the
// organization's managed users or SCIM, an administrator, the account's
// deletion (personRenamed).
func registerPersonRenameHooks(app core.App) {
	app.OnRecordAfterUpdateSuccess("users").Bind(&hook.Handler[*core.RecordEvent]{
		Id: "leafen-person-rename",
		Func: func(event *core.RecordEvent) error {
			if formerName := event.Record.Original().GetString("name"); formerName != event.Record.GetString("name") {
				personRenamed(event.App, event.Record, formerName)
			}
			return event.Next()
		},
	})
}

// personRenamed follows a person's rename from formerName: People's
// automations hear of it (admitPeopleRenamedSoon) — a deleted account's
// keeps the one it had — and the search index reads again what mentions
// them, and the pages whose words hold the name they had.
func personRenamed(app core.App, user *core.Record, formerName string) {
	if user.Email() != deletedAccountEmail(user.Id) {
		admitPeopleRenamedSoon(app, user.Id)
	}
	refreshPersonMentionsSoon(app, user.Id, formerName)
}

// refreshPersonMentionsSoon has the search index read again what mentions a
// person who was renamed from formerName, in the workspaces they are in
// (refreshPersonMentions).
func refreshPersonMentionsSoon(app core.App, userID, formerName string) {
	input := afterworkInput(userID, formerName)
	productAfterworkOf(app).run(afterworkPersonMentionNames, input, func(ctx context.Context) error {
		err := refreshPersonMentions(ctx, app, userID, formerName, "")
		if err != nil && ctx.Err() == nil {
			app.Logger().Warn("leafen search keeps a renamed person's old name for now", "user", userID, "error", err)
		}
		return err
	})
}

// refreshBotMentionsSoon is the same for a bot of a workspace's connection
// renamed from formerName, whose mentions are that workspace's.
func refreshBotMentionsSoon(app core.App, workspaceID, botID, formerName string) {
	input := afterworkInput(workspaceID, botID, formerName)
	productAfterworkOf(app).run(afterworkBotMentionNames, input, func(ctx context.Context) error {
		err := refreshPersonMentions(ctx, app, botID, formerName, workspaceID)
		if err != nil && ctx.Err() == nil {
			app.Logger().Warn("leafen search keeps a renamed connection's old name for now", "bot", botID, "error", err)
		}
		return err
	})
}

// refreshPersonMentions queues for the search index the pages' blocks, database
// pages' bodies among them, that mention a renamed person; the database items
// whose text cells mention them; and the pages whose indexed words still hold
// their mention by the name they had, "@" and formerName, in workspaceID or,
// with none, every workspace they are in. The last finds the mentions the
// first doesn't keep: a bot's, and one of someone who couldn't open the page
// when it was written (projectPagePersonMentions keeps only those it tells).
func refreshPersonMentions(ctx context.Context, app core.App, userID, formerName, workspaceID string) error {
	mentions := []struct {
		PageID  string `db:"page_id"`
		BlockID string `db:"block_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], [[block_id]] FROM {{leafen_page_person_mentions}} WHERE [[user_id]] = {:userId}
		ORDER BY [[page_id]], [[block_id]]
	`).WithContext(ctx).Bind(dbx.Params{"userId": userID}).All(&mentions); err != nil {
		return err
	}
	blocks := map[string][]string{}
	pages := []string{}
	for _, mention := range mentions {
		if _, seen := blocks[mention.PageID]; !seen {
			pages = append(pages, mention.PageID)
		}
		blocks[mention.PageID] = append(blocks[mention.PageID], mention.BlockID)
	}
	for _, pageID := range pages {
		if err := markSearchBlocksDirtyContext(ctx, app, pageID, blocks[pageID]); err != nil {
			return err
		}
	}
	// A database item whose text cells mention them is read again.
	rows := []struct {
		WorkspaceID string `db:"workspace_id"`
		RowID       string `db:"page_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[entry]].[[workspace_id]], [[mention]].[[page_id]]
		FROM {{leafen_search_cell_person_mentions}} [[mention]]
		JOIN {{leafen_search_pages}} [[entry]] ON [[entry]].[[page_id]] = [[mention]].[[page_id]]
		WHERE [[mention]].[[user_id]] = {:userId} ORDER BY [[entry]].[[workspace_id]], [[mention]].[[page_id]]
	`).WithContext(ctx).Bind(dbx.Params{"userId": userID}).All(&rows); err != nil {
		return err
	}
	byWorkspace := map[string][]string{}
	workspaces := []string{}
	for _, row := range rows {
		if _, seen := byWorkspace[row.WorkspaceID]; !seen {
			workspaces = append(workspaces, row.WorkspaceID)
		}
		byWorkspace[row.WorkspaceID] = append(byWorkspace[row.WorkspaceID], row.RowID)
	}
	for _, workspaceID := range workspaces {
		if err := markDatabaseRowsSearchDirty(ctx, app, workspaceID, byWorkspace[workspaceID]); err != nil {
			return err
		}
	}
	return refreshFormerMentionWords(ctx, app, userID, formerName, workspaceID)
}

// refreshFormerMentionWords queues the pages whose indexed title or words hold
// "@" and formerName, as a mention by that name was indexed.
func refreshFormerMentionWords(ctx context.Context, app core.App, userID, formerName, workspaceID string) error {
	formerName = strings.TrimSpace(formerName)
	if formerName == "" {
		return nil
	}
	scope := `SELECT {:workspaceId} WHERE {:workspaceId} != ''`
	if workspaceID == "" {
		scope = `SELECT [[workspace_id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] = {:userId}
			UNION SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] = {:userId}`
	}
	found := []struct {
		PageID      string `db:"page_id"`
		WorkspaceID string `db:"workspace_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], [[workspace_id]] FROM {{leafen_search_chunks}}
		WHERE [[workspace_id]] IN (` + scope + `) AND instr([[body]], {:words}) > 0
		UNION SELECT [[page_id]], [[workspace_id]] FROM {{leafen_search_pages}}
		WHERE [[workspace_id]] IN (` + scope + `) AND (instr([[title]], {:words}) > 0 OR instr([[title_folded]], {:folded}) > 0 OR instr([[body]], {:words}) > 0)
		ORDER BY 1
	`).WithContext(ctx).Bind(dbx.Params{
		"userId": userID, "workspaceId": workspaceID, "words": "@" + formerName, "folded": foldSearchText("@" + formerName),
	}).All(&found); err != nil {
		return err
	}
	targets := make([]searchDirtyTarget, 0, len(found))
	for _, page := range found {
		targets = append(targets, searchDirtyTarget{PageID: page.PageID, WorkspaceID: page.WorkspaceID})
	}
	for start := 0; start < len(targets); start += personMentionNamesBatch {
		if err := markSearchDirtyTargets(ctx, app, targets[start:min(start+personMentionNamesBatch, len(targets))]); err != nil {
			return err
		}
	}
	return nil
}
