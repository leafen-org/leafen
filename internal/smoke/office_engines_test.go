package smoke

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// TestOfficeEditorsAreTheOffices holds Leafen to its promise that the
// office's editors are the office's own and that an update keeps what
// people made. On a new server the office opens a page's Word, Excel,
// PowerPoint and Hangul files (GET /file-openers), starts a page's new
// Word document, and none of its editors is among the server's apps, to
// remove or turn off. Then the same folder is made as a server before
// 0.10.0 left it — the Office Editor and Hangul Documents installed as page
// plugins, one at first by Leafen and given to everyone, one removed since,
// a person's connection through one of them and its workspace — and opened
// again as an update opens it: the installs are gone from the apps, with
// what the server kept of them as apps, while the office still opens the
// same files, the document made before opens as it was, the connection a
// page's history names its saves by stays, the app's workspace stays as it
// was, and the apps' history says the office took them.
func TestOfficeEditorsAreTheOffices(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the walk starts the server program; skipped with -short")
	}
	site := startAccessSite(t, program(t))
	owner := site.claimFirstAdministrator(t, "Owner Person", "")
	workspace := site.firstWorkspace(t, owner)
	officeOpensItsFiles(t, site, owner)
	var made struct {
		Document struct {
			FileID string `json:"fileId"`
			Name   string `json:"name"`
		} `json:"document"`
	}
	site.call(t, owner.token, http.MethodPost, "/workspaces/"+workspace+"/documents", map[string]any{
		"requestId": accessRequestID("office-document"), "service": "office", "opener": "docx", "type": ".docx", "name": "Plan", "homeTitle": "Documents",
	}).want(t, "a new Word document from the office", "", http.StatusCreated).into(t, &made)
	if made.Document.Name != "Plan.docx" || made.Document.FileID == "" {
		t.Fatalf("the office's new document is %+v", made.Document)
	}
	documentIsWord(t, site, owner, made.Document.FileID)
	noOfficeApps(t, site, owner)

	// The folder as a server before 0.10.0 left it, opened again as an update opens it.
	site.server.stop()
	port, err := strconv.Atoi(site.origin[strings.LastIndex(site.origin, ":")+1:])
	if err != nil {
		t.Fatal(err)
	}
	db := openSiteData(t, site)
	var history int
	if err := db.QueryRow(`SELECT COUNT(*) FROM leafen_schema_migrations`).Scan(&history); err != nil {
		t.Fatal(err)
	}
	asBeforeTheOffice(t, db, owner.id)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	site.server = serve(t, t, site.program, site.dir, port, site.door)
	site.origin = site.server.origin
	noOfficeApps(t, site, owner)
	officeOpensItsFiles(t, site, owner)
	documentIsWord(t, site, owner, made.Document.FileID)
	site.server.stop()
	db = openSiteData(t, site)
	defer db.Close()
	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	if n := count(`SELECT COUNT(*) FROM leafen_app_installs WHERE app_id IN ('app.leafen.officeeditor', 'app.leafen.hwpviewer')`); n != 0 {
		t.Errorf("%d installs of the office's editors are left among the apps", n)
	}
	if n := count(`SELECT COUNT(*) FROM leafen_app_grants WHERE install_id IN ('office-install', 'hangul-install')`); n != 0 {
		t.Errorf("%d of their grants are left", n)
	}
	if n := count(`SELECT COUNT(*) FROM leafen_app_audit_events WHERE action = 'taken' AND install_id IN ('office-install', 'hangul-install')`); n != 2 {
		t.Errorf("the apps' history says the office took %d of the two", n)
	}
	if n := count(`SELECT COUNT(*) FROM leafen_mcp_connections WHERE id = 'office-connection' AND client_name = 'Office Editor'`); n != 1 {
		t.Error("the connection a page's history names saves by is gone")
	}
	if n := count(`SELECT COUNT(*) FROM leafen_app_workspaces WHERE workspace_id = 'office-workspace'`); n != 1 {
		t.Error("the app's workspace is gone")
	}
	if n := count(`SELECT COUNT(*) FROM leafen_app_packages WHERE hash = ?`, officeTestPackage); n != 1 {
		t.Error("the app's package is gone")
	}
	if n := count(`SELECT COUNT(*) FROM leafen_schema_migrations`); n != history {
		t.Errorf("the folder's history holds %d migrations after the update, not the %d it had", n, history)
	}
}

