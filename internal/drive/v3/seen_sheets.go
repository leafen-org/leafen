package v3

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/pdfpages"
)

// A workbook's pages for someone who may see it and not take it are its
// sheets, as the original shows such a person a workbook: a tab for each,
// in its order, the one it opened at chosen, and each sheet's table drawn
// with its row and column heads (seen_office.go draws nothing; the editor
// that gives the pages does). The editor gives, beside the PDF, each sheet's
// name and how many of the PDF's pages, one after another, hold it
// ("sheets":[{"name":…,"pages":…,"active":true}], seen_given.go); a hidden sheet isn't
// among them. A sheet its pages stop short of — past the most rows, columns
// or pages the editor draws — says how many rows and columns it has
// ("cut":{"rows":…,"columns":…}), which the preview says under its tab. As
// the original's preview shows every sheet of a workbook, a workbook may give
// as many sheets as its pages can hold; where its pages stop short of its
// sheets the cut says how many it has ("cut":{"sheets":…}), which the preview
// says over them. The pages' answer then carries the sheets with the page
// each starts at.

// pageSheet is a sheet of a workbook's given pages.
type pageSheet struct {
	Name   string    `json:"name"`
	Pages  int       `json:"pages"`
	Active bool      `json:"active,omitempty"`
	Cut    *sheetCut `json:"cut,omitempty"`
}

// sheetCut is how many rows and columns a sheet has that its pages show only
// the first part of.
type sheetCut struct {
	Rows    int `json:"rows"`
	Columns int `json:"columns"`
}

// A sheet has at most as many rows and columns as a workbook's format holds.
const (
	sheetRowsMost    = 1 << 20
	sheetColumnsMost = 1 << 14
)

// A workbook gives at most as many sheets as its pages can hold, each sheet a
// page at least.
const (
	sheetsMost    = pdfpages.PagesMost
	sheetNameMost = 100
)

// readSheets reads the sheets a workbook's pages are given with, "" for
// none; it refuses what it can't take.
func readSheets(text string) ([]pageSheet, error) {
	if text == "" {
		return nil, nil
	}
	var sheets []pageSheet
	if err := json.Unmarshal([]byte(text), &sheets); err != nil || len(sheets) == 0 || len(sheets) > sheetsMost {
		return nil, invalid("sheets is a list of from one to " + itoa(sheetsMost) + " sheets, each a name and its number of pages.")
	}
	active := 0
	for _, sheet := range sheets {
		name := strings.TrimSpace(sheet.Name)
		if name == "" || utf8.RuneCountInString(name) > sheetNameMost || sheet.Pages < 1 {
			return nil, invalid("A sheet has a name of at most 100 characters and one page or more.")
		}
		if cut := sheet.Cut; cut != nil && (cut.Rows < 1 || cut.Columns < 1 || cut.Rows > sheetRowsMost || cut.Columns > sheetColumnsMost) {
			return nil, invalid("A sheet's cut is its rows and columns, as many as a workbook holds.")
		}
		if sheet.Active {
			active++
		}
	}
	if active > 1 {
		return nil, invalid("One sheet at most is the one it opened at.")
	}
	return sheets, nil
}

// sheetsPages is how many pages the sheets hold together.
func sheetsPages(sheets []pageSheet) int {
	sum := 0
	for _, sheet := range sheets {
		sum += sheet.Pages
	}
	return sum
}

// sheetsShown are a version's sheets as the pages' answer gives them, each
// with the page it starts at (from 1); none for a file given no sheets.
func (api *API) sheetsShown(ctx context.Context, item *file) ([]map[string]any, error) {
	if item.MimeType != officeTypes[".xlsx"] || !item.HeadRevision.Valid {
		return nil, nil
	}
	var text string
	err := api.store.DB().QueryRowContext(ctx, `SELECT sheets FROM seen_pages WHERE file_id = ? AND revision_id = ?`, item.ID, item.HeadRevision.String).Scan(&text)
	if err != nil || text == "" {
		return nil, nil
	}
	var sheets []pageSheet
	if json.Unmarshal([]byte(text), &sheets) != nil {
		return nil, nil
	}
	shown, first := make([]map[string]any, 0, len(sheets)), 1
	for _, sheet := range sheets {
		one := map[string]any{"name": sheet.Name, "firstPage": first, "pages": sheet.Pages}
		if sheet.Active {
			one["active"] = true
		}
		if sheet.Cut != nil {
			one["cut"] = map[string]int{"rows": sheet.Cut.Rows, "columns": sheet.Cut.Columns}
		}
		shown = append(shown, one)
		first += sheet.Pages
	}
	return shown, nil
}

// pagesAll is how many pages a document has, or how many sheets a workbook
// has, that its given pages stop short of, 0 where they hold all of it or it
// is no editor's.
func (api *API) pagesAll(ctx context.Context, item *file) int {
	if !officeKinds[item.MimeType] || !item.HeadRevision.Valid {
		return 0
	}
	all := 0
	_ = api.store.DB().QueryRowContext(ctx, `SELECT pages_all FROM seen_pages WHERE file_id = ? AND revision_id = ?`, item.ID, item.HeadRevision.String).Scan(&all)
	return all
}
