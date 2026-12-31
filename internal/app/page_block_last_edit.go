package app

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// A block's last edit, as the foot of the block menu names it ("〈이름〉 최종
// 편집" and when): the latest change to the blocks'
// structure or text that the page's history holds — its history beginning,
// at first or anew, is no edit — or, when later, the blocks' own last
// change, such as a move, with who made it. Several blocks take the latest.
// Beside it, who made the block (pageBlockFirstMade), for the activity the
// foot shows under the pointer; each with the kind of connection it came
// through, an integration's named alone. A person a move kept by name
// stands for the account that brought the block in.

func readPageBlockLastEdit(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	ids := pageBlockLastEditIDs(event.Request.URL.Query().Get("ids"))
	if pageID == "" || len(ids) == 0 || len(ids) > pageHistoryBlockLastEditIDs {
		return apiError(event, http.StatusBadRequest, errorCodePageHistoryInvalid, refusalMessage("Check the blocks.",
			fmt.Sprintf("ids lists the IDs of 1 to %d blocks of the page, with a comma between", pageHistoryBlockLastEditIDs)))
	}
	if _, err := authorizePage(event.App, user.Id, pageID, permissionWorkspaceRead); err != nil {
		// A database of the page read alone by its own shares names its own
		// last edit to them, its menu's foot and bar's (database_share_access.go).
		if len(ids) != 1 || !isPermissionDenied(err) || pageAccessHeld(err) != "" {
			return writePageHistoryResult(event, nil, err, "block-last-edit")
		}
		if _, aloneErr := authorizeInlineDatabase(event.App, user.Id, pageID, ids[0], pageAccessRoleView); aloneErr != nil {
			return writePageHistoryResult(event, nil, err, "block-last-edit")
		}
	}
	response, err := pageBlockLastEdit(event.App, pageID, ids)
	return writePageHistoryResult(event, response, err, "block-last-edit")
}

