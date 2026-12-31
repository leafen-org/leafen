package app

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAskedChangesSaidByWhatTheyAre: a field an agent's person is asked about
// is said to change wherever its value does, though what it was and what it
// will be read the same at a glance, and is left out only where it stays.
func TestAskedChangesSaidByWhatTheyAre(t *testing.T) {
	const operation, path = "PUT /organizations/{organizationId}/sharing-security-policy", "/organizations/organization001/sharing-security-policy"
	asked := func(language string, now, sent map[string]any) ([]string, int) {
		t.Helper()
		body, err := json.Marshal(sent)
		if err != nil {
			t.Fatal(err)
		}
		// What a route reads now comes as its answer does.
		answer, _ := json.Marshal(now)
		read := map[string]any{}
		if err := json.Unmarshal(answer, &read); err != nil {
			t.Fatal(err)
		}
		namer := &mcpActionNamer{language: language, operation: operation, names: map[string]string{}}
		words := namer.changes(mcpActionWords{}, func(string) map[string]any { return read }, path, body, sent, nil)
		lines := []string{}
		for _, change := range words.Changes {
			for _, line := range change.lines() {
				lines = append(lines, line.In(language))
			}
		}
		return lines, words.Unchanged
	}
	terms := func(last string) []any { return []any{"one", "two", "three", "four", "five", "six", last} }
	long := strings.Repeat("Ask before you share. ", 12)
	for _, one := range []struct {
		name      string
		now, sent any
		field     string
		says      []string
		never     []string
	}{
		{"a list past what is said of one", terms("secret"), terms("open"), "sensitiveTerms", []string{"open", "secret"}, nil},
		{"a size that rounds to the same", 1610612736, 1610612737, "storageLimitBytes", []string{"1610612736", "1610612737"}, nil},
		{"a long text's end", long + "Never outside.", long + "Outside too.", "reason", []string{"Never outside", "Outside too"}, nil},
	} {
		for _, language := range []string{"ko", "en"} {
			lines, unchanged := asked(language, map[string]any{one.field: one.now}, map[string]any{one.field: one.sent})
			said := strings.Join(lines, "\n")
			if unchanged != 0 || said == "" {
				t.Errorf("%s in %s: said to stay as it is: %q", one.name, language, said)
			}
			for _, part := range one.says {
				if !strings.Contains(said, part) {
					t.Errorf("%s in %s: %q doesn't say %q", one.name, language, said, part)
				}
			}
			if lines, unchanged := asked(language, map[string]any{one.field: one.now}, map[string]any{one.field: one.now}); unchanged != 1 || len(lines) != 0 {
				t.Errorf("%s in %s: sent as it is, said to change: %q", one.name, language, lines)
			}
		}
	}

	// As many fields as one request changes are each said.
	now, sent := map[string]any{}, map[string]any{}
	for _, name := range []string{"publicWebSharing", "externalEmailSharing", "guestAccess", "exports", "crossWorkspaceCopies", "pageAccessRequests", "viewLinks",
		"viewLinkSingleUseOnly", "viewLinkWithoutSecret", "userHtml", "pendingGuestPrivatePages", "guestInviteRequests", "restrictedPrivatePages"} {
		now[name], sent[name] = false, true
	}
	if lines, unchanged := asked("en", now, sent); len(lines) != len(sent) || unchanged != 0 {
		t.Errorf("%d of %d changed fields said, %d as unchanged", len(lines), len(sent), unchanged)
	}
}
