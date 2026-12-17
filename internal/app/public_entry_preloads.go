package app

import (
	"encoding/json"
	"html"
	"io/fs"
	"regexp"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/web"
)

// A signed-out first visit to a public address — a share link, a published
// site — asked for its screen's code only once the boot had come and run:
// over a NAS's 100 ms round trip and 20 Mbps link the reading view's 1.4 MB
// was asked for 1.3 s after the address, behind the boot's 0.9 MB, the words
// and the server's settings, and a database page's view code after its page
// had come (2026-12-16). The address's page names that code, so the browser
// fetches it beside the boot: the reading view's code and styles, and a
// database view's when the page opens on a database or holds one. The build
// lists each screen's files past the boot (web/scripts/generate-sw-precache.mjs,
// entryAssets); a signed-in visitor's product draws with the same reading
// view, so nothing named goes unused.

// Public entries the build lists files for.
const (
	publicEntryShare    = "share"
	publicEntrySite     = "site"
	publicEntryDatabase = "database"
)

type publicEntryAssetLists struct {
	size     int64
	modified time.Time
	lists    map[string][]string
}

var (
	publicEntryAssetsMu   sync.Mutex
	publicEntryAssetsKept *publicEntryAssetLists
	// A build file's address, as the build names its files.
	publicEntryAssetPath = regexp.MustCompile(`^/assets/[A-Za-z0-9._-]+\.(js|css)$`)
)

// publicEntryAssets is each entry's files past the boot, read from the build
// this server serves; read again when a development build's list changes.
func publicEntryAssets() map[string][]string {
	info, err := fs.Stat(web.Dist(), "sw-precache.json")
	if err != nil {
		return nil
	}
	publicEntryAssetsMu.Lock()
	defer publicEntryAssetsMu.Unlock()
	if kept := publicEntryAssetsKept; kept != nil && kept.size == info.Size() && kept.modified.Equal(info.ModTime()) {
		return kept.lists
	}
	raw, err := fs.ReadFile(web.Dist(), "sw-precache.json")
	if err != nil {
		return nil
	}
	var list struct {
		EntryAssets map[string][]string `json:"entryAssets"`
	}
	// A build without the list names nothing; the page loads as before.
	if json.Unmarshal(raw, &list) != nil {
		list.EntryAssets = nil
	}
	publicEntryAssetsKept = &publicEntryAssetLists{size: info.Size(), modified: info.ModTime(), lists: list.EntryAssets}
	return list.EntryAssets
}

// publicHeadEntryPreloads are the lines a public address's page names its
// screen's code in: entry's, and a database view's when pageID opens on a
// database (a database page, or one published alone) or holds one.
func publicHeadEntryPreloads(app core.App, authorization publicVisibilityAuthorization, pageID, entry string) []string {
	lists := publicEntryAssets()
	if len(lists[entry]) == 0 {
		return nil
	}
	files := append([]string{}, lists[entry]...)
	if publicPageOpensDatabase(app, authorization, pageID) {
		files = append(files, lists[publicEntryDatabase]...)
	}
	seen := map[string]bool{}
	lines := []string{}
	for _, file := range files {
		match := publicEntryAssetPath.FindStringSubmatch(file)
		if match == nil || seen[file] {
			continue
		}
		seen[file] = true
		// As the screen's own import asks for them (crossorigin), so the
		// browser takes what it fetched: a module as a module, a style sheet
		// as one, which the screen puts in once its code runs.
		if match[1] == "js" {
			lines = append(lines, `<link rel="modulepreload" crossorigin href="`+html.EscapeString(file)+`" />`)
		} else {
			lines = append(lines, `<link rel="preload" as="style" crossorigin href="`+html.EscapeString(file)+`" />`)
		}
	}
	return lines
}

// publicPageOpensDatabase says the page a public address opens draws a
// database view: a database's page, a database published alone, or a page
// holding an inline or linked database.
func publicPageOpensDatabase(app core.App, authorization publicVisibilityAuthorization, pageID string) bool {
	if pageID == "" {
		return false
	}
	if authorization.databasesAlone(pageID) != nil {
		return true
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	// dropped read: code named ahead only; unread, the page loads it as it draws
	if err != nil {
		return false
	}
	if readPageKind(page.GetString("kind")) == pageKindDatabase {
		return true
	}
	holds := []int{}
	err = app.DB().NewQuery(`
		SELECT 1 FROM {{leafen_blocks}}
		WHERE [[page_id]] = {:pageId} AND [[type]] IN ({:inline}, {:child}) LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "inline": graphBlockTypeInlineDatabase, "child": graphBlockTypeChildDatabase}).Column(&holds)
	// dropped read: as above
	if err != nil {
		return false
	}
	return len(holds) > 0
}
