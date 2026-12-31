package app

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/reearth/ygo/crdt"

	"leafen.org/leafen/internal/bringin"
)

// A line of what is shared is an archive's (workspace_export_archive_v2.go)
// with less in it: what its reader sees, as it stands. Its words are written
// out (text, docs/bundle.md) rather than as the page's document, which keeps
// what was deleted; a step that sends has its kind alone; a title, a database
// or a page that doesn't go is named nowhere; and a link to this server goes to
// the page if that goes, or is no link.

// takenLines writes the lines.
type takenLines struct {
	*takenPages
	held   *takenHeld
	people *takenPeople
	// settings are of what the settings that go may say.
	settings *takenSettings
	// ours are this server's addresses.
	ours map[string]bool
	// texts are the words of the page whose blocks came last.
	texts   *crdt.Doc
	textsOf string
	root    *workspaceExportDatabaseArchiveRoot
	emails  map[string]bool
	shut    map[bringin.HeldWhat]int
	// opened puts what came in shut and was opened here as what it is, as
	// anything else of the page goes; what is shut still goes with none of it
	// (held_things_archive.go).
	opened *heldLeaving
}

func (taken *takenPages) lines(held *takenHeld, people *takenPeople) (*takenLines, error) {
	lines := &takenLines{takenPages: taken, held: held, people: people, ours: serverOwnAddresses(taken.server),
		emails: map[string]bool{}, shut: map[bringin.HeldWhat]int{}, opened: heldForShare(taken.app, taken.workspaceID())}
	taken.access.closes = taken.closer(held)
	lines.settings = taken.settingsOf(held)
	var err error
	lines.root, err = loadWorkspaceExportDatabaseArchiveRoot(taken.app, taken.job, taken.payload, taken.access.closes)
	return lines, err
}

