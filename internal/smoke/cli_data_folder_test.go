package smoke

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDataFreeCommandsMakeNoDataFolder runs the commands that work without a
// server's data — the app commands on an app's own files, the doctor, help
// and a new backup recovery code — with --dir naming a folder that isn't
// there, before the command as the program's own help writes it: none of
// them makes that folder, or the ones above it.
func TestDataFreeCommandsMakeNoDataFolder(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the commands run the server program; skipped with -short")
	}
	leafenProgram, root := program(t), t.TempDir()
	_, door := ports(t)
	never := filepath.Join(root, "no-data-here")
	dir := filepath.Join(never, "data")
	app := filepath.Join(root, "approvals")
	for _, line := range []struct {
		args    []string
		answers string
	}{
		{[]string{"app", "init", app}, ""},
		{[]string{"app", "validate", app}, ""},
		{[]string{"app", "key", filepath.Join(root, "signing.key")}, ""},
		{[]string{"doctor"}, `"status":"ok"`},
		{[]string{"help"}, "Usage:"},
		{[]string{"backup-code"}, ""},
	} {
		out, err := tryLeafen(leafenProgram, dir, door, line.args...)
		if err != nil {
			t.Fatalf("leafen --dir %s %s: %v", dir, strings.Join(line.args, " "), err)
		}
		if !strings.Contains(out, line.answers) {
			t.Fatalf("leafen %s answered %q, not one holding %q", strings.Join(line.args, " "), out, line.answers)
		}
		if _, err := os.Stat(never); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("leafen --dir %s %s made %s, which it doesn't use (%v)", dir, strings.Join(line.args, " "), never, err)
		}
	}
	// A new app is the app platform's, its manifest as the platform names it.
	if _, err := os.Stat(filepath.Join(app, "leafen-service-app.json")); err != nil {
		t.Fatalf("app init made no app folder: %v", err)
	}
}
