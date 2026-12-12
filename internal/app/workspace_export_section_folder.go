package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceExportSections are the folders a readable export (Markdown &
// CSV, HTML) puts its pages in, by the sidebar section each stands in.
type workspaceExportSections struct {
	// Root is the folder everything stands in, the export's own files'
	// "files/" too: a workspace export's "Export-<its ID>/", a page's or a
	// database's its section (workspaceExportSectionFolder).
	Root string
	// byPage is, in a workspace export, the section under Root of each top
	// page standing in a teamspace: "<its name>/<its ID>/"; any other stands
	// in private.
	byPage  map[string]string
	private string
}

// of is the folder a top page stands in, or, by "", one shared on its own.
func (sections workspaceExportSections) of(pageID string) string {
	if sections.byPage == nil {
		return sections.Root
	}
	if folder, ok := sections.byPage[pageID]; ok {
		return sections.Root + folder
	}
	return sections.Root + sections.private
}

// workspaceExportPrivateSection is the sidebar's two names for a page
// outside any teamspace, private or shared with its exporter, in the
// export's language: "<개인 페이지> & <공유된 페이지>/".
func workspaceExportPrivateSection(language string) string {
	if language == accountLanguageKo {
		return "개인 페이지 & 공유된 페이지/"
	}
	return "Private & Shared/"
}

// workspaceExportSectionFolders places a readable export's top pages. A
// workspace export puts everything in "Export-<its ID>/" (the job's own
// part, past "workspace-export-"), and in it each
// teamspace's pages in "<its name>/<its ID>/" and the rest — private pages,
// pages shared with the exporter, database pages shared on their own — in
// the private section ("Export-<id>/Test Team/<its id>/Notes <id>.md", two
// teamspaces of one name in one name's folder by their IDs, and
// "Export-<id>/개인 페이지 & 공유된 페이지/People <id>_all.csv"). A page's
// or a database's export stands in its section alone
// (workspaceExportSectionFolder).
func workspaceExportSectionFolders(
	app core.App, job storedJob, payload workspaceExportJobPayload, document *workspaceExportDocument,
) (workspaceExportSections, error) {
	if payload.Scope.Kind != workspaceExportScopeWorkspace {
		section, err := workspaceExportSectionFolder(app, payload, document.Language)
		return workspaceExportSections{Root: section}, err
	}
	sections := workspaceExportSections{
		Root:   "Export-" + strings.TrimPrefix(job.ID, "workspace-export-") + "/",
		byPage: map[string]string{}, private: workspaceExportPrivateSection(document.Language),
	}
	ids := make([]string, 0, len(document.Roots))
	for _, root := range document.Roots {
		ids = append(ids, root.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return sections, err
	}
	rows := []struct {
		PageID string `db:"page_id"`
		TeamID string `db:"team_id"`
		Name   string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[page]].[[id]] AS [[page_id]], [[team]].[[id]] AS [[team_id]], [[team]].[[name]] AS [[name]]
		FROM {{leafen_pages}} [[page]] JOIN {{leafen_teamspaces}} [[team]] ON [[team]].[[id]] = [[page]].[[teamspace_id]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return sections, err
	}
	for _, row := range rows {
		name := workspaceExportFileStem(row.Name, "", document.untitled())
		if name == "" {
			name = document.untitled()
		}
		sections.byPage[row.PageID] = name + "/" + workspaceExportNameID(row.TeamID) + "/"
	}
	return sections, nil
}

// workspaceExportSectionFolder is the folder a page's or a database's
// readable export (Markdown & CSV, HTML) puts everything in, by the sidebar
// section the page stands in (a page, a database and a full-page database
// under a private page, every file under "개인 페이지 & 공유된 페이지/"):
// a page outside any teamspace, private or shared with its exporter, stands
// in the private section (workspaceExportPrivateSection). A teamspace's page
// keeps no such folder; "" for those.
func workspaceExportSectionFolder(app core.App, payload workspaceExportJobPayload, language string) (string, error) {
	query := ""
	switch payload.Scope.Kind {
	case workspaceExportScopePage:
		query = `SELECT COALESCE([[teamspace_id]], '') FROM {{leafen_pages}} WHERE [[id]] = {:target}`
	case workspaceExportScopeDatabase:
		query = `SELECT COALESCE([[page]].[[teamspace_id]], '') FROM {{leafen_data_sources}} [[source]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[source]].[[page_id]]
			WHERE [[source]].[[id]] = {:target}`
	default:
		return "", nil
	}
	teamspaceID := ""
	if err := app.DB().NewQuery(query).Bind(dbx.Params{"target": payload.Scope.TargetID}).Row(&teamspaceID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	if teamspaceID != "" {
		return "", nil
	}
	return workspaceExportPrivateSection(language), nil
}