// officeOpensItsFiles checks the office opens a page's Word, Excel,
// PowerPoint and Hangul files, each in a screen the server answers.
func officeOpensItsFiles(t *testing.T, site *accessSite, person accessPerson) {
	t.Helper()
	var listed struct {
		Openers []struct {
			Service, Key, Screen string
			Types                []string
			Edit                 bool
		} `json:"openers"`
	}
	site.call(t, person.token, http.MethodGet, "/file-openers", nil).want(t, "what opens the pages' files", "", http.StatusOK).into(t, &listed)
	for _, kind := range []string{".docx", ".xlsx", ".pptx", ".hwp", ".hwpx"} {
		found := slices.IndexFunc(listed.Openers, func(one struct {
			Service, Key, Screen string
			Types                []string
			Edit                 bool
		}) bool {
			return one.Service == "office" && one.Edit && slices.Contains(one.Types, kind)
		})
		if found < 0 {
			t.Fatalf("nothing of the office's opens %s: %+v", kind, listed.Openers)
		}
		screen := listed.Openers[found].Screen
		if !strings.HasPrefix(screen, "/office/engine/") || !strings.HasSuffix(screen, ".html") {
			t.Fatalf("the office opens %s at %q", kind, screen)
		}
		answer, err := http.Get(site.origin + screen)
		if err != nil {
			t.Fatal(err)
		}
		_ = answer.Body.Close()
		if answer.StatusCode != http.StatusOK {
			t.Fatalf("the office's screen for %s answered %d", kind, answer.StatusCode)
		}
	}
}

// documentIsWord checks the file reads as a Word document (a zip).
func documentIsWord(t *testing.T, site *accessSite, person accessPerson, fileID string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, site.origin+apiPath+"/files/"+fileID, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+person.token)
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	head := make([]byte, 2)
	if _, err := io.ReadFull(answer.Body, head); answer.StatusCode != http.StatusOK || err != nil || string(head) != "PK" {
		t.Fatalf("the document reads %d %q %v, not a Word file", answer.StatusCode, head, err)
	}
}

// noOfficeApps checks none of the office's editors is among the server's apps.
func noOfficeApps(t *testing.T, site *accessSite, administrator accessPerson) {
	t.Helper()
	var apps struct {
		Installs []struct {
			AppID string `json:"appId"`
		} `json:"installs"`
	}
	site.call(t, administrator.token, http.MethodGet, "/admin/apps", nil).want(t, "the server's apps", "", http.StatusOK).into(t, &apps)
	for _, install := range apps.Installs {
		if install.AppID == "app.leafen.officeeditor" || install.AppID == "app.leafen.hwpviewer" {
			t.Fatalf("%s is among the server's apps", install.AppID)
		}
	}
}

// officeTestPackage names the package the installs before the office ran.
const officeTestPackage = "0000000000000000000000000000000000000000000000000000000000000ffe"

// undoneAfterTheOffice undoes, by name, what each migration after the
// office's makes, so it runs again over a folder as a server before the
// office left it.
var undoneAfterTheOffice = map[string][]string{
	// The services' switches: the setting's column and the table of what
	// happened to accounts while a service was off.
	"native_service_switches": {
		`ALTER TABLE leafen_server_settings DROP COLUMN services_off`,
		`DROP TABLE leafen_service_account_waits`,
	},
}

