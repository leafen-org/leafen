package app

import (
	"bytes"
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/composed"
)

// Title spans kept broken: before JSON was composed string by string
// (composedJSON), a page's title spans were composed as bytes whenever the
// page was saved (registerComposedTextHooks), and a mark right after a
// character JSON writes as an escape — a line break "\n", a tab "\t", a sign
// written "\u003e" — was put together with the escape's letter. Those spans
// no longer read: the title showed as its plain words, its marks, links and
// mentions gone, in the app, the API, search and an archive, and a mention
// in it was no backlink. The page's history kept them so in each version
// taken while they were. Migration 1020 mends them once
// (composed.MendedJSON): spans that read again and spell their title are
// kept as spans are kept today; a page's spans that can't be are let go, its
// title its plain words as it read, and a version's are left as they are,
// read as plain words too.

// mendedTitleSpans is broken title spans read again and composed as they
// are kept, while they spell title; ok is false for spans that can't be.
func mendedTitleSpans(title, broken string) (string, bool) {
	mended, reads := composed.MendedJSON([]byte(broken))
	if !reads {
		return "", false
	}
	kept := string(composedJSON(mended))
	if spans := decodeStoredTextSpans(kept); len(spans) == 0 || spelledName(spans) != title {
		return "", false
	}
	return kept, true
}

// titleSpansMending counts what mending found.
type titleSpansMending struct {
	pages, pagesPlain, versions, versionsUnread int
}

// mendBrokenPageTitleSpans is migration 1020's content: the pages' broken
// title spans, then their history's. Run again it finds nothing more to do.
func mendBrokenPageTitleSpans(app core.App) error {
	counted := titleSpansMending{}
	if err := mendBrokenTitleSpansOfPages(app, &counted); err != nil {
		return err
	}
	for _, kept := range []struct{ table, column, only string }{
		{"leafen_page_history_checkpoints", "page_json", ""},
		{"leafen_page_history_events", "payload", "AND [[kind]] IN ('" + pageHistoryEventPage + "', '" + pageHistoryEventMetadata + "')"},
	} {
		if err := mendBrokenTitleSpansOfVersions(app, kept.table, kept.column, kept.only, &counted); err != nil {
			return err
		}
	}
	if counted != (titleSpansMending{}) {
		app.Logger().Info("leafen: broken page title spans mended", "pages", counted.pages, "pagesPlain", counted.pagesPlain,
			"versions", counted.versions, "versionsUnread", counted.versionsUnread)
	}
	return nil
}

// mendBrokenTitleSpansOfPages mends each page's title spans that don't read,
// or lets them go, a turn of pages at a time. What reads is told as the
// server reads it (decodeStoredTextSpans), whatever SQL's own reading says.
func mendBrokenTitleSpansOfPages(app core.App, counted *titleSpansMending) error {
	for after := int64(0); ; {
		pages := []struct {
			RowID int64  `db:"row_id"`
			ID    string `db:"id"`
			Title string `db:"title"`
			Spans string `db:"title_spans"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[rowid]] AS [[row_id]], [[id]], [[title]], [[title_spans]] FROM {{leafen_pages}}
			WHERE [[rowid]] > {:after} AND [[title_spans]] <> '' ORDER BY [[rowid]] LIMIT 500
		`).Bind(dbx.Params{"after": after}).All(&pages); err != nil {
			return err
		}
		if len(pages) == 0 {
			return nil
		}
		for _, page := range pages {
			after = page.RowID
			if json.Valid([]byte(page.Spans)) {
				continue
			}
			spans, mended := mendedTitleSpans(page.Title, page.Spans)
			if mended {
				counted.pages++
			} else {
				counted.pagesPlain++
			}
			if _, err := app.DB().NewQuery(`
				UPDATE {{leafen_pages}} SET [[title_spans]] = {:spans} WHERE [[id]] = {:id} AND [[title_spans]] = {:was}
			`).Bind(dbx.Params{"spans": spans, "id": page.ID, "was": page.Spans}).Execute(); err != nil {
				return err
			}
		}
	}
}

// mendBrokenTitleSpansOfVersions mends the title spans a table of a page's
// history keeps in each page state of column, a turn of rows at a time.
func mendBrokenTitleSpansOfVersions(app core.App, table, column, only string, counted *titleSpansMending) error {
	for after := int64(0); ; {
		rows := []struct {
			RowID int64  `db:"row_id"`
			Kept  []byte `db:"kept"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[rowid]] AS [[row_id]], [[` + column + `]] AS [[kept]] FROM {{` + table + `}}
			WHERE [[rowid]] > {:after} ` + only + ` ORDER BY [[rowid]] LIMIT 500
		`).Bind(dbx.Params{"after": after}).All(&rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, row := range rows {
			after = row.RowID
			state, err := unpackPageHistory(row.Kept)
			if err != nil {
				continue // a row that doesn't read is no state to mend
			}
			written, mended, broken := mendedPageStateTitleSpans(state)
			if broken && !mended {
				counted.versionsUnread++
			}
			if !mended {
				continue
			}
			counted.versions++
			var value any = packPageHistory(written)
			if column == "page_json" {
				value = packPageHistoryText(string(written))
			}
			if _, err := app.DB().NewQuery(`UPDATE {{` + table + `}} SET [[` + column + `]] = {:value} WHERE [[rowid]] = {:rowId}`).
				Bind(dbx.Params{"value": value, "rowId": row.RowID}).Execute(); err != nil {
				return err
			}
		}
	}
}

// mendedPageStateTitleSpans is a page state of a page's history
// (pageHistoryPageState, as written) with its broken title spans mended,
// all else as it was; broken says they don't read, mended that they do now.
func mendedPageStateTitleSpans(state []byte) (written []byte, mended, broken bool) {
	const key = `"titleSpans":`
	if !bytes.Contains(state, []byte(key+`"`)) {
		return state, false, false
	}
	kept := struct {
		Title      string `json:"title"`
		TitleSpans string `json:"titleSpans"`
	}{}
	if json.Unmarshal(state, &kept) != nil || kept.TitleSpans == "" || json.Valid([]byte(kept.TitleSpans)) {
		return state, false, false
	}
	spans, ok := mendedTitleSpans(kept.Title, kept.TitleSpans)
	if !ok {
		return state, false, true
	}
	was, wasErr := json.Marshal(kept.TitleSpans)
	now, nowErr := json.Marshal(spans)
	if wasErr != nil || nowErr != nil {
		return state, false, true
	}
	if old := append([]byte(key), was...); bytes.Count(state, old) == 1 {
		return bytes.Replace(state, old, append([]byte(key), now...), 1), true, true
	}
	// Written otherwise than its encoding gives it: the state's parts are
	// kept as they are and its spans put in.
	parts := map[string]json.RawMessage{}
	if json.Unmarshal(state, &parts) != nil {
		return state, false, true
	}
	parts["titleSpans"] = now
	rewritten, err := json.Marshal(parts)
	if err != nil {
		return state, false, true
	}
	return rewritten, true, true
}

// validatePageTitleSpansMended says the tables migration 1020 reads are there.
func validatePageTitleSpansMended(app core.App) error {
	for _, table := range []string{"leafen_pages", "leafen_page_history_checkpoints", "leafen_page_history_events"} {
		if !app.HasTable(table) {
			return fmt.Errorf("page title spans mended: the table %s is missing", table)
		}
	}
	return nil
}