// each gives each line that goes, in the order of an archive's.
func (lines *takenLines) each(give func(workspaceExportInventoryItem) error) error {
	err := lines.takenPages.each(func(items []workspaceExportInventoryItem) error {
		suggested, err := lines.suggested(items)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := takenPlain(item.Value); err != nil {
				return err
			}
			if err := lines.opened.line(item); err != nil {
				return err
			}
			if _, left := suggested[mapString(item.Value, "id")]; left && isTakenBlock(item.Kind) {
				continue
			}
			if goes, err := lines.goes(item); err != nil {
				return err
			} else if !goes {
				continue
			}
			lines.root.rewrite(item)
			if err := give(lines.settled(item)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, item := range lines.root.shown(0) {
		if err := takenPlain(item.Value); err != nil {
			return err
		}
		if err := give(lines.settled(item)); err != nil {
			return err
		}
	}
	return nil
}

// takenPlain puts every value of a line in the shapes JSON reads as, the ones
// each step after looks for: a value of a type of its own would pass them by.
func takenPlain(value map[string]any) error {
	for key, held := range value {
		plain, err := takenPlainOf(held)
		if err != nil {
			return err
		}
		value[key] = plain
	}
	return nil
}

func takenPlainOf(value any) (any, error) {
	switch typed := value.(type) {
	case nil, bool, string, float64:
		return value, nil
	case map[string]any:
		return typed, takenPlain(typed)
	case []any:
		for index, item := range typed {
			plain, err := takenPlainOf(item)
			if err != nil {
				return nil, err
			}
			typed[index] = plain
		}
		return typed, nil
	}
	var plain any
	err := workspaceExportAsJSON(value, &plain)
	return plain, err
}

func isTakenBlock(kind string) bool {
	return kind == workspaceExportItemBlock || kind == workspaceExportItemRowPageBlock
}

// suggested are the blocks of a window no one has accepted yet.
func (lines *takenLines) suggested(items []workspaceExportInventoryItem) (map[string]struct{}, error) {
	ids := []string{}
	for _, item := range items {
		if isTakenBlock(item.Kind) {
			ids = append(ids, mapString(item.Value, "id"))
		}
	}
	return blocksInSuggestions(lines.app, ids)
}

// goes is whether a line does, and makes it what its reader sees.
func (lines *takenLines) goes(item workspaceExportInventoryItem) (bool, error) {
	if !lines.stands(item) {
		return false, nil
	}
	if item.Kind == workspaceExportItemBlock {
		if err := lines.withWords(item.Value); err != nil {
			return false, err
		}
	}
	lines.relatedRows(item)
	if keep, err := lines.held.links.keep(item); err != nil || !keep {
		return false, err
	}
	if keep, err := lines.access.keep(item); err != nil || !keep {
		return false, err
	}
	if err := lines.access.mentionsAsRead(item); err != nil {
		return false, err
	}
	if item.Kind == workspaceExportItemDatabaseAutomation && lines.settings.uses(item.Value["trigger"]) {
		return false, nil
	}
	if lines.settings.withoutSteps(item.Value) && item.Kind == workspaceExportItemDatabaseAutomation {
		return false, nil
	}
	switch item.Kind {
	case workspaceExportItemProperty:
		lines.settings.property(item.Value)
	case workspaceExportItemBlock, workspaceExportItemRowPageBlock:
		content, _ := item.Value["content"].(map[string]any)
		standingBlockContent(content)
		if lines.published() {
			if unnamed, err := siteCopyUnnamed(lines.app, lines.site.SourcePublicLinkID, []string{mapString(item.Value, "pageId")}); err != nil {
				return false, err
			} else if unnamed[mapString(item.Value, "pageId")] {
				delete(content, "generatedPageTitle")
			}
		}
	case workspaceExportItemPage:
		if lines.published() && mapString(item.Value, "id") != lines.scope.PageID {
			if unnamed, err := siteCopyUnnamed(lines.app, lines.site.SourcePublicLinkID, []string{mapString(item.Value, "id")}); err != nil {
				return false, err
			} else if unnamed[mapString(item.Value, "id")] {
				item.Value["title"] = ""
				delete(item.Value, "titleSpans")
			}
		}
	case workspaceExportItemTemplate:
		lines.templateBody(item.Value)
	case workspaceExportItemDataSource:
		return true, lines.source(item.Value)
	case workspaceExportItemView:
		config, _ := item.Value["config"].(map[string]any)
		if order, _ := config["rowOrder"].([]any); order != nil {
			config["rowOrder"] = slices.DeleteFunc(order, func(raw any) bool {
				id, _ := raw.(string)
				return !lines.held.rows[id]
			})
		}
	case workspaceExportItemRow:
		withoutVerification(item.Value["values"])
		if !lines.held.rows[mapString(item.Value, "subitemParentId")] {
			item.Value["subitemParentId"] = nil
		}
	}
	return true, nil
}

// stands is whether what a line is of goes.
func (lines *takenLines) stands(item workspaceExportInventoryItem) bool {
	value, held := item.Value, lines.held
	source := mapString(value, "dataSourceId")
	switch item.Kind {
	case workspaceExportItemPage:
		return held.pages[mapString(value, "id")]
	case workspaceExportItemBlock:
		if !held.pages[mapString(value, "pageId")] {
			return false
		}
		if value["type"] == graphBlockTypeChildPage {
			// A sub-page that doesn't go leaves no line where it was.
			content, _ := value["content"].(map[string]any)
			if id := mapString(value, "id"); mapString(content, "childPageId") == id {
				return held.pages[id]
			}
		}
		return true
	case workspaceExportItemRowPageBlock:
		if value["type"] == graphBlockTypeChildPage {
			content, _ := value["content"].(map[string]any)
			if id := mapString(value, "id"); mapString(content, "childPageId") == id && !held.pages[id] {
				return false
			}
		}
		return held.rows[mapString(value, "rowId")]
	case workspaceExportItemDataSource:
		return held.sources[mapString(value, "id")]
	case workspaceExportItemView:
		return held.sources[source] && held.hosts(mapString(value, "pageId"))
	case workspaceExportItemProperty:
		return held.sources[source] && !held.links.leftOut[source][mapString(value, "id")]
	case workspaceExportItemRow:
		return held.rows[mapString(value, "id")]
	case workspaceExportItemTemplate:
		return held.templates[mapString(value, "id")]
	case workspaceExportItemDatabaseContainer:
		return held.hosts(mapString(value, "pageId"))
	case workspaceExportItemDatabaseAutomation:
		// A site's visitor sees none, and their copy takes none.
		if held.sources[source] && lines.published() {
			held.stays["automations"]++
		}
		return held.sources[source] && !lines.published()
	case workspaceExportItemCustomEmoji:
		return true
	case workspaceExportItemTeamspace:
		return held.teamspaces[mapString(value, "id")]
	}
	// The page's document, what the trash keeps, a comment — and a kind added
	// later, until it is said here that it goes.
	return false
}

// withWords gives a page's block its words as they stand, from its document.
func (lines *takenLines) withWords(block map[string]any) error {
	blockType, _ := block["type"].(string)
	if graphBlockWordless(blockType) {
		return nil
	}
	pageID := mapString(block, "pageId")
	if lines.texts == nil || lines.textsOf != pageID {
		if err := workspaceExportRowPageWithinReach(lines.app, pageID); err != nil {
			return err
		}
		texts, _, err := loadYgoDoc(lines.app, pageID)
		if err != nil {
			return err
		}
		lines.texts, lines.textsOf = texts, pageID
	}
	spans, _ := rowPageBlockTextAsItStands(lines.texts, mapString(block, "id"), false)
	if len(spans) == 0 {
		return nil
	}
	words := []any{}
	if err := workspaceExportAsJSON(spans, &words); err != nil {
		return err
	}
	archiveSpansAsRead(words, lines.access.closes)
	block["text"] = words
	return nil
}

// relatedRows tells the lines' links which items a relation names go.
func (lines *takenLines) relatedRows(item workspaceExportInventoryItem) {
	for _, field := range []string{"values", "properties"} {
		values, _ := item.Value[field].(map[string]any)
		for _, raw := range values {
			related := raw
			if cell, _ := raw.(map[string]any); cell != nil {
				if cell["type"] != graphValueTypeRelation {
					continue
				}
				related = cell["value"]
			}
			for _, id := range workspaceExportStringList(related) {
				lines.held.links.rowCarried[id] = lines.held.rows[id]
			}
		}
	}
}

// source settles what a data source's line has beside its own fields: the
// sprints of one whose Sprints database doesn't go stay behind, and the
// layout of its pages without what does.
func (lines *takenLines) source(value map[string]any) error {
	if sprints, _ := value["sprints"].(map[string]any); sprints != nil {
		if !lines.held.sources[mapString(sprints, "sprintsDataSourceId")] {
			delete(value, "sprints")
		} else if !lines.held.pages[mapString(sprints, "boardPageId")] {
			delete(sprints, "boardPageId")
		}
	}
	laid, _ := value["pageLayout"].(map[string]any)
	if laid == nil {
		return nil
	}
	layout := databasePageLayout{}
	if err := workspaceExportAsJSON(laid, &layout); err != nil {
		return err
	}
	if err := lines.held.links.pageLayout(mapString(value, "id"), &layout); err != nil {
		return err
	}
	settled := map[string]any{}
	err := workspaceExportAsJSON(layout, &settled)
	value["pageLayout"] = settled
	return err
}

// templateBody takes the suggested blocks and words out of a template's body,
// whom its schedule was made by, and what it kept count of.
func (lines *takenLines) templateBody(template map[string]any) {
	withoutVerification(template["properties"])
	if repeat, _ := template["repeat"].(map[string]any); repeat != nil {
		for _, field := range []string{"runs", "madeBy", "nextRunAt", "pausedReason"} {
			delete(repeat, field)
		}
	}
	blocks, _ := template["blocks"].([]any)
	suggested := map[string]bool{}
	for grew := true; grew; {
		grew = false
		for _, raw := range blocks {
			block, _ := raw.(map[string]any)
			content, _ := block["content"].(map[string]any)
			id := mapString(block, "id")
			if !suggested[id] && (mapString(content, graphBlockSuggestionKey) != "" || suggested[mapString(block, "parentId")]) {
				suggested[id], grew = true, true
			}
		}
	}
	kept := blocks[:0]
	for _, raw := range blocks {
		if block, _ := raw.(map[string]any); block != nil && !suggested[mapString(block, "id")] {
			content, _ := block["content"].(map[string]any)
			standingBlockContent(content)
			kept = append(kept, block)
		}
	}
	if blocks != nil {
		template["blocks"] = kept
	}
}

// withoutVerification takes out who confirmed an item, and until when: that is
// said of the workspace it was confirmed in.
func withoutVerification(values any) {
	cells, _ := values.(map[string]any)
	for id, raw := range cells {
		if cell, _ := raw.(map[string]any); cell["type"] == graphValueTypeVerification {
			delete(cells, id)
		}
	}
}

// takenSpansKey is where a block keeps the spans of words its page's document
// doesn't hold.
const takenSpansKey = "notionRichTextSpans"

var takenEmail = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)

// settled is a line as it is written: the fields that go, what sends emptied,
// people as their roles, and its words as runs of text.
func (lines *takenLines) settled(item workspaceExportInventoryItem) workspaceExportInventoryItem {
	value := make(map[string]any, len(item.Value))
	for field, held := range item.Value {
		if saidFields[item.Kind][field] == saidShared {
			value[field] = held
		}
	}
	for _, field := range []string{"workspaceId", "teamspaceId"} {
		if _, has := value[field]; has && !lines.held.teamspaces[mapString(value, field)] {
			value[field] = ""
		}
	}
	takenStanding(value)
	if withoutSending(value, lines.held.stays) && item.Kind != workspaceExportItemDatabaseAutomation {
		lines.shut[bringin.HeldSends]++
	}
	if item.Kind == workspaceExportItemDatabaseAutomation {
		lines.shut[bringin.HeldAutomation]++
	}
	withoutAppSettings(value, lines.held.stays)
	lines.linksOf(value, "")
	if isTakenBlock(item.Kind) && takenFrameOutside(value) {
		lines.shut[bringin.HeldFrame]++
	}
	lines.people.outOf(value)
	lines.countEmails(value)
	if words, has := value["text"].([]any); has {
		if runs := takenRuns(words); len(runs) > 0 {
			value["text"] = runs
		} else {
			delete(value, "text")
		}
	}
	return workspaceExportInventoryItem{Kind: item.Kind, Value: value}
}

// withoutSending leaves of each step that sends its kind alone, wherever it
// stands: a button's, an automation's, one of a button another step puts in.
// It counts what stays behind of them, and says whether there was one.
func withoutSending(value any, stays map[string]int) bool {
	sends := false
	switch typed := value.(type) {
	case []any:
		for index, item := range typed {
			step, _ := item.(map[string]any)
			kind := mapString(step, "type")
			if !sendingSteps[kind] {
				sends = withoutSending(item, stays) || sends
				continue
			}
			typed[index], sends = map[string]any{"id": step["id"], "type": kind}, true
			switch kind {
			case interactiveAutomationActionSendWebhook:
				stays["webhooks"]++
			case interactiveAutomationActionRunAppAction:
				stays["appSteps"]++
			}
		}
	case map[string]any:
		for _, item := range typed {
			sends = withoutSending(item, stays) || sends
		}
	}
	return sends
}

// withoutAppSettings leaves of each block of an app or a page plugin which it
// is, wherever it stands: what one keeps for a block of its own
// (graphAppEmbedContent.Props) is in no form Leafen knows, a key or a person's
// ID as well as a colour. It counts the blocks, whose app doesn't go.
func withoutAppSettings(value any, stays map[string]int) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			withoutAppSettings(item, stays)
		}
	case map[string]any:
		content, _ := typed["content"].(map[string]any)
		if typed["type"] == string(graphBlockTypeEmbed) && content["service"] == graphAppEmbedService {
			delete(content, "props")
			stays["appBlocks"]++
		}
		for _, item := range typed {
			withoutAppSettings(item, stays)
		}
	}
}

