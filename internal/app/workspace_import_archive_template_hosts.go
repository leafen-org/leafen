package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A template is a page: its body holds databases and sub-pages of its own as
// a database page's does. An archive gives the body in the template's line,
// and those databases, their rows and those sub-pages in lines of their own
// that name the template as their page. The import gives the template's
// blocks the lines a database page's have, and makes the template beside the
// rows of its database, before what stands in it; its body then comes back
// the way a database page's does. Read as no page at all, a template with a
// database or a sub-page in its body stopped the whole archive (2026-12-22).

const workspaceImportArchiveTemplateHostsTable = `CREATE TABLE IF NOT EXISTS template_hosts (source_id TEXT PRIMARY KEY NOT NULL);`

// workspaceImportArchiveTemplateHostMode is the pass that makes the templates
// whose bodies come back as pages' do, a nesting level's at a time.
const workspaceImportArchiveTemplateHostMode = "host"

// hostWorkspaceImportArchiveTemplates gives the blocks of every template's
// body lines of their own and returns how many, once for a staged archive,
// noting in left the blocks that don't read, a paragraph in the place of each.
func hostWorkspaceImportArchiveTemplates(tx *sql.Tx, idSalt string, left *workspaceImportLeftOuts) (int, error) {
	if _, err := tx.Exec(workspaceImportArchiveTemplateHostsTable); err != nil {
		return 0, workspaceImportStorageError(err)
	}
	rows, err := tx.Query(`
		SELECT sequence, value_json FROM entities WHERE kind = ? AND json_array_length(value_json, '$.blocks') > 0
			AND source_id NOT IN (SELECT source_id FROM template_hosts) ORDER BY sequence
	`, workspaceExportItemTemplate)
	if err != nil {
		return 0, workspaceImportStorageError(err)
	}
	type stagedTemplate struct {
		sequence int64
		encoded  string
	}
	templates := []stagedTemplate{}
	for rows.Next() {
		template := stagedTemplate{}
		if rows.Scan(&template.sequence, &template.encoded) != nil {
			rows.Close()
			return 0, workspaceImportInputError()
		}
		templates = append(templates, template)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, workspaceImportStorageError(err)
	}
	rows.Close()
	var next int64
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sequence), -1) + 1 FROM entities`).Scan(&next); err != nil {
		return 0, workspaceImportStorageError(err)
	}
	made := 0
	for _, template := range templates {
		count, err := hostWorkspaceImportArchiveTemplate(tx, idSalt, template.sequence, next, template.encoded, left)
		if err != nil {
			return 0, workspaceImportAt(err, fmt.Sprintf("%s line %d (%s)", workspaceExportEntitiesPath, template.sequence+1, workspaceExportItemTemplate))
		}
		next, made = next+int64(count), made+count
	}
	return made, nil
}

func hostWorkspaceImportArchiveTemplate(
	tx *sql.Tx, idSalt string, sequence, next int64, encoded string, left *workspaceImportLeftOuts,
) (int, error) {
	value := archiveTemplateValue{}
	blocks := []graphBlock{}
	if json.Unmarshal([]byte(encoded), &value) != nil || json.Unmarshal(value.Blocks, &blocks) != nil {
		return 0, workspaceImportInputError()
	}
	createdAt := int64(1)
	if made, err := time.Parse(time.RFC3339Nano, value.CreatedAt); err == nil && made.UnixMilli() > 0 {
		createdAt = made.UnixMilli()
	}
	for index, block := range blocks {
		content := map[string]any{}
		if json.Unmarshal(block.Content, &content) != nil {
			return 0, workspaceImportInputError()
		}
		if spans, formatted := content["rich"]; formatted {
			delete(content, "rich")
			content["notionRichTextSpans"] = spans
		}
		parentID := ""
		if block.ParentID != nil {
			parentID = *block.ParentID
		}
		line := map[string]any{
			"id": block.ID, "pageId": value.PageID, "rowId": value.ID, "parentId": parentID, "position": block.Position,
			"type": block.Type, "content": content, "createdAt": createdAt, "updatedAt": createdAt,
		}
		if _, err := decodeWorkspaceImportArchiveRowPageBlock(line); err != nil {
			line["type"], line["content"] = graphBlockTypeParagraph, map[string]any{}
			if _, plainErr := decodeWorkspaceImportArchiveRowPageBlock(line); plainErr != nil {
				return 0, err
			}
			if text, _ := content["text"].(string); text != "" {
				line["content"] = map[string]any{"text": text}
			}
			// dropped read: a read of the archive's own file: one that fails is the archive's, its page left unnamed
			pageID, _ := workspaceImportArchiveReference(tx, value.ID, workspaceExportItemTemplate)
			left.add(workspaceImportLeftOut{PageID: pageID, ID: block.ID, What: block.Type, Why: workspaceImportLeftOutUnread})
		}
		encodedLine, err := json.Marshal(line)
		if err != nil {
			return 0, workspaceImportInputError()
		}
		if _, err := tx.Exec(`INSERT INTO mappings (source_id, target_id, kind) VALUES (?, ?, ?)`,
			block.ID, workspaceImportArchiveMappedID(idSalt, workspaceExportItemRowPageBlock, block.ID),
			workspaceExportItemRowPageBlock); err != nil {
			return 0, workspaceImportInputError()
		}
		if _, err := tx.Exec(
			`INSERT INTO entities (sequence, kind, source_id, page_id, parent_id, position, value_json) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			next+int64(index), workspaceExportItemRowPageBlock, block.ID, value.PageID, parentID, block.Position, string(encodedLine),
		); err != nil {
			return 0, workspaceImportStorageError(err)
		}
	}
	if _, err := tx.Exec(`UPDATE entities SET value_json = json_set(value_json, '$.blocks', json('[]')) WHERE sequence = ?`, sequence); err != nil {
		return 0, workspaceImportStorageError(err)
	}
	if _, err := tx.Exec(`INSERT INTO template_hosts (source_id) VALUES (?)`, value.ID); err != nil {
		return 0, workspaceImportStorageError(err)
	}
	return len(blocks), nil
}

