// Package smoke holds Leafen's public smoke tests: one short walk along the
// core path a person and their agent take, from a server started on an empty
// folder to its backup restored into a new one with the data still there
// (TestCorePath), and data folders the published versions made, opened by
// this build as an update opens them, with all their data still there
// (TestPublishedDataCarriesOver; the folders are in testdata/published).
// TestBackupRestore and TestScheduledBackupSnapshot restore a backup file and
// a scheduled backup's snapshot into new folders with all the pages,
// databases, files and accounts they held, and see a restore refused, with
// the folder left as it was, when the receipt is wrong, the backup damaged or
// the folder not fresh. TestDataFreeCommandsMakeNoDataFolder runs the
// commands that need no server's data — the app commands among them — with
// --dir naming a folder that isn't there, and sees none of them make it.
// TestCommentListWithCellAndCaptionDiscussions reads a page's and a database
// row's comment lists with discussions on a paragraph's words, a table
// cell's and an image caption's, every one of them listed. The
// tests run the built server program as its own process and reach it only as
// a person's commands and an agent's API and MCP calls do, so they check the
// program as it ships, not its insides.
//
// TestMCPContract and TestAPIContract hold the MCP tools and the native API
// to what they promise agents and programs: the tools each MCP endpoint lists
// with the inputs they require, as testdata/contract/mcp-tools.json keeps
// them (LEAFEN_SMOKE_REWRITE=1 writes it again when a change is meant), the
// core tools' answers in their output schemas' shape, each operation of the
// published wire contracts served under /api/leafen/v1, refusals in one shape
// with their codes, and lists paged by cursor. TestSQLQueryGuard holds the
// MCP tools that query data sources in SQL to reading only the data sources
// a query names and its connection reaches — never another one, another
// workspace's, or the server's own tables — and to changing nothing.
//
// Imports are walked too: a Notion export as the browser sends it once it
// has read the ZIP (TestExportBatchImport), and a Notion workspace read
// through Notion's API from a made-up one the test serves itself
// (TestNotionAPIImport), so no Notion workspace is needed; that one serves on
// the first port LEAFEN_SMOKE_EXTRA_PORTS names, or on one the system gives as
// it listens. A CSV's rows go into a database an agent has in one call, by
// either route, its columns paired with the properties by their headers
// (TestCSVIntoDatabase).
//
// Who may do what is walked the same way (TestPermissionsAndSharing,
// TestRouteClasses): what a page's owner, the people it is shared with, a
// guest and someone outside its workspace may read and change, public web
// links, teamspaces, the class each API route has, and an agent's key held
// to the rights of the person who connected it; and who may bring a CSV's
// rows into a database through the import routes, as they may add rows to
// it (TestImportsIntoADatabase). So is a new server's first
// setup — by name from its own network, by the setup code from outside — and
// an administrator getting back in once every sign-in is gone
// (TestFirstSetup, TestAdministratorGetsBackIn).
//
// TestFrameHeadersPassAProxy opens every frame Leafen serves a sandboxed
// screen in — the built-in page plugins', an installed page plugin's, the
// file preview's, an HTML file's and an app platform app's — at two of the
// server's addresses, and holds each answer's headers under 3 KB, so a
// reverse proxy with nginx's default 4 KB buffer passes them.
//
//	go test ./internal/smoke
//
// builds the program from this checkout first (the web build in web/dist
// must be there: npm --prefix web run build); LEAFEN_SMOKE_BINARY names a
// program built already (a relative path from the repository's root, such
// as dist/leafen). go test -short skips it.
//
// The tests run side by side, as many at once as go test's -parallel says
// (the computer's processors, by default): each serves on folders and ports
// of its own, and what it sets in a server's environment goes to that server
// alone. LEAFEN_SMOKE_PORTS names loopback ports to serve on instead of free
// ones: "<http>,<door>", which the tests then take in turn, one at a time,
// or more such pairs in a row ("<http>,<door>,<http>,<door>…"), one for each
// test that runs at once.
//
// The same path on the web screens, a person in a browser and a second one
// the work is shared with, is walked in a headless browser by the tests in
// e2e.
package smoke
