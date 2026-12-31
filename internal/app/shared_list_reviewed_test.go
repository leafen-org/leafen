package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/bringin"
)

// What Leafen's list says is reviewed is the bytes it names, read as it names
// them, and nothing else: an earlier version that passed is reviewed as itself,
// one revoked isn't whatever else the list has of it, and a list read too long
// ago reviews nothing, yet still revokes.
func TestAPartIsReviewedAsTheListHasItsBytes(t *testing.T) {
	digest := func(n int) string { return strings.Repeat(fmt.Sprint(n), 64) }
	part := func(n int, bytes int) string {
		return fmt.Sprintf(`{"n":1,"kind":"pages.page","version":1,"bytes":%d,"sha256":"%s","holds":{},"needs":[{"service":"drive"}]}`, bytes, digest(n))
	}
	entry := func(id string, more string, parts ...string) string {
		return fmt.Sprintf(`{"id":"%s","version":"v2","repo":"someone/things","maker":"someone","url":"https://github.com/x","bytes":9,"sha256":"%s",
			"title":{"en":"The second"},"license":"CC0-1.0","updated":"2026-12-30","roles":[{"id":"r1","name":{"en":"Treasurer"}}],"parts":[%s]%s}`, id, digest(9), strings.Join(parts, ","), more)
	}
	held := indexSharedList(fmt.Sprintf(`{"schema":1,"list":"leafen-shared","serial":3,"made":"2026-12-30T00:00:00Z",
		"entries":[%s,%s],
		"passed":[{"fingerprint":"pages.page@1:%s","bytes":20,"entry":"club.start","version":"v1","maker":"someone","title":{"en":"The first"},"roles":[{"id":"r1","name":{"en":"Keeper"}}]},
			{"fingerprint":"pages.page@1:%s","bytes":40,"entry":"club.start","version":"v0","title":{"en":"Revoked"}}],
		"revoked":[{"fingerprint":"messenger.channel@1:%s","entry":"club.start","version":"v0","reason":{"en":"Why."}},
			{"fingerprint":"pages.page@1:%s","entry":"other.start","version":"v2","reason":{}}]}`,
		entry("club.start", `,"share":"sh_club"`, part(1, 10)), entry("other.start", "", part(5, 50)), digest(2), digest(4), digest(4), digest(5)))
	for _, each := range []struct {
		what, kind     string
		version, n     int
		bytes          int64
		title, keeper  string
		called, reason string
	}{
		{what: "as listed", kind: "pages.page", version: 1, n: 1, bytes: 10, title: "The second", keeper: "Treasurer", called: "v2"},
		{what: "an earlier version, by its own words", kind: "pages.page", version: 1, n: 2, bytes: 20, title: "The first", keeper: "Keeper", called: "v1"},
		{what: "another size", kind: "pages.page", version: 1, n: 1, bytes: 11},
		{what: "read as another kind", kind: "messenger.channel", version: 1, n: 1, bytes: 10},
		{what: "read at another version", kind: "pages.page", version: 2, n: 1, bytes: 10},
		{what: "other bytes", kind: "pages.page", version: 1, n: 3, bytes: 10},
		{what: "passed and revoked, revoked as another kind", kind: "pages.page", version: 1, n: 4, bytes: 40, reason: "Why."},
		{what: "listed and revoked, with no reason written", kind: "pages.page", version: 1, n: 5, bytes: 50, reason: "Leafen revoked its review."},
	} {
		for _, stale := range []bool{false, true} {
			held.Stale = stale
			said, revoked := held.reviewed(each.kind, each.version, digest(each.n), each.bytes)
			if revoked["en"] != each.reason {
				t.Errorf("%s (stale %v): revoked %q, not %q", each.what, stale, revoked["en"], each.reason)
			}
			if each.title == "" || stale {
				if said != nil {
					t.Errorf("%s (stale %v): reviewed as %+v", each.what, stale, said)
				}
				continue
			}
			if said == nil || said.Title["en"] != each.title || said.Version != each.called || said.Roles["r1"]["en"] != each.keeper || said.ID != "club.start" {
				t.Errorf("%s: %+v", each.what, said)
			}
		}
	}
	held.Stale = false
	shown := []string{}
	for _, each := range held.shown() {
		shown = append(shown, each.ID)
	}
	if fmt.Sprint(shown) != "[club.start]" {
		t.Errorf("shown: %v", shown)
	}
	if held.Stale = time.Since(time.Now().Add(-15*24*time.Hour)) > sharedListHolds; !held.Stale || len(held.shown()) != 0 {
		t.Errorf("a list read 15 days ago shows %d", len(held.shown()))
	}
	if bringin.Fingerprint("pages.page", 1, digest(1)) != held.list.Entries[0].Parts[0].fingerprint() {
		t.Error("a line's fingerprint is another than the file's")
	}
}

// The list names a file by its bytes: where a link of someone's Leafen would
// say anew what it gives, there is nothing to bring in.
func TestTheListLeadsToFilesAlone(t *testing.T) {
	token := strings.Repeat("a", 43)
	for address, listed := range map[string]bool{
		"https://github.com/someone/things/releases/download/v1/club.leafenshare": true, "https://files.test/club.leafenshare": true,
		"https://leafen.test/take/" + token: false, "https://leafen.test/take/" + token + "?from=club.leafenshare": false, "https://leafen.test/x/../take/" + token: false,
		"https://leafen.test/site/club": false, "https://leafen.test/pages/share/club.leafenshare": false, "http://files.test/club.leafenshare": false,
	} {
		held := indexSharedList(fmt.Sprintf(`{"schema":1,"list":"leafen-shared","serial":3,"made":"2026-12-30T00:00:00Z","entries":[{"id":"club.start","version":"v1","repo":"someone/things",
			"maker":"someone","url":%q,"bytes":9,"sha256":"%s","title":{"en":"Club"},"license":"CC0-1.0","updated":"2026-12-30","parts":[{"n":1,"kind":"pages.page","version":1,"bytes":1,"sha256":"%s","holds":{}}]}]}`,
			address, strings.Repeat("9", 64), strings.Repeat("1", 64)))
		if is := held.entries["club.start"] != nil; is != listed {
			t.Errorf("%s: listed %v", address, is)
		}
	}
}
