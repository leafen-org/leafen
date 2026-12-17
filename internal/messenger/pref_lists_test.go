package messenger

import (
	"fmt"
	"strings"
	"testing"
)

// A preference that is a list is changed by what is put in it or taken out,
// holds as many as anyone has, and says when it can hold no more.
func TestListPreferences(t *testing.T) {
	routes, _ := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	set := func(args ...string) map[string]any {
		asked := map[string]string{}
		for at := 0; at < len(args); at += 2 {
			asked[args[at]] = args[at+1]
		}
		return call(t, routes, admin, "users.prefs.set", asked)
	}
	kept := func(name string) string {
		value, _ := ok(t, call(t, routes, admin, "users.prefs.get", nil), "prefs")["prefs"].(map[string]any)[name].(string)
		return value
	}
	many := []string{}
	for i := range 150 {
		many = append(many, fmt.Sprintf("U%08d", i))
	}
	ok(t, set("name", "vip_users", "value", strings.Join(many, ",")), "a hundred and fifty")
	ok(t, set("name", "vip_users", "add", "UONEMORE"), "one more")
	ok(t, set("name", "vip_users", "add", "UONEMORE"), "the same again")
	ok(t, set("name", "vip_users", "remove", many[0]), "one less")
	if got := strings.Split(kept("vip_users"), ","); len(got) != 150 || got[0] != many[1] || got[149] != "UONEMORE" {
		t.Fatalf("the list: %d, %s … %s", len(got), got[0], got[len(got)-1])
	}
	for _, bad := range [][]string{{"name", "vip_users", "add", "not an id"}, {"name", "spellcheck", "add", "U1234"}} {
		if got := set(bad...); got["error"] != "invalid_value" {
			t.Fatalf("%v: %v", bad, got)
		}
	}
	for i := range 8000 {
		many = append(many, fmt.Sprintf("U%08d", 1000+i))
	}
	if got := set("name", "hidden_users", "value", strings.Join(many, ",")); got["error"] != "list_full" {
		t.Fatalf("too long a list: %v", got)
	}
	ok(t, set("name", "search_exclude", "add", "C12345"), "the first in an empty list")
	ok(t, set("name", "search_exclude", "remove", "C12345"), "the last out")
	if got := kept("search_exclude"); got != "" {
		t.Fatalf("left: %q", got)
	}
}
