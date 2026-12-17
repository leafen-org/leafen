package messenger

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
)

// What a user agent is drawn by, and whether the screens still run on it.
func TestUnsupportedSoftware(t *testing.T) {
	const mac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) "
	for agent, want := range map[string]struct {
		name string
		old  bool
	}{
		mac + "Chrome/110.0.0.0 Safari/537.36":                 {"Chrome", true},
		mac + "Chrome/145.0.0.0 Safari/537.36":                 {"Chrome", false},
		mac + "Chrome/109.0.0.0 Safari/537.36 Edg/109.0.1518.": {"Edge", true},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.3 Safari/605.1.15":                      {"Safari", true},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.4 Safari/605.1.15":                      {"Safari", false},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 15_8 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/120.0.0.0 Mobile/15E148 Safari/604.1": {"iOS", true},
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:102.0) Gecko/20100101 Firefox/102.0":                                                           {"Firefox", true},
		"curl/8.4.0": {"", false},
	} {
		if name, has, _, old := unsupported(agent); name != want.name || old != want.old {
			t.Errorf("%s: %s %s, old %v", agent, name, has, old)
		}
	}
}

// An administrator asks for who uses unsupported software: a zipped CSV of
// them comes to their own direct messages; a member may not ask.
func TestUnsupportedVersionsExport(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	now := time.Now()
	routes, service := serverChecked(t, func(checks *account.Checks) {
		checks.Sessions = func(_ context.Context, _ account.Identity, id string) ([]account.Session, error) {
			chrome := func(at string, used time.Time) account.Session {
				return account.Session{ID: "s" + at, Device: "macOS · Chrome", Created: used, LastUsed: used,
					UserAgent: "Mozilla/5.0 (Macintosh) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + at + ".0.0.0 Safari/537.36"}
			}
			if id == member {
				return []account.Session{chrome("90", now), chrome("145", now), chrome("80", now.AddDate(-1, 0, 0))}, nil
			}
			return []account.Session{chrome("145", now)}, nil
		}
	})
	filesFor(service)
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	who := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	if got := call(t, routes, member, "admin.users.unsupportedVersions.export", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member asked: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.unsupportedVersions.export", nil), "export")
	mine := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	direct := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": mine}), "open")["channel"].(map[string]any)["id"].(string)
	var message map[string]any
	until(t, "the list", func() bool {
		page, _ := call(t, routes, admin, "conversations.history", map[string]string{"channel": direct})["messages"].([]any)
		if len(page) == 0 {
			return false
		}
		message = page[0].(map[string]any)
		return true
	})
	files, _ := message["files"].([]any)
	if message["user"] != "USLACKBOT" || !strings.Contains(message["text"].(string), "1") || len(files) != 1 || files[0].(map[string]any)["name"] != "unsupported_versions.zip" {
		t.Fatalf("what came: %v", message)
	}
	file, err := service.Data().FileByID(t.Context(), files[0].(map[string]any)["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	kept, err := service.files.Open(t.Context(), file.StoredKey)
	if err != nil {
		t.Fatal(err)
	}
	defer kept.Close()
	whole, err := io.ReadAll(kept)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(whole), int64(len(whole)))
	if err != nil || len(archive.File) != 1 {
		t.Fatalf("the zip: %v", err)
	}
	inside, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	table, _ := io.ReadAll(inside)
	// The one old enough and used within six months alone.
	if rows := strings.Split(strings.TrimSpace(string(table)), "\n"); len(rows) != 2 || !strings.HasPrefix(rows[1], who+",") || !strings.Contains(rows[1], ",Chrome,90.0,111.0,") {
		t.Fatalf("the table: %s", table)
	}
}
