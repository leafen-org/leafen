package app

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const (
	workspaceExportModeHTML     = "html"
	workspaceExportModeMarkdown = "markdown"
	workspaceExportModePrint    = "print"
)

// workspaceExportPlainHeadings are the headings that hold no blocks on the
// screen's menus, which a page may still show some under.
var workspaceExportPlainHeadings = []string{graphBlockTypeHeading1, graphBlockTypeHeading2, graphBlockTypeHeading3, graphBlockTypeHeading4}

// workspaceExportRenderer writes one page (or row page) of a readable export.
type workspaceExportRenderer struct {
	document *workspaceExportDocument
	mode     string
	from     string
	folder   string
	// page is the page a Markdown file is being written for.
	page string
	// linked are the pages a Markdown file has a page link line for so far
	// (blockMarkdown).
	linked   map[string]bool
	children map[string][]*workspaceExportDocBlock
	// blocks are the blocks being written by ID, to find a block's parents.
	blocks map[string]*workspaceExportDocBlock
	// pages are the blocks of the pages this one's synced copies show from.
	pages    map[string]workspaceExportHeldBlocks
	headings []*workspaceExportDocBlock
	files    *workspaceExportFilePlacer
	// embed is a picture's own bytes as a printable export draws them, one
	// drawn small done without where there are too many (pictureHref).
	embed func(file workspaceExportFileSnapshot, small bool) string
	// embedBytes takes bytes of a printable export's embedding budget, false
	// when they don't fit (embedDrawn).
	embedBytes func(int64) bool
	untitled   string
}

// link is where a page or a row page is in the export, or, for one the
// export leaves out, its page on this server, its ID without dashes as the
// file names write it. A trashed page stays unlinked. One a printed page
// names where the server is known by this computer's own address alone looks
// a link and opens nothing (workspaceExportUnopened): a PDF goes to others,
// whom that address takes nowhere.
func (renderer *workspaceExportRenderer) link(targetID string) string {
	if href := renderer.exportedLink(targetID); href != "" {
		return href
	}
	address := renderer.document.pageAddress(targetID)
	if address != "" && renderer.mode == workspaceExportModePrint && onlyThisComputerOpens(renderer.document.Origin) {
		return workspaceExportUnopened
	}
	return address
}

// workspaceExportUnopened is where a link leads that is drawn as one, its
// words underlined and its page's icon before them, with no address.
const workspaceExportUnopened = "leafen:unopened"

// workspaceExportHrefAttr is a link's address in its <a>.
func workspaceExportHrefAttr(href string) string {
	if href == workspaceExportUnopened {
		return ""
	}
	return ` href="` + workspaceExportEscape(href) + `"`
}

// onlyThisComputerOpens says whether an address leads to this computer's own
// loopback.
func onlyThisComputerOpens(origin string) bool {
	address, err := url.Parse(origin)
	return err == nil && mcpLoopbackHost(address.Host)
}

// pageAddress is a page's or a row page's address on this server, "" for a
// trashed page or without the server's address.
func (document *workspaceExportDocument) pageAddress(targetID string) string {
	if page := document.Pages[targetID]; targetID == "" || document.Origin == "" || page != nil && page.Trashed {
		return ""
	}
	return document.Origin + pagesPagePath(url.PathEscape(workspaceExportNameID(targetID)))
}

// exportedLink is where a page or a row page is in the export, "" for one it
// leaves out.
func (renderer *workspaceExportRenderer) exportedLink(targetID string) string {
	document := renderer.document
	path, anchor := "", ""
	if page := document.Pages[targetID]; page != nil && page.Database != nil && !page.Trashed {
		// A full-page database is its database's file.
		path = page.Database.CSVPath
		if renderer.mode == workspaceExportModeHTML {
			path = workspaceExportDatabaseHTMLPath(path)
		}
	} else if page != nil && page.Path != "" && !page.Trashed {
		path, anchor = page.Path, "#page-"+targetID
	} else if row := document.RowByID[targetID]; row != nil && row.Path != "" {
		path, anchor = row.Path, "#row-"+targetID
	}
	if path == "" {
		return ""
	}
	if renderer.mode == workspaceExportModePrint {
		return anchor
	}
	return workspaceExportRelativeHref(renderer.from, path)
}

