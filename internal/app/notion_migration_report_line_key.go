package app

import (
	"cmp"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A line of a migration's report is the same line whether the run wrote it
// or its page reads it back (2026-11-17: once a page and a template the
// source no longer gave came back, their lines stayed on the report as if a
// person had written them, the heading above them gone): the run writes a
// mention as <mention-page url="ID"/>, and the page reads it back as
// <mention url="/p/ID">its title</mention>, or, for the page that holds a
// full-page database, as the database's <mention url="/p/…" type="database">;
// and the page reads words back with Markdown's escapes (\[, \*, \|). The
// report's merge (notion_migration_report_merge.go) compares lines by what
// they say: each mention by the page it names, words without their escapes.
// A report written before it wrote the source's words as words
// (notion_migration_report_words.go) holds an address-like name bare, which
// the page reads back as a link to that name, "[notes.md](http://notes.md)":
// such a link says its words, so a run again finds the line as the run's.
// A place the report opens at its block (notionMigrationLossPlaceLine) is
// written [words](/p/ID#block-ID) and read back at this server's full
// address, …/pages/ID#ID: it is compared by the page and the block it names.

var (
	notionMigrationReportWrittenMention = regexp.MustCompile(`<mention-page url="([^"]*)"\s*/>`)
	notionMigrationReportReadMention    = regexp.MustCompile(
		`<mention url="([^"]*)"(?:\s+[A-Za-z][A-Za-z-]*="[^"]*")*\s*(?:/>|>(?:\\.|[^\\])*?</mention>)`)
	notionMigrationReportEscape   = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")
	notionMigrationReportReadLink = regexp.MustCompile(`\[((?:\\.|[^\\\]])*)\]\(([^()\s]*)\)`)
)

// notionMigrationReportLinkWords is a line with each link the page made of
// words written bare as those words.
func notionMigrationReportLinkWords(line string) string {
	return notionMigrationReportReadLink.ReplaceAllStringFunc(line, func(link string) string {
		found := notionMigrationReportReadLink.FindStringSubmatch(link)
		words := notionMigrationReportEscape.ReplaceAllString(found[1], "$1")
		for _, scheme := range []string{"http://", "https://", "mailto:", ""} {
			if found[2] == scheme+words {
				return found[1]
			}
		}
		return link
	})
}

// notionMigrationReportPlaceLinks is a line with each link to a block here
// saying its words, its page and that block, however its address is written;
// page is the page an address names.
func notionMigrationReportPlaceLinks(line string, page func(string) string) string {
	return notionMigrationReportReadLink.ReplaceAllStringFunc(line, func(link string) string {
		found := notionMigrationReportReadLink.FindStringSubmatch(link)
		address, block, anchored := strings.Cut(found[2], "#")
		if !anchored || pagesPageIndex(address) < 0 {
			return link
		}
		return found[1] + "\x00place:" + page(address) + "#" + canonicalNotionID(strings.TrimPrefix(block, "block-")) + "\x00"
	})
}

// notionMigrationReportLineKeys says what a report's line says, as the
// merge compares it.
func notionMigrationReportLineKeys(app core.App) func(string) string {
	pages := map[string]string{}
	// The page a mention names: a database's, the page that holds it.
	page := func(address string) string {
		id := address
		if at := pagesPageIndex(address); at >= 0 {
			id = id[at:]
		}
		if at := strings.IndexAny(id, "#?"); at >= 0 {
			id = id[:at]
		}
		id = canonicalNotionID(id)
		if known, found := pages[id]; found {
			return known
		}
		holder := ""
		// One no database answers to is a page's.
		// dropped read: how the report's merge compares lines only; unread, the
		// mention is compared by its own ID, as a page's.
		_, _ = queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_containers}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": id}), &holder)
		pages[id] = cmp.Or(holder, id)
		return pages[id]
	}
	named := func(pattern *regexp.Regexp, line string) string {
		out, last := strings.Builder{}, 0
		for _, found := range pattern.FindAllStringSubmatchIndex(line, -1) {
			out.WriteString(line[last:found[0]])
			out.WriteString("\x00mention:" + page(line[found[2]:found[3]]) + "\x00")
			last = found[1]
		}
		out.WriteString(line[last:])
		return out.String()
	}
	return func(line string) string {
		if strings.Contains(line, "<mention") {
			line = named(notionMigrationReportReadMention, named(notionMigrationReportWrittenMention, line))
		}
		if strings.Contains(line, "](") {
			line = notionMigrationReportPlaceLinks(notionMigrationReportLinkWords(line), page)
		}
		if strings.Contains(line, `\`) {
			line = notionMigrationReportEscape.ReplaceAllString(line, "$1")
		}
		return line
	}
}