// pageBlockLastEditIDs are the distinct block IDs a comma-separated list names.
func pageBlockLastEditIDs(raw string) []string {
	ids := []string{}
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		if id := strings.TrimSpace(part); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

func pageBlockLastEdit(app core.App, pageID string, ids []string) (pageBlockLastEditResponse, error) {
	edits, err := pageBlockLastEdits(app, pageID, ids)
	if err != nil {
		return pageBlockLastEditResponse{}, err
	}
	// A Notion person or integration a move kept by name, or a person a
	// workspace move didn't pair, is named where they made or last changed a
	// block (notion_imported_block_authors.go).
	kept, err := importedBlockAuthorsOf(app, ids)
	if err != nil {
		return pageBlockLastEditResponse{}, err
	}
	edit := pageBlockEdit{}
	for _, id := range ids {
		if found, ok := edits[id]; ok && found.At > edit.At {
			edit = kept[id].edit(found)
		}
	}
	made, err := pageBlockFirstMade(app, pageID, ids, kept)
	if err != nil {
		return pageBlockLastEditResponse{}, err
	}
	response := pageBlockLastEditResponse{EditedAt: edit.At, EditorID: edit.ActorID, EditorVia: edit.Connection.Name,
		EditorViaKind: pageHistoryConnectionKind(edit.Connection.ID), CreatedAt: made.At, CreatorID: made.ActorID,
		CreatorVia: made.Connection.Name, CreatorViaKind: pageHistoryConnectionKind(made.Connection.ID)}
	actors := []string{}
	for _, actor := range []string{edit.ActorID, made.ActorID} {
		if actor != "" && !slices.Contains(actors, actor) {
			actors = append(actors, actor)
		}
	}
	if len(actors) == 0 {
		return response, nil
	}
	profiles, err := pageHistoryActorProfiles(app, actors)
	if err != nil {
		return pageBlockLastEditResponse{}, err
	}
	for _, profile := range profiles {
		// An app's own account is the app: named alone, as a connection
		// is, with nothing beside it.
		if profile.UserID == edit.ActorID {
			response.EditorName = profile.DisplayName
			if profile.App {
				response.EditorApp, response.EditorVia, response.EditorViaKind = true, "", ""
			}
		}
		if profile.UserID == made.ActorID {
			response.CreatorName = profile.DisplayName
			if profile.App {
				response.CreatorApp, response.CreatorVia, response.CreatorViaKind = true, "", ""
			}
		}
	}
	return response, nil
}

// pageBlockEdit is one block's last edit: who made it, when (ms) and through
// which connection, which its menu names beside them and its mentions'
// notices name (noticeConnection).
type pageBlockEdit struct {
	ActorID    string
	At         int64
	Connection pageHistoryConnection
}

// pageBlockLastEditWindow is how many blocks one statement asks about.
const pageBlockLastEditWindow = 200

// pageBlockLastEdits reads each block's last edit, the one its block menu
// names: the latest of its structure or text change in the page's history, its
// typing since the history's last checkpoint, and its own row's change. The
// projection of the people a page's text mentions asks it too (2026-10-26: a
// mention typed into someone else's block was taken for that person's).
func pageBlockLastEdits(app core.App, pageID string, ids []string) (map[string]pageBlockEdit, error) {
	edits := map[string]pageBlockEdit{}
	if len(ids) == 0 {
		return edits, nil
	}
	take := func(id, actorID string, at int64, connection pageHistoryConnection) {
		if current, found := edits[id]; !found || at > current.At {
			edits[id] = pageBlockEdit{ActorID: actorID, At: at, Connection: connection}
		}
	}
	madeUntil, err := pageHistoryMakingUntil(app, pageID)
	if err != nil {
		return nil, err
	}
	for start := 0; start < len(ids); start += pageBlockLastEditWindow {
		window := ids[start:min(start+pageBlockLastEditWindow, len(ids))]
		params := dbx.Params{"pageId": pageID, "baseline": pageHistoryVersionBaseline, "madeUntil": madeUntil}
		bindings := make([]string, len(window))
		for index, id := range window {
			key := fmt.Sprintf("block%d", index)
			params[key] = id
			bindings[index] = "{:" + key + "}"
		}
		in := strings.Join(bindings, ", ")
		spans := []struct {
			BlockID      string `db:"block_id"`
			ActorID      string `db:"actor_id"`
			CreatedAt    int64  `db:"created_at"`
			Connection   string `db:"connection_name"`
			ConnectionID string `db:"connection_id"`
		}{}
		// The history beginning, at first or anew (a baseline), is no edit of
		// the blocks it finds: it holds them as they stood then, which their
		// rows tell — a page whose history began after its blocks came in, a
		// page a migration or a restore brought, read every block as last
		// edited at that page's first change since (2026-12-02). A history
		// begun as its page was made (pageHistoryMakingUntil) made the blocks
		// it began with, a page made with its body. Nor is a span that only
		// follows another block than the one before it did — the block's
		// place shifted as blocks were put in or taken out around it, its own
		// row as it was (2026-11-07: a conflict copy kept beside one PDF named
		// the copier as the next file's last editor) — or a text span keeping
		// the text the one before it held: a change taken whole, blocks moved
		// in or out of the page or its sub-pages' blocks filled in, reads
		// every block's text again (replacePageHistoryProjectionAtVersion) and
		// edits only those it changed. A block held no text before its first
		// span, or before one after a gap, so such a span edits it only when
		// it holds text, or when its own version typed in the block — one
		// emptied before that checkpoint (pageBlockClearedEdits): a checkpoint
		// gives a block without text — a sub-page, a database — its first span,
		// empty, at whatever version it falls on (settlePageHistoryTextSpans),
		// and named whoever made that version as those blocks' last editor,
		// after a page's next checkpoint as after a move to another server or
		// a restore. A move writes the moved block's row.
		if err := app.DB().NewQuery(`
			SELECT [[last]].[[block_id]], [[version]].[[actor_id]], [[version]].[[created_at]], [[version]].[[connection_name]],
				[[version]].[[connection_id]]
			FROM (
				SELECT [[span]].[[block_id]], MAX([[span]].[[valid_from]]) AS [[cursor]] FROM (
					SELECT [[block_id]], [[valid_from]] FROM (
						SELECT [[block_id]], [[valid_from]], [[parent_id]], [[type]], [[content]], [[updated_at]],
							LAG([[valid_through]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_through]],
							LAG([[parent_id]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_parent]],
							LAG([[type]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_type]],
							LAG([[content]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_content]],
							LAG([[updated_at]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_updated]]
						FROM {{leafen_page_history_block_spans}}
						WHERE [[page_id]] = {:pageId} AND [[block_id]] IN (` + in + `)
					)
					WHERE [[before_through]] IS NULL OR [[before_through]] != [[valid_from]] - 1
						OR [[before_parent]] != [[parent_id]] OR [[before_type]] != [[type]]
						OR [[before_content]] != [[content]] OR [[before_updated]] != [[updated_at]]
					UNION ALL
					SELECT [[block_id]], [[valid_from]] FROM (
						SELECT [[block_id]], [[valid_from]], [[plain_text]], [[rich_text]],
							LAG([[valid_through]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_through]],
							LAG([[plain_text]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_plain]],
							LAG([[rich_text]]) OVER (PARTITION BY [[block_id]] ORDER BY [[valid_from]]) AS [[before_rich]]
						FROM {{leafen_page_history_text_spans}}
						WHERE [[page_id]] = {:pageId} AND [[block_id]] IN (` + in + `)
					)
					WHERE CASE WHEN [[before_through]] = [[valid_from]] - 1
						THEN [[before_plain]] IS NOT [[plain_text]] OR [[before_rich]] IS NOT [[rich_text]]
						ELSE COALESCE([[plain_text]], '') != '' OR COALESCE([[rich_text]], '') NOT IN ('', '[]', 'null') END
				) [[span]]
				JOIN {{leafen_page_history_versions}} [[started]]
					ON [[started]].[[page_id]] = {:pageId} AND [[started]].[[version_cursor]] = [[span]].[[valid_from]]
				WHERE ([[started]].[[source]] != {:baseline}
						OR [[started]].[[version_cursor]] = 0 AND [[started]].[[created_at]] <= {:madeUntil})
					AND ` + pageHistoryEditVersion("started") + `
				GROUP BY [[span]].[[block_id]]
			) [[last]]
			JOIN {{leafen_page_history_versions}} [[version]]
				ON [[version]].[[page_id]] = {:pageId} AND [[version]].[[version_cursor]] = [[last]].[[cursor]]
		`).Bind(params).All(&spans); err != nil {
			return nil, err
		}
		for _, span := range spans {
			take(span.BlockID, span.ActorID, span.CreatedAt, pageHistoryConnection{Name: span.Connection, ID: span.ConnectionID})
		}
		cleared, err := pageBlockClearedEdits(app, pageID, in, params)
		if err != nil {
			return nil, err
		}
		for _, span := range cleared {
			take(span.BlockID, span.ActorID, span.CreatedAt, pageHistoryConnection{Name: span.Connection, ID: span.ConnectionID})
		}
		rows := []struct {
			ID           string `db:"id"`
			Updated      int64  `db:"updated"`
			LastEditedBy string `db:"last_edited_by"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[id]], COALESCE([[updated]], 0) AS [[updated]], COALESCE([[last_edited_by]], '') AS [[last_edited_by]]
			FROM {{leafen_blocks}}
			WHERE [[page_id]] = {:pageId} AND [[id]] IN (` + in + `)
		`).Bind(params).All(&rows); err != nil {
			return nil, err
		}
		// A row change without its editor names no one. The row keeps the time
		// of the same person's edit its history names the connection of.
		for _, row := range rows {
			if row.LastEditedBy != "" {
				connection := pageHistoryConnection{}
				if current := edits[row.ID]; current.ActorID == row.LastEditedBy {
					connection = current.Connection
				}
				take(row.ID, row.LastEditedBy, row.Updated, connection)
			}
		}
	}
	// Typing since the page's last checkpoint is in no span yet
	// (settlePageHistoryTextSpans): its versions name the blocks they typed in.
	var checkpoint int
	if err := app.DB().NewQuery(`SELECT COALESCE(MAX([[version_cursor]]),0) FROM {{leafen_page_history_checkpoints}}
		WHERE [[page_id]]={:pageId}`).Bind(dbx.Params{"pageId": pageID}).Row(&checkpoint); err != nil {
		return nil, err
	}
	typed, err := pageHistoryLastTyping(app, pageID, checkpoint, math.MaxInt)
	if err != nil {
		return nil, err
	}
	versions := map[int]storedPageHistoryVersion{}
	for _, id := range ids {
		cursor := typed[id]
		if cursor == 0 {
			continue
		}
		version, found := versions[cursor]
		if !found {
			if err := app.DB().NewQuery(`SELECT [[actor_id]],[[created_at]],[[connection_name]],[[connection_id]] FROM {{leafen_page_history_versions}}
				WHERE [[page_id]]={:pageId} AND [[version_cursor]]={:cursor} AND ` + pageHistoryEditVersion("")).Bind(
				dbx.Params{"pageId": pageID, "cursor": cursor},
			).One(&version); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			versions[cursor] = version
		}
		if version.CreatedAt > 0 {
			take(id, version.ActorID, version.CreatedAt, pageHistoryConnection{Name: version.ConnectionName, ID: version.ConnectionID})
		}
	}
	return edits, nil
}

// pageHistoryMakingUntil is the latest moment (ms) a page's history's first
// version is its making, a minute after it was made (pageHistoryMadeWithin,
// withPageHistoryMaking): a history begun later, for a page made before it
// kept one, made nothing; -1, none, for a page not found or without one.
func pageHistoryMakingUntil(app core.App, pageID string) (int64, error) {
	// Read where app reads: a record is looked up as it stands now, whatever
	// moment an export reads at.
	var made types.DateTime
	err := app.DB().NewQuery(`SELECT [[created]] FROM {{leafen_pages}} WHERE [[id]] = {:pageId}`).
		Bind(dbx.Params{"pageId": pageID}).Row(&made)
	if errors.Is(err, sql.ErrNoRows) {
		return -1, nil
	}
	if err != nil {
		return 0, err
	}
	if made.IsZero() {
		return -1, nil
	}
	return made.Time().Add(pageHistoryMadeWithin).UnixMilli(), nil
}