// fileHref places a file and links to it. A ZIP that leaves the files out
// links them the same way, pointing at nothing. A printable export, a single
// document, has no file to link to: it draws its pictures (pictureHref) and
// names the rest.
func (renderer *workspaceExportRenderer) fileHref(fileID, _ string) string {
	return renderer.fileHrefIn(fileID, renderer.folder)
}

// fileHrefIn is fileHref for a file placed in folder, the folder of the page
// whose file it is wherever it is written (workspaceExportCellPart.FileFolder).
func (renderer *workspaceExportRenderer) fileHrefIn(fileID, folder string) string {
	file, exists := renderer.document.Files[fileID]
	if !exists || renderer.files == nil || renderer.files.namesOnly {
		return ""
	}
	if renderer.mode == workspaceExportModePrint {
		return ""
	}
	return workspaceExportRelativeHref(renderer.from, renderer.files.place(file, folder))
}

// pictureHref is where a picture the export draws is: its file's place, and
// in a printable export the picture itself, once for each place it is drawn,
// or none when files are left out. One drawn small, as an icon or a cell's
// thumbnail, is done without where the document has too many of them; any
// other that doesn't fit ends the export, saying so (embed).
func (renderer *workspaceExportRenderer) pictureHref(fileID, folder string, small bool) string {
	if renderer.mode != workspaceExportModePrint {
		return renderer.fileHrefIn(fileID, folder)
	}
	file, exists := renderer.document.Files[fileID]
	if !exists || renderer.files == nil || renderer.files.namesOnly || renderer.embed == nil || !renderer.document.Payload.Options.IncludeFiles {
		return ""
	}
	return renderer.embed(file, small)
}

func (renderer *workspaceExportRenderer) runsHTML(runs []workspaceExportTextRun) string {
	return workspaceExportRunsHTML(renderer.document.namedRuns(runs, renderer.linkUntitled()), renderer.link,
		func(pageID string) string { return renderer.pageIconOf(pageID).HTML() }, renderer.document.People)
}

// workspaceExportHeldBlocks are a page's blocks by the block that holds them
// and by ID.
type workspaceExportHeldBlocks struct {
	children map[string][]*workspaceExportDocBlock
	blocks   map[string]*workspaceExportDocBlock
}

func workspaceExportBlocksHeld(blocks []*workspaceExportDocBlock) workspaceExportHeldBlocks {
	held := workspaceExportHeldBlocks{map[string][]*workspaceExportDocBlock{}, map[string]*workspaceExportDocBlock{}}
	for _, block := range blocks {
		held.children[block.ParentID] = append(held.children[block.ParentID], block)
		held.blocks[block.ID] = block
	}
	return held
}

// useBlocks begins a page of these blocks.
func (renderer *workspaceExportRenderer) useBlocks(blocks []*workspaceExportDocBlock) {
	renderer.document.drawn().page()
	held := workspaceExportBlocksHeld(blocks)
	renderer.children, renderer.blocks = held.children, held.blocks
	renderer.pages = map[string]workspaceExportHeldBlocks{}
	renderer.headings = nil
	for _, block := range blocks {
		if strings.Contains(block.Type, "heading_") {
			renderer.headings = append(renderer.headings, block)
		}
	}
}

// workspaceExportBlockColor is a block's color as the export names it in a
// block-color-<color> class and a data-notion-highlight, "" for none.
func workspaceExportBlockColor(block *workspaceExportDocBlock) string {
	return strings.TrimPrefix(workspaceExportColorClass(mapString(block.Content, "color")), "highlight-")
}

// workspaceExportBlockAttrs are a block's id, class and direction as the
// HTML export writes them on a block's element: its ID as
// it is, its class with its color's first (class="" for none), its color's
// data-notion-highlight, and dir="auto".
func workspaceExportBlockAttrs(id, class, color string) string {
	attrs := `id="` + workspaceExportEscape(id) + `" class="`
	if color != "" {
		return attrs + strings.TrimSpace("block-color-"+color+" "+class) + `" data-notion-highlight="` + color + `" dir="auto"`
	}
	return attrs + class + `" dir="auto"`
}

// articleID is the id a page's or a row page's article has: its ID, or in a
// printable
// export, which holds every page and links each by it, its kind before it
// (exportedLink).
func (renderer *workspaceExportRenderer) articleID(kind, id string) string {
	if renderer.mode == workspaceExportModePrint {
		return kind + "-" + id
	}
	return id
}

