package app

import (
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A link names a page here by its address's last part, as the app's links,
// the public API's urls and the agent tools' addresses write it: the page's
// own ID; its public ID — a page made before pages had UUIDs answers the API
// with the page codec's UUID (pageOwnPublicID); or a UUID's 32 hexadecimal
// digits, after the page's title and a dash as the API's url names a page
// (notionPageObjectURL), or alone as a mention's url and the agent tools'
// addresses do (notionMentionURL). Some of this server's own IDs end so too
// ("starter-<32 hex>", leafenMadeID), so a part that ends in the digits
// names the page or database here that has it whole first, and then the
// page its digits name — the UUID's own, or the older page whose ID the
// codec's UUID carries; with neither here, one of this server's own IDs'
// shape stays whole and any other reads by its digits. The app reads a link
// the same way by the pages it knows (pageReferencePath.mjs pageIdIn), and
// opens an address so (readPageLink); the agent tools read their links'
// addresses so too (mcpInternalPageID), a copy its links by what it carries
// (page_duplication_links.go), and Markdown a path in the app by what its
// writer's site knows (notionMarkdownSitePages.wholePageLink).

// pageLinkDigitsPattern is a last part that ends in a UUID's 32 hexadecimal
// digits: after a title's slug and a dash, or alone.
var pageLinkDigitsPattern = regexp.MustCompile(`^(?:[A-Za-z0-9_-]{1,100}-)?([0-9a-f]{32})$`)

// pageLinkPartID is the page a link's last part names (above): "" for none.
func pageLinkPartID(app core.App, part string) (string, error) {
	return pageLinkPartKnown(part, pageLinkHere(app))
}

// pageLinkPartKnown is the page a link's last part names (above), known
// telling whether a page or a database has an ID: nil knows none, as a
// reader that has nothing to look in reads a part — what nothing here has
// either way, which its writer reads again by what is here.
func pageLinkPartKnown(part string, known func(id string) (bool, error)) (string, error) {
	readings, otherwise := pageLinkPartReadings(part)
	for index, id := range readings {
		// The last reading needs no look when nothing named is it too.
		if known == nil || index == len(readings)-1 && id == otherwise {
			break
		}
		if here, err := known(id); err != nil || here {
			return id, err
		}
	}
	return otherwise, nil
}

// pageLinkPartWhole is whether a link's last part that ends in the digits
// after more names a page or a database here whole, the first reading
// pageLinkPartKnown gives it, known telling what is here; a part of the
// digits alone, or a reader that knows nothing, reads none so.
func pageLinkPartWhole(part string, known func(id string) (bool, error)) (bool, error) {
	part = strings.TrimSpace(part)
	match := pageLinkDigitsPattern.FindStringSubmatch(part)
	if known == nil || match == nil || match[1] == part {
		return false, nil
	}
	return known(part)
}

// pageLinkPartReadings are the IDs a link's last part may name, in the
// order it is read (above), and the one it names when nothing has any of
// them: a part that ends in the digits is itself whole, then the page its
// digits name; any other names the page its public ID names, or itself.
func pageLinkPartReadings(part string) ([]string, string) {
	part = strings.TrimSpace(part)
	match := pageLinkDigitsPattern.FindStringSubmatch(part)
	if match == nil {
		id := pagePublicIDPage(part)
		return []string{id}, id
	}
	hex := match[1]
	digits := pagePublicIDPage(hex[:8] + "-" + hex[8:12] + "-" + hex[12:16] + "-" + hex[16:20] + "-" + hex[20:])
	if leafenMadeID.MatchString(part) {
		return []string{part, digits}, part
	}
	return []string{part, digits}, digits
}

// pageLinkHere is whether a page or a database here has an ID
// (pageLinkNamesHere), as pageLinkPartKnown asks it.
func pageLinkHere(app core.App) func(string) (bool, error) {
	return func(id string) (bool, error) { return pageLinkNamesHere(app, id) }
}

// pagePublicIDPage is the page a page's public ID names — the older page
// whose ID the page codec's UUID carries, a page's own UUID itself — or the
// ID as it is for any other.
func pagePublicIDPage(id string) string {
	if _, public := normalizeNotionUUIDRequest(id); public {
		if pageID, err := resolvePageOwnPublicID(id); err == nil {
			return pageID
		}
	}
	return id
}

// pageLinkNamesHere is whether a page or a database here has the ID.
func pageLinkNamesHere(app core.App, id string) (bool, error) {
	found := 0
	_, err := queryRow(app.DB().NewQuery(`
		SELECT COUNT(*) FROM (
			SELECT 1 FROM {{leafen_pages}} WHERE [[id]]={:id}
			UNION ALL
			SELECT 1 FROM {{leafen_database_containers}} WHERE [[id]]={:id}
			LIMIT 1
		)
	`).Bind(dbx.Params{"id": id}), &found)
	return found > 0, err
}

// pageLinkReads reads the pages links name (linkedPageID), each link once,
// for a reader that goes over many spans; the first read that failed is
// kept in err, which the reader sends up after its pass.
type pageLinkReads struct {
	app  core.App
	read map[string]string
	err  error
}

func newPageLinkReads(app core.App) *pageLinkReads {
	return &pageLinkReads{app: app, read: map[string]string{}}
}

// page is the page a link opens, "" for none or after a failed read.
func (reads *pageLinkReads) page(link string) string {
	if page, done := reads.read[link]; done {
		return page
	}
	page, err := linkedPageID(reads.app, link)
	if err != nil {
		if reads.err == nil {
			reads.err = err
		}
		return ""
	}
	reads.read[link] = page
	return page
}
