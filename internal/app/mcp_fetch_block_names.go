package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block that stands for a page or a database — a sub-page, a full-page
// database's page, an inline database, a link to a page — holds no words of
// its own, so the blocks notion-fetch lists (include_blocks) name it by the
// page or database the page's Markdown tags it as: that one's name — a
// linked database's own title where it has one, else its source's — where
// its reader may open it, and nothing where not (2026-12-11: an agent
// listing a page's blocks to move them saw five child_page blocks with no
// name, and matched them to the Markdown's sub-pages by guess). A
// sub-page's block that stands for a full-page database, or a wiki, lists as
// a child_database, as the Markdown tags it a database and Notion's API
// gives such a block (2026-12-11: an agent saw a child_page in the list
// beside the Markdown's <database> and couldn't tell they were one).

// mcpFetchedBlockStandsFor says whether a block of the type stands for a page
// or a database.
func mcpFetchedBlockStandsFor(blockType string) bool {
	switch blockType {
	case graphBlockTypeChildPage, graphBlockTypeChildDatabase, graphBlockTypeInlineDatabase, graphBlockTypeLinkToPage:
		return true
	}
	return false
}

// mcpFetchedBlockStanding is what a listed block stands for: the name it
// lists with, and whether the page's Markdown tags it a database.
type mcpFetchedBlockStanding struct {
	name     string
	database bool
}

// mcpFetchedBlockType is the type a block lists as: a sub-page's block that
// stands for a database, a child_database; any other its own.
func mcpFetchedBlockType(blockType string, standing mcpFetchedBlockStanding) string {
	if blockType == graphBlockTypeChildPage && standing.database {
		return graphBlockTypeChildDatabase
	}
	return blockType
}

// mcpFetchedBlockNames names, of the blocks listed, those that stand for a
// page or a database, by block ID.
func mcpFetchedBlockNames(
	app core.App, authority mcpAuthority, authorization pageAuthorization, pageID string, blockIDs []string,
) (map[string]mcpFetchedBlockStanding, error) {
	names := map[string]mcpFetchedBlockStanding{}
	if len(blockIDs) == 0 {
		return names, nil
	}
	encoded, err := json.Marshal(blockIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID       string `db:"id"`
		ParentID string `db:"parent_id"`
		Type     string `db:"type"`
		Content  string `db:"content"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], COALESCE([[parent_id]], '') AS [[parent_id]], [[type]], [[content]] FROM {{leafen_blocks}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	reader := mcpMarkdownReader(authority)
	standing, links := []workspaceExportMarkdownBlock{}, []workspaceExportMarkdownBlock{}
	for _, row := range rows {
		content := map[string]any{}
		_ = json.Unmarshal([]byte(row.Content), &content) // a block whose content doesn't read names nothing
		block := workspaceExportMarkdownBlock{ID: row.ID, ParentID: row.ParentID, Type: row.Type, Content: content}
		if row.Type == graphBlockTypeLinkToPage {
			links = append(links, block)
		}
		standing = append(standing, block)
	}
	workspace := authorization.Workspace
	references, err := loadNotionMarkdownReferences(app, workspace.OwnerID, workspace.WorkspaceID, pageID, standing, reader)
	if err != nil {
		return nil, err
	}
	for id, reference := range references {
		name := reference.Title
		if reference.Linked && strings.TrimSpace(reference.OwnTitle) != "" {
			name = reference.OwnTitle
		}
		names[id] = mcpFetchedBlockStanding{name: name, database: reference.Tag == "database"}
	}
	if len(links) > 0 {
		var failed error
		mentions := reader.mentions(app, workspace.WorkspaceID, &failed)
		for _, link := range links {
			if _, named := references[link.ID]; named {
				continue
			}
			if _, title, titled, _, ok := mentions.linkTarget(link.Content); ok && titled {
				names[link.ID] = mcpFetchedBlockStanding{name: title}
			}
		}
		if failed != nil {
			return nil, failed
		}
	}
	return names, nil
}