// listDepth is how many lists of the block's kind hold it right above it,
// which the export marks a bulleted item's disc, circle and square and a
// numbered list's 1, a and i by, however deep
// (parent_chain.go).
func (renderer *workspaceExportRenderer) listDepth(block *workspaceExportDocBlock) int {
	depth := 0
	chain := parentChain[string]{block.ID: {}}
	for parent := renderer.blocks[block.ParentID]; parent != nil && parent.Type == block.Type && chain.climb(parent.ID); parent = renderer.blocks[parent.ParentID] {
		depth++
	}
	return depth
}

// blocksHTML writes blocks in order. Each list item is a list of its own,
// numbered items counting on from the one before; a to-do's text is marked
// done or not. A list item in a color is its list in a box of that color, and an
// item's list in an item of its kind is marked by its depth (listDepth).
//
// What a block holds is written once, here, and handed to the block that
// writes it: written again at each level, blocks held one in another took
// twice as long, and a callout's three times, for every level more.
func (renderer *workspaceExportRenderer) blocksHTML(blocks []*workspaceExportDocBlock) string {
	var builder strings.Builder
	number := 0
	for _, block := range blocks {
		if !renderer.goesOn(block) {
			return ""
		}
		if block.Type == graphBlockTypeNumberedListItem {
			number++
		} else {
			number = 0
		}
		color := workspaceExportBlockColor(block)
		children := ""
		if !renderer.laysOutItsOwn(block) {
			children = renderer.blocksHTML(renderer.children[block.ID])
		}
		list := ""
		switch block.Type {
		case graphBlockTypeBulletedListItem:
			marks := []string{"disc", "circle", "square"}
			list = `<ul ` + workspaceExportListAttrs(block.ID, "bulleted-list", color, "") + `><li style="list-style-type:` +
				marks[renderer.listDepth(block)%len(marks)] + `">` + renderer.runsHTML(block.Runs) + children + "</li></ul>"
		case graphBlockTypeNumberedListItem:
			marks := []string{"1", "a", "i"}
			list = `<ol type="` + marks[renderer.listDepth(block)%len(marks)] + `" ` +
				workspaceExportListAttrs(block.ID, "numbered-list", color, ` start="`+strconv.Itoa(number)+`"`) + "><li>" +
				renderer.runsHTML(block.Runs) + children + "</li></ol>"
		case graphBlockTypeToDo:
			box, checked, state := "off", "", "unchecked"
			if value, _ := block.Content["checked"].(bool); value {
				box, checked, state = "on", ` checked=""`, "checked"
			}
			list = `<ul ` + workspaceExportListAttrs(block.ID, "to-do-list", color, "") + `><li><input type="checkbox" class="checkbox checkbox-` +
				box + `" disabled=""` + checked + `/> <span class="to-do-children-` + state + `">` + renderer.runsHTML(block.Runs) +
				`</span><div class="indented">` + children + "</div></li></ul>"
		default:
			builder.WriteString(renderer.blockHTML(block, children))
			// What a block that takes none holds, or a plain heading, comes
			// after it, as the page shows it (blocksMarkdown).
			if _, leaf := graphLeafBlockTypes[block.Type]; leaf || slices.Contains(workspaceExportPlainHeadings, block.Type) {
				builder.WriteString(children)
			}
			continue
		}
		if color != "" {
			list = `<div data-notion-highlight="` + color + `" dir="auto">` + list + "</div>"
		}
		builder.WriteString(list)
	}
	return builder.String()
}

// workspaceExportListAttrs are a list's attributes: its color's in its class
// with its data-notion-highlight and then any of its own (the box around it
// has the direction), else dir="auto" after its own.
func workspaceExportListAttrs(id, class, color, own string) string {
	if color == "" {
		return `id="` + workspaceExportEscape(id) + `" class="` + class + `"` + own + ` dir="auto"`
	}
	return `id="` + workspaceExportEscape(id) + `" class="block-color-` + color + " " + class + `" data-notion-highlight="` + color + `"` + own
}