// takenFrameOutside is whether a block shows something of another site's,
// which comes in shut where it is taken to.
func takenFrameOutside(block map[string]any) bool {
	outside := false
	bringin.Shut(block["content"], func(path []string) bool {
		return len(path) > 0 && slices.Contains([]string{"text", "link", "href", "imageLink", "caption"}, path[len(path)-1])
	}, func(_ []string, address string) any {
		outside = true
		return address
	})
	return outside
}

// linksOf settles the links to this server a line holds.
func (lines *takenLines) linksOf(value any, field string) {
	switch typed := value.(type) {
	case []any:
		for index, item := range typed {
			if address, ok := item.(string); ok {
				typed[index] = lines.link(address, field)
			} else {
				lines.linksOf(item, field)
			}
		}
	case map[string]any:
		for key, item := range typed {
			address, ok := item.(string)
			if !ok {
				lines.linksOf(item, key)
				continue
			}
			settled := lines.link(address, key)
			if settled == address {
				continue
			}
			if settled == "" {
				if key == "url" {
					// What a card says of a page that stays behind stays with it.
					for _, said := range []string{"title", "description", "icon", "image", "iconUrl", "imageUrl", "siteName", "provider"} {
						delete(typed, said)
					}
				}
				delete(typed, key)
				continue
			}
			typed[key] = settled
		}
	}
}

