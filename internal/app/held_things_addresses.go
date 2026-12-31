package app

import (
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// Where a page is read in a form that has no place for a thing kept shut — the
// public API's blocks and the page as Markdown — what shows it has an address
// all the same: this server's /held/<ID>, and the site it goes to beside. It
// is written back as an address is, and the page keeps the ID it names
// (heldWriting.frame). Opened in a browser it leads to the page the thing is
// on, which asks its reader to log in as any page does, and never to the site.

const heldAddressPath = "/held/"

// heldAddress is that address.
func heldAddress(app core.App, id string, to []string) string {
	address := agentConnectFacingOrigin(app) + heldAddressPath + url.PathEscape(id)
	if sites := heldSites(to); len(sites) > 0 {
		address += "?to=" + url.QueryEscape(strings.Join(sites, ","))
	}
	return address
}

// heldIDOfAddress is the ID such an address names, "" for any other.
func heldIDOfAddress(address string) string {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "" {
		return ""
	}
	id, named := strings.CutPrefix(parsed.Path, heldAddressPath)
	if !named || !heldIDPattern.MatchString(id) {
		return ""
	}
	return id
}

// asAddress puts what a block's content shows as an address: what an open
// thing was, and for another, its own here.
func (sight *heldSight) asAddress(blockType string, content map[string]any) {
	id := heldIDIn(content)
	if id == "" {
		return
	}
	sight.learn(content)
	thing := sight.things[id]
	delete(content, heldKey)
	if thing.State == bringin.HeldOpen && thing.What == bringin.HeldFrame {
		for field, value := range heldFrameOpened(content, thing) {
			content[field] = value
		}
		return
	}
	if mapString(content, "service") == graphAppEmbedService {
		return // An app's block, whose settings alone are shut.
	}
	content["url"] = heldAddress(sight.app, id, thing.To)
	if blockType == graphBlockTypeFile {
		content["source"] = graphExternalFileSource
	}
}

// heldNamedByAddress puts, in a stored block's content that a request changes,
// an address in place of a thing's ID, which the page takes back as the ID.
func heldNamedByAddress(blockType string, content map[string]any) {
	id := heldIDIn(content)
	if id == "" || !heldFrameTypes[blockType] || mapString(content, "service") == graphAppEmbedService {
		return
	}
	delete(content, heldKey)
	content["url"] = "https://held.invalid" + heldAddressPath + url.PathEscape(id)
	if blockType == graphBlockTypeFile {
		content["source"] = graphExternalFileSource
	}
}

// opened puts what an open thing was in a block's content, for a document
// made of a page; another shows nothing there.
func (sight *heldSight) opened(content map[string]any) {
	id := heldIDIn(content)
	if id == "" {
		return
	}
	sight.learn(content)
	if thing := sight.things[id]; thing.State == bringin.HeldOpen && thing.What == bringin.HeldFrame {
		for field, value := range heldFrameOpened(content, thing) {
			content[field] = value
		}
	}
	delete(content, heldKey)
}

// leadToHeldThing leads a browser that opens a thing's address to its page.
func leadToHeldThing(event *core.RequestEvent) error {
	page := ""
	if _, err := queryRow(event.App.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_held_things}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": event.Request.PathValue("heldId")}), &page); err != nil {
		return err
	}
	if page == "" {
		return event.NoContent(http.StatusNotFound)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.Redirect(http.StatusFound, pagesPagePath(url.PathEscape(page)))
}