// goesOn says whether to write the next block (workspace_export_drawing.go).
func (renderer *workspaceExportRenderer) goesOn(block *workspaceExportDocBlock) bool {
	words := 0
	for _, run := range block.Runs {
		words += len(run.Text) + len(run.Equation)
	}
	return renderer.document.drawn().goesOn(syncedCopyBlockBytes(words, block.Content))
}

// laysOutItsOwn says whether a block writes what it holds itself, in boxes
// of its own: a callout, columns, a table, tabs, and a synced copy, which
// writes its original's.
func (renderer *workspaceExportRenderer) laysOutItsOwn(block *workspaceExportDocBlock) bool {
	switch block.Type {
	case graphBlockTypeCallout, graphBlockTypeColumnList, graphBlockTypeTable, graphBlockTypeTab, graphBlockTypeSyncedBlock:
		return true
	}
	return false
}

// blockHTML writes a block that is no list item, around the blocks it holds:
// its attributes (workspaceExportBlockAttrs);
// a toggle heading a toggle holding its heading, which has the block's ID;
// a toggle's and a toggle heading's blocks indented under it.
func (renderer *workspaceExportRenderer) blockHTML(block *workspaceExportDocBlock, children string) string {
	id := `id="` + workspaceExportEscape(block.ID) + `"`
	color := workspaceExportBlockColor(block)
	attrs := workspaceExportBlockAttrs(block.ID, "", color)
	if block.Type == graphBlockTypeCallout {
		return renderer.calloutHTML(block)
	}
	text := renderer.runsHTML(block.Runs)
	switch block.Type {
	case graphBlockTypeParagraph:
		// An empty one holds a line break, which keeps its line in the
		// page's pre-wrap text, and its blocks are indented inside it (<p
		// …>글<div class="indented">…</div></p>, which a reader closes before the
		// box).
		if text == "" {
			text = "\n"
		}
		return "<p " + attrs + ">" + text + workspaceExportIndented(children) + "</p>"
	case graphBlockTypeHeading1, graphBlockTypeHeading2, graphBlockTypeHeading3, graphBlockTypeHeading4:
		level := block.Type[len(block.Type)-1:]
		return "<h" + level + " " + attrs + ">" + text + "</h" + level + ">"
	case graphBlockTypeToggleHeading1, graphBlockTypeToggleHeading2, graphBlockTypeToggleHeading3, graphBlockTypeToggleHeading4:
		level := block.Type[len(block.Type)-1:]
		box := `<details open="" class=""` + ` dir="auto">`
		if color != "" {
			box = `<details open="" class="block-color-` + color + `" data-notion-highlight="` + color + `" dir="auto">`
		}
		return box + `<summary style="font-weight:600;font-size:` + workspaceExportToggleHeadingSizes[level] +
			`;line-height:1.3;margin:0"><h` + level + " " + id + ` style="display:inline-block">` + text + "</h" + level +
			`></summary><div class="indented">` + children + "</div></details>"
	case graphBlockTypeToggle:
		toggle := strings.Replace(workspaceExportBlockAttrs(block.ID, "toggle", color), ` class=`, ` open="" class=`, 1)
		return "<details " + toggle + "><summary>" + text + `</summary><div class="indented">` + children + "</div></details>"
	case graphBlockTypeQuote:
		return "<blockquote " + attrs + ">" + text + children + "</blockquote>"
	case graphBlockTypeDivider:
		return "<hr " + id + ` dir="auto"/>`
	case graphBlockTypeCode:
		return renderer.codeHTML(block, id)
	case graphBlockTypeEquation:
		expression := workspaceExportEscape(mapString(block.Content, "expression"))
		return `<figure ` + id + ` class="equation" data-notion-equation="` + expression + `" dir="auto"><div class="equation-container"><code>` +
			expression + "</code></div></figure>"
	case graphBlockTypeTable:
		return renderer.tableHTML(block)
	case graphBlockTypeImage, graphBlockTypeVideo, graphBlockTypeAudio, graphBlockTypePDF, graphBlockTypeFile,
		graphBlockTypeEmbed, graphBlockTypeBookmark, graphBlockTypeLinkPreview:
		return renderer.mediaHTML(block, id)
	case graphBlockTypeChildPage, graphBlockTypeLinkToPage:
		return renderer.pageLinkHTML(block)
	case graphBlockTypeInlineDatabase, graphBlockTypeChildDatabase:
		if container := renderer.document.ByBlock[block.ID]; container != nil {
			return renderer.containerHTML(container)
		}
		return renderer.pageLinkHTML(block)
	case graphBlockTypeColumnList:
		return renderer.columnListHTML(block)
	case graphBlockTypeSyncedBlock:
		// A copy of a page's body is its page's link alone (workspace_export_synced_page.go).
		if page := syncedCopyPage(block.Content); page != "" {
			return renderer.pageLinkHTML(syncedPageLinkBlock(block, page))
		}
		return `<div ` + id + ` class="synced-block">` + renderer.syncedHTML(block) + "</div>"
	case graphBlockTypeTab:
		var tabs strings.Builder
		for _, label := range renderer.children[block.ID] {
			held := renderer.blocksHTML(renderer.children[label.ID])
			if !renderer.goesOn(label) {
				break
			}
			tabs.WriteString(`<section class="tab"><h4 class="tab-label">` +
				workspaceExportEscape(strings.TrimSpace(mapString(label.Content, "icon")+" ")) + renderer.runsHTML(label.Runs) +
				"</h4>" + held + "</section>")
		}
		return `<div ` + id + ` class="tabs">` + tabs.String() + "</div>"
	case graphBlockTypeButton:
		// The name the button shows, as the editor stores it.
		label := mapString(block.Content, "label")
		if label == "" {
			label = mapString(block.Content, "buttonLabel")
		}
		return `<p ` + id + ` class="button"><span>` + workspaceExportEscape(label) + "</span></p>"
	case graphBlockTypeTemplate:
		return `<div ` + id + ` class="template"><p>` + text + "</p>" + children + "</div>"
	case graphBlockTypeTableOfContents:
		return renderer.tableOfContentsHTML(block.ID, mapString(block.Content, "color"))
	case graphBlockTypeBreadcrumb:
		return `<p ` + id + ` class="breadcrumb">` + renderer.breadcrumbHTML(block.PageID) + "</p>"
	case graphBlockTypeColumn:
		// A column out of any list (its list's columns are written with it,
		// columnListHTML) is a column of the whole width around its blocks.
		return `<div ` + id + ` style="width:100%" class="column" data-notion-column-ratio="1" dir="auto">` + children + "</div>"
	default:
		return "<p " + attrs + ">" + text + "</p>" + children
	}
}

