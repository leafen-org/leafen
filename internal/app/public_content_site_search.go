package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A site's search finds a page by its title or by the words of its body (a
// root found by the line of a sub-page its body holds), and each result
// says its lines holding the words, who last edited it and when, as its row
// shows them. A page's body is looked for in the index's words
// (workspace_search_chunks.go), its words or their starts as the app's search
// finds them, then read again as the visitor reads it
// (buildSearchPageAs): a line of a sub-page the site doesn't show finds
// nothing and is no line of it. Search keeps no mention's words. A database
// item's page is found by its title alone: its body's words hold its
// properties' values, some of which a published database shows no one
// (public_content_property_access.go).

// publicSiteSearchPreviewWindow is how many characters a line shows before
// the words it holds, where they stand past its first line's worth.
const publicSiteSearchPreviewWindow = 40

type publicSiteSearchPage struct {
	ID           string `db:"id"`
	DataSourceID string `db:"data_source_id"`
	Updated      string `db:"updated"`
	Created      string `db:"created"`
	LastEditedBy string `db:"last_edited_by"`
	CreatedBy    string `db:"created_by"`
}

// publicSiteSearchReading is a site search's found pages as its visitor
// reads them: those their bodies found, and each one's lines.
type publicSiteSearchReading struct {
	byBody   map[string]bool
	bodyOnly map[string]bool
	previews map[string]string
	pages    map[string]publicSiteSearchPage
}