// link is a link as it goes: one to this server leads to the page if that
// goes, and is "" if it doesn't. What a person wrote is words, whatever it says.
func (lines *takenLines) link(address, field string) string {
	if field == "text" || field == "title" || field == "name" || field == "description" || len(address) < 2 {
		return address
	}
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return address
	}
	here := parsed.Host != "" && lines.ours[addressKey(parsed.Scheme+"://"+parsed.Host)] || strings.EqualFold(parsed.Scheme, "leafen")
	part, blockID := pageDuplicationLinkPart(address)
	if !here && (parsed.Host != "" || parsed.Scheme != "" || part == "" || !strings.HasPrefix(address, "/")) {
		return address
	}
	if part != "" {
		goes := func(id string) (bool, error) { return lines.named(lines.held, id) || lines.held.databases[id], nil }
		id, err := pageLinkPartKnown(part, goes)
		if there, _ := goes(id); err == nil && there {
			if blockID != "" {
				return pagePathPrefix + id + "#block-" + blockID
			}
			return pagePathPrefix + id
		}
		return ""
	}
	if here && !strings.HasPrefix(parsed.Path, productFilePresentationPrefix) {
		return ""
	}
	return address
}

func (lines *takenLines) countEmails(value any) {
	switch typed := value.(type) {
	case string:
		if strings.Contains(typed, "@") {
			for _, email := range takenEmail.FindAllString(typed, -1) {
				lines.emails[strings.ToLower(email)] = true
			}
		}
	case []any:
		for _, item := range typed {
			lines.countEmails(item)
		}
	case map[string]any:
		for _, item := range typed {
			lines.countEmails(item)
		}
	}
}