// workspaceExportPageIDAttr names the page a link leads to, in the
// attribute the Notion export format gives it; the workspace's
// (data-notion-space-id) is left out.
func workspaceExportPageIDAttr(pageID string) string {
	if pageID == "" {
		return ""
	}
	return ` data-notion-page-id="` + workspaceExportEscape(pageID) + `"`
}

func workspaceExportIndented(children string) string {
	if children == "" {
		return ""
	}
	return `<div class="indented">` + children + "</div>"
}

// pageTitle is the title a page link names its page by: the export's page or
// database page, or one it leaves out as its exporter reads it now, as a
// mention of it is named (a link to a page outside the
// export "[w766 밖](https://app.notion.com/p/…)"), else the title the link
// was given.
func (renderer *workspaceExportRenderer) pageTitle(pageID string, fallback string) string {
	if page := renderer.document.Pages[pageID]; page != nil {
		// A full-page database is linked as its database is, an unnamed one
		// by the untitled name in Markdown too ("[제목
		// 없음](…제목%20없음%20〈id〉.csv)").
		if page.Database != nil {
			return workspaceExportTitle(page.Title, renderer.untitled)
		}
		return workspaceExportTitle(page.Title, renderer.linkUntitled())
	}
	if row := renderer.document.RowByID[pageID]; row != nil {
		return workspaceExportTitle(row.Title, renderer.linkUntitled())
	}
	if pageID != "" && renderer.document.names != nil {
		if title, named := renderer.document.names.page(pageID); named {
			return workspaceExportTitle(title, renderer.linkUntitled())
		}
	}
	return workspaceExportTitle(fallback, renderer.linkUntitled())
}

// linkUntitled is the words a link to a page without a title shows: none in
// Markdown, the untitled name in HTML ("[](…)" and "<a …>제목 없음</a>").
func (renderer *workspaceExportRenderer) linkUntitled() string {
	if renderer.mode == workspaceExportModeMarkdown {
		return ""
	}
	return renderer.untitled
}

