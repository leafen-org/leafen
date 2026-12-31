package app

import (
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A migration from a bundle source moves from what its source names: the
// tool, as every move's words name it (bundle_source_words.go), and the
// tool's own ID, which tells a screen whether it is another tool's bundle or
// a Leafen file brought into a workspace with pages, whose words say how to
// bring it in again (2026-12-02: a Leafen file's move said to send it again
// from the app and to open the tool's card).
type storedNotionMigrationSource struct {
	// SourceLabel is what the source was named as it was made, "" for Notion.
	SourceLabel string `db:"source_label"`
	// SourceTool is the tool's ID, as its bundle source keeps it.
	SourceTool string `db:"source_tool"`
}

// notionMigrationSourceToolSQL selects SourceTool for a migration row.
const notionMigrationSourceToolSQL = `COALESCE((SELECT [[bundle]].[[tool]] FROM {{leafen_bundle_import_sources}} AS [[bundle]]
				WHERE [[bundle]].[[connection_id]] = {{leafen_notion_migrations}}.[[connection_id]]), '') AS [[source_tool]]`

// moveSource is where a move comes from, as whoever reads of it is told: none
// of it for Notion. A source keeps the name it was made with, in the language
// of the screen that made it; what a person reads names it in theirs, and so
// it is named where it is read, never kept named (2026-12-28: a move started
// on a Korean screen "Moves what came from 리펜 파일" on the English one, and
// sent the person to a card by a name no card there had).
type moveSource struct {
	label, tool string
	// names is an app's own names for the tool, by language; none for a
	// Leafen file, which the screens name (bundleSourceWords.ts), and for an
	// app that isn't here, whose source keeps its label.
	names map[string]string
}

// moveSourceHere is a source of this label and tool with the tool's names.
func moveSourceHere(app core.App, label, tool string) moveSource {
	source := moveSource{label: strings.TrimSpace(label), tool: tool}
	if source.label != "" {
		source.names = appImportSourceNames(app, tool)
	}
	return source
}

// from is where a stored migration moves from.
func (stored storedNotionMigrationSource) from(app core.App) moveSource {
	return moveSourceHere(app, stored.SourceLabel, stored.SourceTool)
}

// moveSourceOf is where a migration moves from; Notion on a failed read,
// which leaves the words as they are.
func moveSourceOf(app core.App, migrationID string) moveSource {
	stored := storedNotionMigrationSource{}
	// dropped read: words only; unread, the words name Notion
	_ = app.DB().NewQuery(`
		SELECT COALESCE([[bundle]].[[label]], '') AS [[source_label]], COALESCE([[bundle]].[[tool]], '') AS [[source_tool]]
		FROM {{leafen_notion_migrations}} AS [[migration]]
		LEFT JOIN {{leafen_bundle_import_sources}} AS [[bundle]] ON [[bundle]].[[connection_id]] = [[migration]].[[connection_id]]
		WHERE [[migration]].[[id]] = {:id}
	`).Bind(dbx.Params{"id": migrationID}).One(&stored)
	return stored.from(app)
}

// in is the source's name in a language, "" for Notion.
func (source moveSource) in(language string) string {
	switch {
	case source.label == "":
		return ""
	case source.tool == bundleSourceToolLeafenFile:
		return cmpOr(mcpScreenNames[language]["leafenFile"], mcpScreenNames[accountLanguageEn]["leafenFile"])
	case len(source.names) > 0:
		return appLocalText(source.names, language)
	}
	return source.label
}

// appImportSourceNames is what an app here names the tool it moves from
// ("<app id>:<key>"), by language: its card's name under "다른 도구에서
// 가져오기"; nil where no app here names it.
func appImportSourceNames(app core.App, tool string) map[string]string {
	appID, key, named := strings.Cut(tool, ":")
	if !named || tool == bundleSourceToolLeafenFile {
		return nil
	}
	installs, err := loadAppInstalls(app, "[[app_id]] = {:app}", dbx.Params{"app": appID})
	// dropped read: words only; unread, the source keeps the name it was made with
	if err != nil {
		return nil
	}
	// The one put in last names it.
	for _, install := range slices.Backward(installs) {
		_, manifest, err := loadAppPackage(app, install.PackageHash)
		// dropped read: words only; unread, an earlier install names it, or the source keeps its name
		if err != nil {
			continue
		}
		for _, source := range manifest.Surfaces.ImportSources {
			if source.Key == key {
				return source.Name
			}
		}
	}
	return nil
}