// workspaceImportArchiveHostsTemplates reports whether a staged archive's
// templates are made as pages; one staged before they were goes on with
// their bodies in their lines.
func workspaceImportArchiveHostsTemplates(db *sql.DB) (bool, error) {
	if _, err := db.Exec(workspaceImportArchiveTemplateHostsTable); err != nil {
		return false, workspaceImportStorageError(err)
	}
	var hosts bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM template_hosts)`).Scan(&hosts); err != nil {
		return false, workspaceImportStorageError(err)
	}
	return hosts, nil
}

// workspaceImportArchiveTemplateFilter keeps the templates a pass makes: a
// level's hosts, or after everything else those that aren't.
func workspaceImportArchiveTemplateFilter(pass workspaceImportArchiveTransformPass) (string, []any) {
	if pass.mode != workspaceImportArchiveTemplateHostMode {
		return ` AND source_id NOT IN (SELECT source_id FROM template_hosts)`, nil
	}
	return ` AND source_id IN (SELECT source_id FROM template_hosts)
		AND json_extract(value_json, '$.dataSourceId') IN (SELECT source_id FROM source_levels WHERE level = ?)`, []any{pass.level}
}

// workspaceImportArchiveRowPageReference maps the database page a block
// stands on: a row's, or a template's.
func workspaceImportArchiveRowPageReference(db workspaceImportArchiveQueryer, sourceID string) (string, error) {
	targetID, err := workspaceImportArchiveReference(db, sourceID, workspaceExportItemRow)
	// dropped read: a read of the archive's own file: one that fails is the archive's, read as no row there
	if err == nil {
		return targetID, nil
	}
	return workspaceImportArchiveReference(db, sourceID, workspaceExportItemTemplate)
}

// moveWorkspaceImportSubPages puts a database page's imported sub-pages,
// made under the page holding its database, under it.
func moveWorkspaceImportSubPages(txApp core.App, workspaceID, parentID string, subPageIDs []string) error {
	for _, subPageID := range subPageIDs {
		moved, err := txApp.DB().NewQuery(`UPDATE {{leafen_pages}} SET [[parent_id]] = {:parentId}
			WHERE [[id]] = {:pageId} AND [[workspace]] = {:workspaceId} AND [[notion_import_staging]] = TRUE`).
			Bind(dbx.Params{"parentId": parentID, "pageId": subPageID, "workspaceId": workspaceID}).Execute()
		if err != nil {
			return err
		}
		if changed, _ := moved.RowsAffected(); changed != 1 {
			return workspaceImportInputError()
		}
	}
	return nil
}