// linkTitle is a page link's or a sub-page's words: its page's title, or
// for one closed to the exporter "사용 권한 없음" (graphBlockAsRead).
func (renderer *workspaceExportRenderer) linkTitle(block *workspaceExportDocBlock, target string) string {
	if unavailable, _ := block.Content[publicPageLinkUnavailableKey].(bool); unavailable {
		return closedMentionLabel(renderer.document.Language)
	}
	return renderer.pageTitle(target, mapString(block.Content, "childPageTitle"))
}

// pageLinkHref is where a page link or sub-page leads, "" for one naming a
// page closed to the exporter, which says so without its page's address,
// as a mention of it does (workspace_export_document_mention_names.go).
func (renderer *workspaceExportRenderer) pageLinkHref(block *workspaceExportDocBlock, target string) string {
	if unavailable, _ := block.Content[publicPageLinkUnavailableKey].(bool); unavailable {
		return ""
	}
	return renderer.link(target)
}

// workspaceExportTitle is a title as a link, a mention, a table's title
// cell or a file's <title> names its page or database: as written, its
// spaces too, and untitled for none (a title of spaces "[   ]" and "<a
// …>   </a>", " 앞뒤 " as it is). A page's own heading is written apart
// (markdownFile, headerHTML).
func workspaceExportTitle(title, untitled string) string {
	if title == "" {
		return untitled
	}
	return title
}

// pageLinkTarget is the page a sub-page's line or a page link names: its
// page, or for a link to a database on a page of its own, that page, which
// the export links as it does the database's sub-page line; for a link to a
// comment, the page it is on.
func (renderer *workspaceExportRenderer) pageLinkTarget(block *workspaceExportDocBlock) string {
	if target := mapString(block.Content, "childPageId"); target != "" {
		return target
	}
	if container := renderer.document.Containers[mapString(block.Content, "databaseContainerId")]; container != nil {
		if page := renderer.document.Pages[container.PageID]; page != nil && page.Kind == pageKindDatabase {
			return page.ID
		}
	}
	if commentID := mapString(block.Content, "commentId"); commentID != "" {
		return renderer.document.commentPage(commentID)
	}
	return ""
}

// commentPage is the page or database page holding a comment, "" for one the
// export doesn't hold.
func (document *workspaceExportDocument) commentPage(commentID string) string {
	for pageID, comments := range document.Comments {
		for _, comment := range comments {
			if comment.ID == commentID {
				return cmp.Or(comment.RowID, pageID)
			}
		}
	}
	return ""
}

// pageLinkHTML writes a sub-page's line or a page link as a figure named by
// the page it leads to — a sub-page, a link to a page, to a database page
// and to a database alike (id="〈the page's ID〉", the same twice for a page
// linked twice);
// one leading nowhere it may name is named by its own block. Its link names
// the page in data-notion-page-id (workspaceExportPageIDAttr) and shows its
// icon before its title (workspaceExportIcon).
func (renderer *workspaceExportRenderer) pageLinkHTML(block *workspaceExportDocBlock) string {
	target := renderer.pageLinkTarget(block)
	if (target == "" && mapString(block.Content, "childPageTitle") == "") || renderer.subPageLeftBehind(block, target) {
		return ""
	}
	figure := target
	if unavailable, _ := block.Content[publicPageLinkUnavailableKey].(bool); unavailable || figure == "" {
		figure = block.ID
	}
	title := workspaceExportEscape(renderer.linkTitle(block, target))
	icon := renderer.pageIconOf(target).HTML()
	if href := renderer.pageLinkHref(block, target); href != "" {
		title = `<a` + workspaceExportHrefAttr(href) + workspaceExportPageIDAttr(target) + `>` + icon + title + "</a>"
	} else {
		title = icon + title
	}
	return `<figure id="` + workspaceExportEscape(figure) + `" class="link-to-page">` + title + "</figure>"
}

// subPageLeftBehind is a sub-page's line whose page went while the export ran:
// the export took the line, then found no page, so nothing of it is left to say.
func (renderer *workspaceExportRenderer) subPageLeftBehind(block *workspaceExportDocBlock, target string) bool {
	return block.Type == graphBlockTypeChildPage && target != "" && mapString(block.Content, "childPageTitle") == "" &&
		renderer.exportedLink(target) == "" && renderer.document.Pages[target] == nil
}
