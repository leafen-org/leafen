package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The check's differences and the properties a plan moved aside as they are
// told. The check keeps with each difference what it speaks of (about: the
// page or row to look at, the pages it names, the cells whose values it says,
// the properties it names, and the data sources a computed value reads), and
// a difference is told in words only where all of that is open to those who
// hear it (notion_migration_told.go). Otherwise it is closed: it says what
// kind it is and why, and the report points at its row. A difference that
// says nothing of what it speaks of — a kind added without it, or one a check
// kept before checks did — is closed too, so nothing is told for want of
// asking; a view's still says which view it is and how many, which its ID tells
// where to ask of.

// toldTo is a copy of the check for those who hear it: every difference
// stands, those closed to them without their words.
func (verify notionMigrationVerify) toldTo(hearing *notionMigrationHearing) notionMigrationVerify {
	pageIDs := []string{}
	for _, difference := range verify.Remaining {
		if about := difference.About; about != nil {
			pageIDs = append(append(pageIDs, about.Page), about.Pages...)
		} else if !difference.ofView() {
			pageIDs = append(pageIDs, difference.ID)
		}
	}
	hearing.expect(pageIDs)
	told := make([]notionMigrationVerifyDifference, 0, len(verify.Remaining))
	for _, difference := range verify.Remaining {
		told = append(told, difference.toldTo(hearing))
	}
	verify.Remaining = told
	return verify
}

// speaksOf is what a difference is about, and whether that is all of it: one
// kept before checks kept it has its row or view still.
func (difference notionMigrationVerifyDifference) speaksOf(hearing *notionMigrationHearing) (about *notionMigrationVerifyAbout, whole bool) {
	switch {
	case difference.About != nil:
		return difference.About, true
	case difference.ofView():
		// All but the names of the properties it is grouped by.
		return hearing.view(difference.ID), difference.Setting != notionMigrationVerifySettingGroup
	case difference.Kind == notionMigrationVerifyKindCell || difference.Kind == notionMigrationVerifyKindRelation:
		return &notionMigrationVerifyAbout{Page: difference.ID}, false
	}
	return nil, false
}

// view is what a view's difference names, by the view's ID.
func (hearing *notionMigrationHearing) view(viewID string) *notionMigrationVerifyAbout {
	var holder, source string
	_, err := queryRow(hearing.app.DB().NewQuery(`
		SELECT [[view]].[[page_id]], COALESCE([[source]].[[page_id]], '') FROM {{leafen_database_views}} AS [[view]]
		LEFT JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]]=[[view]].[[data_source_id]] WHERE [[view]].[[id]]={:id}
	`).Bind(dbx.Params{"id": viewID}), &holder, &source)
	if hearing.failed(err) {
		return nil
	}
	return notionMigrationVerifyPageNamed(holder, source)
}

func (difference notionMigrationVerifyDifference) toldTo(hearing *notionMigrationHearing) notionMigrationVerifyDifference {
	about, whole := difference.speaksOf(hearing)
	asked := difference.About != nil
	difference.About, difference.Closed = nil, about == nil || !whole || !about.openTo(hearing)
	if hearing.onReport && about != nil {
		difference.About = &notionMigrationVerifyAbout{Page: about.Page}
	}
	if difference.Closed {
		// A view keeps its name where only a property it is shown by is closed.
		if about == nil || !difference.ofView() || !about.pagesOpen(hearing) {
			difference.Title = ""
		}
		difference.Notion, difference.Leafen, difference.Dropped = "", "", nil
		return difference
	}
	dropped := slices.Clone(difference.Dropped)
	for index, part := range dropped {
		closed := !asked || slices.ContainsFunc(part.Properties, func(id string) bool { _, values := hearing.property(id); return !values })
		if part.Properties = nil; closed {
			part = notionMigrationVerifyDropped{Setting: part.Setting, Why: part.Why, Closed: true}
		}
		dropped[index] = part
	}
	difference.Dropped = dropped
	return difference
}

func (about notionMigrationVerifyAbout) openTo(hearing *notionMigrationHearing) bool {
	closed := !about.pagesOpen(hearing) ||
		slices.ContainsFunc(about.Cells, func(cell notionMigrationVerifyCellAbout) bool { return !hearing.cell(cell.RowID, cell.PropertyID) }) ||
		slices.ContainsFunc(about.Names, func(id string) bool { name, _ := hearing.property(id); return !name }) ||
		slices.ContainsFunc(about.Sources, func(id string) bool { return !hearing.sourceRows(id) })
	return !closed
}

func (about notionMigrationVerifyAbout) pagesOpen(hearing *notionMigrationHearing) bool {
	return !slices.ContainsFunc(about.Pages, func(id string) bool { return !hearing.page(id) })
}

func (difference notionMigrationVerifyDifference) ofView() bool {
	return difference.Kind == notionMigrationVerifyKindView || difference.Kind == notionMigrationVerifyKindLinkedView
}

// notionMigrationVerifyRowNamed is what a difference that names a row and one
// of its properties speaks of.
func notionMigrationVerifyRowNamed(rowID, propertyID string, pages ...string) *notionMigrationVerifyAbout {
	return &notionMigrationVerifyAbout{Page: rowID, Pages: pages, Cells: []notionMigrationVerifyCellAbout{{RowID: rowID, PropertyID: propertyID}}}
}

// notionMigrationVerifyPageNamed is what one that names pages alone speaks
// of, the first of them the page to look at.
func notionMigrationVerifyPageNamed(pages ...string) *notionMigrationVerifyAbout {
	pages = slices.DeleteFunc(slices.Clone(pages), func(id string) bool { return id == "" })
	if len(pages) == 0 {
		return nil
	}
	return &notionMigrationVerifyAbout{Page: pages[0], Pages: slices.Compact(pages)}
}

// pointed is whether the report says a difference by its page alone.
func (difference notionMigrationVerifyDifference) pointed() bool {
	return difference.Closed && difference.Title == "" && difference.About != nil && difference.About.Page != ""
}
