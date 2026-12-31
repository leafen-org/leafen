package organization

import (
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A search for words takes as much as its extent says. By page, the default:
// every page the words were found on whole — its properties, its blocks, its
// comments, its files and its earlier versions —, as evidence is read by what
// stands around it; other people's writing there comes along. By match: only
// what holds the words, a block, a comment, a property's value or the lines of
// an earlier version, and nothing around it. The window that makes an export
// says which before, and the file in its first item (discoverySearchNote).
//
// By page a search goes over the content twice, both times as it was at one
// moment (organization_discovery_moment.go): it finds the pages first, by
// everything the search asks — the words, the people, the dates — and notes
// them (organizationDiscoveryFound), then takes each whole, marking what
// holds the words (matched). A file no page uses is found by itself.

// organizationDiscoveryNow is what a turn of a search does with what it reads.
type organizationDiscoveryNow struct {
	moment *organizationDiscoveryMoment
	// finding is the first time over, taking whole the second; neither is a
	// search with no words, or one by match.
	finding, whole bool
}

func organizationDiscoveryDoing(moment *organizationDiscoveryMoment, payload organizationDiscoveryExportJobPayload) organizationDiscoveryNow {
	byPage := payload.Filter.Extent == leafen.OrganizationDiscoveryExtentPage
	return organizationDiscoveryNow{moment: moment, finding: byPage && payload.Finding, whole: byPage && !payload.Finding}
}

// onFound narrows a read to the pages found (page, an SQL value), and params
// takes what it names; it is "" but where pages are taken whole.
func (now organizationDiscoveryNow) onFound(page string, params dbx.Params) string {
	if !now.whole {
		return ""
	}
	params["found"] = now.moment.found.among()
	return " AND " + page + ` IN (SELECT [[value]] FROM json_each({:found}))`
}

// known says whether a page is found already, the first time over: what else
// is on one finds nothing new. A page's blocks are read then all the same, for
// the number of those whose words can't be.
func (now organizationDiscoveryNow) known(page string) bool {
	return now.finding && now.moment.found.pages[page]
}

// takes says whether the file has an item read, and leaves of it what the
// extent does: what the search asks for, cut to what holds the words where the
// search is by match, or of pages taken whole everything on them, a file no
// page uses by itself.
func (now organizationDiscoveryNow) takes(item *discoveryItem, filter leafen.OrganizationDiscoveryFilter) bool {
	matched := organizationDiscoveryMatches(*item, filter)
	if now.whole {
		item.Matched = matched
		return matched || item.PageID != ""
	}
	if matched && filter.Extent == leafen.OrganizationDiscoveryExtentMatch {
		item.cutToMatch(filter.Query)
	}
	return matched
}

// cutToMatch leaves of an item what holds the words alone, and says how much
// went: of a page its name and the properties that hold them, of an earlier
// version its name and the lines that do. A block, a comment and a file are
// each one piece.
func (item *discoveryItem) cutToMatch(query string) {
	switch item.Type {
	case "page":
		properties := discoveryPropertiesOf(*item)
		if properties == nil {
			return
		}
		held := map[string]any{}
		for name, value := range properties {
			if organizationDiscoverySays(discoveryPropertyWritten(name, value), query) {
				held[name] = value
			}
		}
		item.Content["properties"], item.Content["propertiesLeftOut"] = held, len(properties)-len(held)
	case "page_version":
		title, _ := item.Content["title"].(string)
		text, _ := item.Content["text"].(string)
		links, _ := item.Content[discoveryLinksKey].([]leafen.EvidenceLink)
		lines, held, left := organizationDiscoveryLinesHolding(text, links, query)
		// Words that are no one line's stay with all the version says.
		if lines == "" && !organizationDiscoverySays([]string{title}, query) {
			lines, held, left = text, links, 0
		}
		item.Content["text"], item.Content["linesLeftOut"] = lines, left
		if delete(item.Content, discoveryLinksKey); len(held) > 0 {
			item.Content[discoveryLinksKey] = held
		}
	}
}

// organizationDiscoveryLinesHolding are the lines of a text that hold the
// words, or a link whose address does, for words of more than one line those
// they are in, the links on them, and how many other lines the text has.
func organizationDiscoveryLinesHolding(text string, links []leafen.EvidenceLink, query string) (string, []leafen.EvidenceLink, int) {
	if text == "" {
		return "", nil, 0
	}
	query = organizationDiscoveryFolded(query)
	lines, over := strings.Split(text, "\n"), strings.Count(query, "\n")+1
	kept := make([]bool, len(lines))
	for at := 0; at+over <= len(lines); at++ {
		if organizationDiscoveryHolds(strings.Join(lines[at:at+over], "\n"), query) {
			for line := at; line < at+over; line++ {
				kept[line] = true
			}
		}
	}
	for _, link := range links {
		if link.Outside() && organizationDiscoveryHolds(link.URL, query) {
			kept[link.Line] = true
		}
	}
	held, there := []string{}, []leafen.EvidenceLink{}
	for at, line := range lines {
		if kept[at] {
			held = append(held, line)
		}
	}
	for _, link := range links {
		if kept[link.Line] {
			there = append(there, link)
		}
	}
	return strings.Join(held, "\n"), there, len(lines) - len(held)
}

// discoverySearchNote is a file's first item: when what it holds was so, what
// was searched for, and how much of what was found is in it. It is counted
// with the file's items, and is none of them.
type discoverySearchNote struct {
	Type string `json:"type"`
	AsOf string `json:"asOf"`
	leafen.OrganizationDiscoveryFilter
	Message string `json:"message"`
}

// searchNote is that item for a file with none yet.
func (payload organizationDiscoveryExportJobPayload) searchNote(existingItems int) []any {
	if existingItems > 0 {
		return nil
	}
	message := "This is what was there at the time in asOf. What was written after that isn’t in this file."
	if payload.Korean {
		message = "asOf에 적힌 때의 내용입니다. 그 뒤에 쓴 것은 이 파일에 없습니다."
	}
	if payload.Filter.Extent != "" {
		message += " " + organizationDiscoveryExtentWords(payload.Filter.Extent, payload.Korean)
	}
	return []any{discoverySearchNote{"search", discoveryMillis(payload.AsOf), payload.Filter, message}}
}

// organizationDiscoveryExtentWords says what an extent takes as the window
// that makes an export says it (enterpriseDiscoveryExtentPageHelp and
// enterpriseDiscoveryExtentMatchHelp).
func organizationDiscoveryExtentWords(extent string, korean bool) string {
	switch {
	case extent == leafen.OrganizationDiscoveryExtentPage && korean:
		return "앞뒤 내용까지 읽을 수 있도록 검색어가 있는 페이지를 통째로 담습니다. 속성, 블록, 댓글, 파일 정보, 예전 버전이 모두 들어가고, 거기 있는 다른 사람의 글과 정보도 함께 나갑니다."
	case extent == leafen.OrganizationDiscoveryExtentPage:
		return "Each page with the search text on it comes whole, so it can be read with what’s around it: its properties, blocks, comments, file details and earlier versions. What other people wrote there, and details about them, come along."
	case korean:
		return "검색어가 있는 블록, 댓글, 속성값, 파일 정보와 예전 버전의 그 줄만 담습니다. 앞뒤 내용은 빠집니다."
	}
	return "Only the blocks, comments, property values and file details with the search text in them come, and those lines of earlier versions. What’s around them is left out."
}

// wholePages turns a search that has found its pages to taking them.
func (payload organizationDiscoveryExportJobPayload) wholePages() organizationDiscoveryExportJobPayload {
	payload.Finding = false
	payload.WorkspaceIndex, payload.WorkspaceAfter, payload.WorkspaceID, payload.WorkspaceName = 0, "", "", ""
	payload.Entity, payload.EntityCursor = organizationDiscoveryEntityPages, ""
	return payload
}
