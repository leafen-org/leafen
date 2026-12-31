package app

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Documents brought in together link one another as the files they were did:
// by the other's place beside them ([Table](Table.csv), [Note](../Folder/Note%201.md)).
// A person's ZIP is read by the screen, which writes each such link as the
// mention of the page the other becomes before it sends the text
// (web lib/importReferences.ts, archiveImportPlan.ts). An agent sends the text
// as it is, and its links stayed as words between brackets; so what is left of
// them is read here, by the same rules, as a document goes in: an address with
// no scheme, against the document's own folder, its escapes read, a page of an
// HTML export's database its CSV, a CSV's cells naming a page by the path
// after its name. A Markdown document's are asked for where its links are read
// (workspaceImportMarkdownReader.link), so what stands in code, in HTML or in
// a picture is never one. One that names nothing of the batch stays as it was.

// workspaceImportBatchLinks finds a batch's documents by their places. It is
// one turn's: read once, and only for a document that has such a link.
type workspaceImportBatchLinks struct {
	app   core.App
	jobID string
	// places are the items' paths by position, pages the page IDs by path, ""
	// for a path of more than one.
	places map[int]string
	pages  map[string]string
}

var (
	workspaceImportSchemePattern       = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	workspaceImportHTMLNamePattern     = regexp.MustCompile(`(?i)\.html?$`)
	workspaceImportDocumentNamePattern = regexp.MustCompile(`(?i)\.(?:md|markdown|mdx|txt|html?|docx?|csv|tsv|xlsx?)$`)
	// A cell's page: its file's path after its name (web lib/csvPageMentions.ts).
	workspaceImportCellPagePattern = regexp.MustCompile(` \(([^()\s]+?\.(?:md|html?))\)`)
	workspaceImportExportIDPattern = regexp.MustCompile(
		`(?i)\s+(?:[0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[a-z0-9]{15})$`)
)

// read finds where the batch's items stand. The tree says it: an item is in
// the one it is under by the last part of its name, or its title where it has
// none; what is under a document is in the folder of its name, as an export
// keeps a page's sub-pages. One under nothing stands where its name says, a
// path too. A place two items share names neither.
func (links *workspaceImportBatchLinks) read() error {
	if links.places != nil {
		return nil
	}
	items := []struct {
		Position       int    `db:"position"`
		ParentPosition int    `db:"parent_position"`
		Kind           string `db:"kind"`
		Name           string `db:"name"`
		Title          string `db:"title"`
		PageID         string `db:"page_id"`
	}{}
	if err := links.app.DB().NewQuery(`
		SELECT [[position]], [[parent_position]], [[kind]], [[name]], [[title]], [[page_id]]
		FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[kind]] <> 'skipped' ORDER BY [[position]]
	`).Bind(dbx.Params{"jobId": links.jobID}).All(&items); err != nil {
		return err
	}
	places, folders, pages := make(map[int]string, len(items)), make(map[int]string, len(items)), make(map[string]string, len(items))
	for _, item := range items {
		place := strings.Trim(path.Clean("/"+strings.TrimSpace(composedText(item.Name))), "/")
		if place == "" {
			place = strings.ReplaceAll(composedText(item.Title), "/", " ")
		}
		if folder, under := folders[item.ParentPosition]; under {
			place = folder + "/" + path.Base(place)
		}
		places[item.Position], folders[item.Position] = place, place
		if item.Kind == workspaceImportBatchItemKindFolder {
			continue
		}
		folders[item.Position] = workspaceImportDocumentNamePattern.ReplaceAllString(place, "")
		if _, taken := pages[place]; taken {
			pages[place] = ""
			continue
		}
		pages[place] = item.PageID
	}
	links.places, links.pages = places, pages
	return nil
}

// at is the page a relative address names from a folder of the batch, or "".
func (links *workspaceImportBatchLinks) at(directory, href string) string {
	if href = strings.TrimSpace(href); workspaceImportSchemePattern.MatchString(href) || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "//") {
		return ""
	}
	place, _, _ := strings.Cut(href, "#")
	place, _, _ = strings.Cut(place, "?")
	if read, err := url.PathUnescape(place); err == nil {
		place = read
	}
	if place == "" {
		return ""
	}
	if !strings.HasPrefix(place, "/") {
		place = directory + "/" + place
	}
	parts := []string{}
	for part := range strings.SplitSeq(composedText(place), "/") {
		switch {
		case part == "" || part == ".":
		case part != "..":
			parts = append(parts, part)
		case len(parts) == 0:
			return "" // Out of the batch.
		default:
			parts = parts[:len(parts)-1]
		}
	}
	place = strings.Join(parts, "/")
	if pageID := links.pages[place]; pageID != "" {
		return pageID
	}
	if workspaceImportHTMLNamePattern.MatchString(place) {
		if pageID := links.pages[workspaceImportHTMLNamePattern.ReplaceAllString(place, ".csv")]; pageID != "" {
			return pageID
		}
	}
	// An item declared by its title alone has no extension.
	return links.pages[workspaceImportDocumentNamePattern.ReplaceAllString(place, "")]
}

// linked gives a document what finds the batch's others by its links: a CSV's
// text with the pages its cells name, and for a Markdown document's reader,
// the page an address names from its folder. A CSV those would make longer
// than a document may be goes in as it came.
func (links *workspaceImportBatchLinks) linked(item storedWorkspaceImportBatchItem, text string) (string, func(href string) string, error) {
	csv := item.Format == workspaceImportFormatCSV
	if csv && !workspaceImportCellPagePattern.MatchString(text) || !csv && !strings.Contains(text, "]") {
		return text, nil, nil
	}
	if err := links.read(); err != nil {
		return "", nil, err
	}
	directory := path.Dir("/" + links.places[item.Position])
	if !csv {
		return text, func(href string) string { return links.at(directory, href) }, nil
	}
	if written := links.cells(directory, text); len(written) <= workspaceImportRawTextBytes {
		text = written
	}
	return text, nil, nil
}

// cells writes the pages a CSV's cells name. An export names each by its path
// from the export's top, above the CSV's own folder.
func (links *workspaceImportBatchLinks) cells(directory, text string) string {
	written, at := strings.Builder{}, 0
	for _, match := range workspaceImportCellPagePattern.FindAllStringSubmatchIndex(text, -1) {
		href := text[match[2]:match[3]]
		name := path.Base(href)
		if read, err := url.PathUnescape(name); err == nil {
			name = path.Base(read)
		}
		name = strings.TrimSpace(workspaceImportExportIDPattern.ReplaceAllString(strings.TrimSuffix(name, path.Ext(name)), ""))
		start := match[0] - len(name)
		if name == "" || start < at || composedText(text[start:match[0]]) != composedText(name) {
			continue
		}
		pageID := links.at(directory, href)
		for above := directory; pageID == "" && above != "/"; {
			above = path.Dir(above)
			pageID = links.at(above, href)
		}
		if pageID == "" {
			continue
		}
		written.WriteString(text[at:start])
		written.WriteString("[" + workspaceImportBracketEscapes.Replace(name) + "](" + workspaceImportPageReference + pageID + ")")
		at = match[1]
	}
	written.WriteString(text[at:])
	return written.String()
}

var workspaceImportBracketEscapes = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)
