package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// The settings reader is long — about 30,000 characters with its comments —
// and an agent had to write it again, whole and without a slip, into its
// browser tool to run it in the person's Notion tab (2026-11-23: an agent
// stripped the comments by hand and still wrote about 15,000). Notion's page
// takes no script from Leafen's address, by a tag or by fetch (measured
// 2026-11-23 on a synthetic page: its script-src and connect-src name
// Notion's and its partners' hosts alone, and both were refused), but it runs
// code it is handed ('unsafe-eval'). So the agent writes a start line of a
// few hundred characters with the key, and the reading page hands the reader
// to the Notion tab its button opens, without the key, two ways
// (notion_migration_formats_reading_page.go): packed into the address that
// tab opens at, after a '#', which never goes to Notion's server; and by a
// message to the tab, which can ask the page that opened it. A browser that
// opens every page in the same tab (seen 2026-11-30 in the Claude app's own
// browser) or one that blocks the new tab leaves no page that opened it,
// only the address; and Notion takes the '#' part off its address bar as it
// loads, so the line reads the address the tab first opened at, which the
// browser keeps as the tab's navigation entry (measured 2026-11-30 in Chrome
// on a synthetic page, a 16,000-character '#' part whole there). A tab that
// left that first address — to log in, or reloaded — has only the message,
// where the page that opened it is still there. `reader` stays whole,
// comments and all, for a person to read, and for a Notion tab opened
// otherwise.
//
// The line runs Leafen's reader and nothing else: a link made to look like
// the reading page's, or another page that opened the tab, could hand it
// code of its own, which would run in the person's Notion with the key. So
// the reader the page holds names neither where it hands in, nor its key,
// nor when it stops — the line gives those, from the server — and is the
// same for a migration's every key; the line holds its SHA-256 and runs what
// it was handed only when that matches, saying why when it doesn't.

// The names the page's reader takes from the line: its key, where it hands
// in, and when it hands in by.
const (
	notionMigrationFormatsStartKey      = "leafenKey"
	notionMigrationFormatsStartEndpoint = "leafenEndpoint"
	notionMigrationFormatsStartUntil    = "leafenUntil"
)

// notionMigrationFormatsReaderPart is the name of the '#' part that carries
// the packed reader: gzip in base64.
const notionMigrationFormatsReaderPart = "leafenReader"

// notionMigrationFormatsReaderStart is the start line for a reader's key,
// where it hands in and when it hands in by: in the Notion tab the reading
// page opened, it takes the reader from the address that tab first opened
// at, else asks the page that opened it; runs it with those when it is the
// reader the page holds for these roots, by its SHA-256; and answers what
// the reader answers once it has handed in. With no reader, a page that
// doesn't answer, or another reader, it says so and runs nothing.
func notionMigrationFormatsReaderStart(key, endpoint string, until int64, roots []notionImportRoot) string {
	digest := sha256.Sum256([]byte(notionMigrationFormatsPageReader(roots)))
	encode := func(value string) string {
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}
	return `(async (k, u, t, h) => { const m = /` + notionMigrationFormatsReaderPart + `=([\w+/=]+)/.exec(performance.getEntriesByType("navigation")[0]?.name), o = opener; ` +
		`const r = m ? await new Response(new Blob([Uint8Array.from(atob(m[1]), (c) => c.charCodeAt(0))]).stream().pipeThrough(new DecompressionStream("gzip"))).text() : ` +
		`await new Promise((y, n) => { if (!o) return n(Error("No reader in this tab: open it with reader_page's button.")); ` +
		`addEventListener("message", (e) => e.source === o && typeof e.data?.leafenReader === "string" && y(e.data.leafenReader)); ` +
		`o.postMessage({ leafenReaderPlease: true }, "*"); setTimeout(() => n(Error("Leafen's reader_page didn't answer.")), 1e4); }); ` +
		`if (btoa(String.fromCharCode(...new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(r))))) !== h) ` +
		`throw Error("Not the reader Leafen gave with this line, so nothing ran: open this tab with reader_page's button."); ` +
		`return Function("` + notionMigrationFormatsStartKey + `", "` + notionMigrationFormatsStartEndpoint + `", "` + notionMigrationFormatsStartUntil + `", r)(k, u, t); })(` +
		encode(key) + `, ` + encode(endpoint) + `, ` + strconv.FormatInt(until, 10) + `, "` + base64.StdEncoding.EncodeToString(digest[:]) + `")`
}

// notionMigrationFormatsPageReader is the reader the reading page hands the
// start line: its key, where it hands in and when it hands in by as the
// names the line binds, and the roots by their ids alone; it answers what
// the reader answers.
func notionMigrationFormatsPageReader(roots []notionImportRoot) string {
	ids := make([]notionImportRoot, 0, len(roots))
	for _, root := range roots {
		ids = append(ids, notionImportRoot{ID: root.ID, Kind: root.Kind})
	}
	return "return " + notionMigrationFormatsReaderCode(notionMigrationFormatsStartEndpoint, notionMigrationFormatsStartKey,
		notionMigrationFormatsStartUntil, ids)
}

// notionMigrationFormatsReaderCode is the reader with where it hands in, its
// key and when it hands in by as the JavaScript that gives them (a value, or
// a name the start line binds), and the roots it reads from.
func notionMigrationFormatsReaderCode(endpoint, key, until string, roots []notionImportRoot) string {
	// The agent copies it whole, so it goes without its heading comment.
	code := notionMigrationFormatsReaderSource
	if start := strings.Index(code, "(async () => {"); start >= 0 {
		code = code[start:]
	}
	handIn := notionMigrationFormatsReaderHandIn
	if start := strings.Index(handIn, "  const handIn"); start >= 0 {
		handIn = handIn[start:]
	}
	code = strings.Replace(code, "  /* __HAND_IN__ */\n", handIn, 1)
	encoded, _ := json.Marshal(roots)
	return strings.NewReplacer(
		"__ENDPOINT__", endpoint,
		"__KEY__", key,
		"__ROOTS__", string(encoded),
		"__UNTIL__", until,
	).Replace(code)
}

// notionMigrationFormatsUntil is when a reader hands in what it has by: its
// key's end, less a margin, in the server's clock.
func notionMigrationFormatsUntil(expires time.Time) int64 {
	return expires.Add(-notionMigrationFormatsKeyMargin).UnixMilli()
}