// readPublicSiteSearchPages reads a site search's found pages' bodies as its
// visitor reads them.
func readPublicSiteSearchPages(
	app core.App,
	authorization publicVisibilityAuthorization,
	closer func() searchMentionCloser,
	rows []storedPublicContentPage,
	query string,
) (publicSiteSearchReading, error) {
	reading := publicSiteSearchReading{byBody: map[string]bool{}, bodyOnly: map[string]bool{}, previews: map[string]string{}, pages: map[string]publicSiteSearchPage{}}
	if len(rows) == 0 {
		return reading, nil
	}
	ids := make([]any, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	pages := []publicSiteSearchPage{}
	if err := app.DB().Select("id", "data_source_id", "updated", "created", "last_edited_by", "created_by").
		From(pagesCollection).Where(dbx.In("id", ids...)).All(&pages); err != nil {
		return reading, err
	}
	folded := foldSearchText(strings.TrimSpace(query))
	titles := map[string]string{}
	for _, row := range rows {
		titles[row.ID] = row.Title
	}
	for _, page := range pages {
		reading.pages[page.ID] = page
		if page.DataSourceID != "" {
			continue
		}
		read, err := buildSearchPageAs(app, storedSearchDirty{PageID: page.ID, WorkspaceID: authorization.WorkspaceID, Version: 1}, closer())
		// dropped read: its lines only; unread, a page its title found stays found without them, one its body alone found is not
		if err != nil || read.Deleted {
			continue
		}
		if folded != "" && strings.Contains(foldSearchText(read.Body), folded) {
			reading.byBody[page.ID] = true
			reading.bodyOnly[page.ID] = !strings.Contains(foldSearchText(searchNameWords(app, page.ID, titles[page.ID])), folded)
		}
		reading.previews[page.ID] = publicSiteSearchPreview(read.Body, folded)
	}
	return reading, nil
}

// titlesFirst puts the results found by their titles before those found by
// their bodies alone, each in the site's order: a page named for the words
// is likelier the one looked for than a page that only mentions them. Its
// windows are read on in that order (loadPublicContentSearchRows); within
// one, this goes by the name its visitor reads.
func (reading publicSiteSearchReading) titlesFirst(results []publicContentPageSummary) []publicContentPageSummary {
	ordered := make([]publicContentPageSummary, 0, len(results))
	for _, bodyOnly := range []bool{false, true} {
		for _, result := range results {
			if reading.bodyOnly[result.ID] == bodyOnly {
				ordered = append(ordered, result)
			}
		}
	}
	return ordered
}

// hits is what each result's row says besides its title, in the results'
// order: its lines, when it was last edited and made, and by whom by the
// name their profile shows (readCanonicalActorProfiles) — a database's page's
// last edit where the visitor is told of it alone (public_content_row_edits.go).
func (reading publicSiteSearchReading) hits(
	app core.App, results []publicContentPageSummary, keptEdits map[string]publicRowEdits,
) ([]publicContentSearchHit, error) {
	for id, page := range reading.pages {
		if edits, keeps := keptEdits[page.DataSourceID]; keeps {
			if !edits.Time {
				page.Updated = ""
			}
			if !edits.Editor {
				page.LastEditedBy, page.CreatedBy = "", ""
			}
			reading.pages[id] = page
		}
	}
	editors := []string{}
	for _, result := range results {
		if editor := reading.pages[result.ID].editor(); editor != "" {
			editors = append(editors, editor)
		}
	}
	names := map[string]string{}
	if len(editors) > 0 {
		profiles, err := readCanonicalActorProfiles(app, editors)
		if err != nil {
			return nil, err
		}
		for _, profile := range profiles {
			names[profile.UserID] = strings.TrimSpace(profile.DisplayName)
		}
	}
	hits := make([]publicContentSearchHit, 0, len(results))
	for _, result := range results {
		page := reading.pages[result.ID]
		hits = append(hits, publicContentSearchHit{
			PageID: result.ID, Preview: reading.previews[result.ID],
			EditedAt: page.Updated, CreatedAt: page.Created, Editor: names[page.editor()],
		})
	}
	return hits, nil
}

// editor is who last edited the page, its maker while no one has.
func (page publicSiteSearchPage) editor() string {
	if page.LastEditedBy != "" {
		return page.LastEditedBy
	}
	return page.CreatedBy
}

// publicSiteSearchPreview is a found page's lines holding a word of the
// query, as many as a page's card shows; a line holding one past its first
// line's worth shows from a little before it. The result's row shows the one
// holding the most (searchPreviewLine). A page none of whose lines holds a
// word — one its title alone found — has none, as the app's search shows it:
// a line without the words under a title holding them only says the page
// has a body, and reads as if the body had matched.
func publicSiteSearchPreview(body, folded string) string {
	words := strings.Fields(folded)
	lines := []string{}
	for _, line := range strings.FieldsFunc(body, func(r rune) bool { return r == '\n' || r == searchSoftBreak }) {
		text := strings.TrimSpace(searchUniqueIDShown(line))
		if text == "" {
			continue
		}
		lineFolded := []rune(foldSearchText(text))
		at := -1
		for _, word := range words {
			if index := publicSiteSearchRuneIndex(lineFolded, []rune(word)); index >= 0 && (at < 0 || index < at) {
				at = index
			}
		}
		if at < 0 {
			continue
		}
		lines = append(lines, publicSiteSearchLineShown(text, at))
		if len(lines) == maxPagePreviewLines {
			break
		}
	}
	return strings.Join(lines, "\n")
}

// publicSiteSearchLineShown is a line cut to a line's worth, from a little
// before the character at, where its words stand past that worth.
func publicSiteSearchLineShown(text string, at int) string {
	runes := []rune(text)
	if len(runes) <= pagePreviewLineRunes {
		return text
	}
	start := 0
	if at >= pagePreviewLineRunes-publicSiteSearchPreviewWindow {
		start = min(at-publicSiteSearchPreviewWindow, len(runes)-pagePreviewLineRunes)
	}
	end := min(start+pagePreviewLineRunes, len(runes))
	shown := strings.TrimSpace(string(runes[start:end]))
	if start > 0 {
		shown = "…" + shown
	}
	if end < len(runes) {
		shown += "…"
	}
	return shown
}

// publicSiteSearchRuneIndex is where needle first stands in text, in characters; -1 if not.
func publicSiteSearchRuneIndex(text, needle []rune) int {
	if len(needle) == 0 {
		return -1
	}
	for index := 0; index+len(needle) <= len(text); index++ {
		match := true
		for offset, character := range needle {
			if text[index+offset] != character {
				match = false
				break
			}
		}
		if match {
			return index
		}
	}
	return -1
}