// takenRuns are spans as a line's text has them: runs of text, each with its
// formatting.
func takenRuns(spans []any) []any {
	runs := make([]any, 0, len(spans))
	for _, raw := range spans {
		span, _ := raw.(map[string]any)
		words, _ := span["text"].(string)
		if words == "" {
			continue
		}
		for _, field := range []string{"text", "emptyPiece", publicMentionUnavailableKey} {
			delete(span, field)
		}
		run := map[string]any{"insert": words}
		if len(span) > 0 {
			run["attributes"] = span
		}
		runs = append(runs, run)
	}
	return runs
}

// takenStanding takes out of a value what isn't part of what it says: the marks
// of comments on its words, words suggested and not accepted, and what an
// import kept to know its source by.
func takenStanding(value any) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			takenStanding(item)
		}
	case map[string]any:
		for key, item := range typed {
			if key == "commentId" || strings.HasPrefix(key, "notion") && key != takenSpansKey {
				delete(typed, key)
				continue
			}
			spans, _ := item.([]any)
			if standing, suggested := takenSpansStanding(spans); suggested {
				typed[key], item = standing, standing
				if _, plain := typed["text"].(string); plain && key == takenSpansKey {
					typed["text"] = graphSpansWords(standing)
				}
			}
			takenStanding(item)
		}
	}
}

// takenSpansStanding are a text's spans without what is suggested in them,
// and whether anything was.
func takenSpansStanding(spans []any) ([]any, bool) {
	if !slices.ContainsFunc(spans, func(raw any) bool {
		span, _ := raw.(map[string]any)
		return mapString(span, "suggestion") != "" || mapString(span, "suggestionId") != "" || mapString(span, "suggestionBefore") != "" || mapString(span, textSuggestionAlso) != ""
	}) {
		return spans, false
	}
	read, standing := []graphTextSpan{}, []any{}
	if workspaceExportAsJSON(spans, &read) != nil || workspaceExportAsJSON(graphTextSpansAsTheyStand(read, false), &standing) != nil {
		// Words that don't read as a text's say nothing.
		return []any{}, true
	}
	return standing, true
}
