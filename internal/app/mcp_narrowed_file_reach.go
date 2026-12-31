package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// mcpNarrowedNamesFile is whether a connection narrowed to chosen pages may
// name a file by its ID (mcp_file_attach.go): one a page it reaches holds —
// shown there, or kept in its history, block trash or templates — or an upload
// of its person's that nothing holds yet, or only pages it reaches name. Naming
// any other would bring a file of a page it wasn't given onto one it was, and
// read it there.
func mcpNarrowedNamesFile(app core.App, authority mcpAuthority, record *core.Record) (bool, error) {
	holders := []readableProductFileReference{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[reference]].[[owner_kind]], [[reference]].[[owner_id]], [[reference]].[[page_id]],
			COALESCE([[comment]].[[target_kind]], '') AS [[target_kind]],
			COALESCE([[comment]].[[target_id]], '') AS [[target_id]]
		FROM {{leafen_file_references}} [[reference]]
		LEFT JOIN {{leafen_comments}} [[comment]] ON [[reference]].[[owner_kind]] = {:comment}
			AND [[comment]].[[id]] = [[reference]].[[owner_id]]
			AND [[comment]].[[workspace_id]] = [[reference]].[[workspace_id]]
			AND [[comment]].[[page_id]] = [[reference]].[[page_id]]
		WHERE [[reference]].[[file_id]] = {:file} AND [[reference]].[[workspace_id]] = {:workspace}
	`).Bind(dbx.Params{
		"file": record.Id, "workspace": record.GetString("workspace"), "comment": productFileReferenceOwnerComment,
	}).All(&holders); err != nil {
		return false, err
	}
	asked := map[string]bool{}
	for _, holder := range holders {
		pageID := referencedProductFileReadPage(holder, true)
		if pageID == "" || asked[pageID] {
			continue
		}
		asked[pageID] = true
		if mcpAuthorityReachesPageID(app, authority, pageID) {
			return true, nil
		}
	}
	opened, err := openedStepsGiving(app, record.GetString("workspace"), record.Id)
	if err != nil {
		return false, err
	}
	for _, step := range opened {
		if mcpAuthorityReachesPageID(app, authority, step.PageID) {
			return true, nil
		}
	}
	if held, err := findUsedProductFile(app, record.Id, false); err != nil || held {
		return false, err
	}
	// An upload only records name in their text, as a form's cover, and
	// versions: each of their pages is one it reaches.
	naming, err := productFileNamingPages(app, record.GetString("workspace"), record.Id)
	if err != nil {
		return false, err
	}
	for _, holder := range holders {
		if holder.Kind == productFileReferenceOwnerPageHistory || holder.Kind == productFileReferenceOwnerPageHistoryNamed {
			naming = append(naming, holder.PageID)
		}
	}
	for _, pageID := range naming {
		if !mcpAuthorityReachesPageID(app, authority, pageID) {
			return false, nil
		}
	}
	return record.GetString("created_by") == authority.PrincipalID, nil
}