// asBeforeTheOffice makes the folder's data as a server before 0.10.0 left
// it: its last migration not taken yet, and the two apps installed.
func asBeforeTheOffice(t *testing.T, db *sql.DB, ownerID string) {
	t.Helper()
	var organization string
	if err := db.QueryRow(`SELECT id FROM leafen_organizations LIMIT 1`).Scan(&organization); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	manifest, _ := json.Marshal(map[string]any{"schema": 1, "id": "app.leafen.officeeditor", "version": "1.0.0"})
	// The office's migrations, which change data alone, take the two apps and
	// hide the workspaces they left. The folder's history goes back to just
	// before the first of them, so they run again as it opens, over the apps
	// put back below. Every migration after them runs again too, so what each
	// of those made goes first (undoneAfterTheOffice); one this test doesn't
	// know yet stops it here, naming the migration to add there.
	var office int
	if err := db.QueryRow(`SELECT COUNT(*) FROM leafen_schema_migrations
		WHERE name IN ('native_office_engines_taken_from_apps', 'native_office_editor_workspaces_hidden')`).Scan(&office); err != nil {
		t.Fatal(err)
	}
	if office != 2 {
		t.Fatalf("the folder's history holds %d of the office's two migrations", office)
	}
	rows, err := db.Query(`SELECT name FROM leafen_schema_migrations WHERE version > (SELECT version FROM leafen_schema_migrations
		WHERE name = 'native_office_editor_workspaces_hidden') ORDER BY version DESC`)
	if err != nil {
		t.Fatal(err)
	}
	var after []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		after = append(after, name)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range after {
		undo, known := undoneAfterTheOffice[name]
		if !known {
			t.Fatalf("migration %s comes after the office's: add what undoes it to undoneAfterTheOffice, so it runs again", name)
		}
		for _, statement := range undo {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("undoing %s: %s: %v", name, statement, err)
			}
		}
	}
	if _, err := db.Exec(`DELETE FROM leafen_schema_migrations WHERE version >= (SELECT version FROM leafen_schema_migrations
		WHERE name = 'native_office_engines_taken_from_apps')`); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO leafen_app_packages (hash, app_id, version, manifest_json, size, file_count, trust, uploaded_by, created) VALUES (?, 'app.leafen.officeeditor', '1.0.0', ?, 1, 1, 'builtin', '', ?)`,
			[]any{officeTestPackage, string(manifest), now}},
		{`INSERT INTO leafen_app_installs (id, app_id, slug, package_hash, permissions_hash, status, installed_by, installed_at, updated_by, updated_at)
			VALUES ('office-install', 'app.leafen.officeeditor', 'office-editor', ?, '', 'active', '', ?, '', ?)`,
			[]any{officeTestPackage, now, now}},
		{`INSERT INTO leafen_app_installs (id, app_id, slug, package_hash, permissions_hash, status, installed_by, installed_at, updated_by, updated_at, removed_at, removed_by)
			VALUES ('hangul-install', 'app.leafen.hwpviewer', 'hwp-viewer', ?, '', 'stopped', ?, ?, ?, ?, ?, ?)`,
			[]any{officeTestPackage, ownerID, now, ownerID, now, now, ownerID}},
		{`INSERT INTO leafen_app_grants (install_id, tenancy_key, subject, created_by, created) VALUES ('office-install', ?, '*', '', ?)`, []any{"org:" + organization, now}},
		{`INSERT INTO leafen_app_workspaces (install_id, tenancy_key, workspace_id, account_id, created) VALUES ('office-install', ?, 'office-workspace', 'office-account', ?)`,
			[]any{"org:" + organization, now}},
		{`INSERT INTO leafen_mcp_connections (id, owner_id, client_name, token_hash, created, app_install_id) VALUES ('office-connection', ?, 'Office Editor', 'office-connection-token', ?, 'office-install')`,
			[]any{ownerID, now}},
		{`INSERT INTO leafen_app_connections (install_id, tenancy_key, user_id, connection_id, created) VALUES ('office-install', ?, ?, 'office-connection', ?)`,
			[]any{"org:" + organization, ownerID, now}},
	} {
		if _, err := db.Exec(statement.query, statement.args...); err != nil {
			t.Fatalf("%s: %v", statement.query, err)
		}
	}
}

// openSiteData opens the stopped site's data file.
func openSiteData(t *testing.T, site *accessSite) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(site.dir, "data.db")+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatal(err)
	}
	return db
}
