package app

import (
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/koreanparticles"
)

// A move's words name where it comes from: Notion, or, for another tool's
// bundle (notion_bundle_sources.go), that tool as its source is named — in
// the import window, the report, the check against the source and the inbox
// alike. A person moving their Markdown notes in never reads that something
// came from Notion, or was checked against it.

// moveSourceWords is a move's words for its source: as they are for a move
// from Notion, and for a bundle's with the tool's name where they say Notion.
func moveSourceWords(words map[string]string, tool string) map[string]string {
	if strings.TrimSpace(tool) == "" {
		return words
	}
	named := make(map[string]string, len(words))
	for key, value := range words {
		named[key] = moveSourceSentence(value, tool)
	}
	return named
}

// moveSourceSentence is one line of a move's words for its source, by the
// same rule as moveSourceWords (and as the import window says its own lines,
// web/src/lib/moveSourceWords.ts). A Korean "Notion이 …" (what Notion gives
// or doesn't) becomes what the tool's export gives. Elsewhere a Korean
// particle written for "Notion" ("Notion과", "Notion을") is one for its last
// sound, which a tool's name needn't share ("Evernote과"): after the tool's
// name it is the one that fits, and both forms ("와(과)", "을(를)") after one in
// Latin letters, whose sound isn't written (internal/koreanparticles).
func moveSourceSentence(value, tool string) string {
	if strings.TrimSpace(tool) == "" {
		return value
	}
	value = strings.ReplaceAll(value, "Notion이 ", tool+" 내보내기가 ")
	return moveSourceNamed.ReplaceAllStringFunc(value, func(found string) string {
		return tool + koreanparticles.After(tool, moveSourceParticlePairs[strings.TrimPrefix(found, "Notion")])
	})
}

// moveSourceNamed finds "Notion" and the Korean particle that follows it, if
// it is one that changes with the name's last sound.
var moveSourceNamed = regexp.MustCompile(`Notion(으로|과|을|은|이)?`)

// moveSourceParticlePairs writes such a particle in both forms.
var moveSourceParticlePairs = map[string]string{"으로": "(으)로", "과": "와(과)", "을": "을(를)", "은": "은(는)", "이": "이(가)"}

// moveSourceTool is the tool a migration moves a bundle from, as its source
// is named, or "" for a move from Notion (and on a failed read, which leaves
// the words as they are).
func moveSourceTool(app core.App, migrationID string) string {
	tool := ""
	// dropped read: words only; unread, the words name Notion
	_ = app.DB().NewQuery(`
		SELECT COALESCE((SELECT [[bundle]].[[label]] FROM {{leafen_bundle_import_sources}} AS [[bundle]]
			WHERE [[bundle]].[[connection_id]] = [[migration]].[[connection_id]]), '')
		FROM {{leafen_notion_migrations}} AS [[migration]] WHERE [[migration]].[[id]] = {:id}
	`).Bind(dbx.Params{"id": migrationID}).Row(&tool)
	return strings.TrimSpace(tool)
}
