//go:build leafen_release

package app

const releaseBuild = true

// What a release trusts and reads by itself, written here once the
// maintainers made the production keys (their private halves stay encrypted,
// off this repository): the key that signs the release notice and desktop
// update list, the address those lists are published under, and the
// official app catalog. Until the key is here a release build trusts none
// and won't start (release_keys.go).
var releaseNoticeKeys = map[string]string{
	"leafen-release-2026-11": "dPibCp2RRJHo-bXBgFwDgUMHsLlGzVJH_pjMJtmr62Q",
}

// officialReleaseListURL is the address the release's lists are under
// (release-v1.json, desktop-v2.json; docs/release-lists.md);
// LEAFEN_RELEASE_LIST_URL names another.
const officialReleaseListURL = "https://leafen.org/lists"

// The official app catalog: Leafen's one list of apps, both kinds — the
// index made from the leafen-org/apps repository's apps.json, at an address
// of Leafen's own that sends on to where it is published, so it can move
// with no update of the servers — and the list key
// `leafen app catalog` printed (docs/apps.md). Servers older than this read
// the page plugins' catalog.json each Leafen release still carries. While
// either is empty no catalog is trusted by itself. They
// are variables so a trial build can name a local catalog with -ldflags -X.
var (
	appOfficialCatalogURL = "https://leafen.org/apps/catalog.json"
	appOfficialCatalogKey = "PQ+krRjOgT4Cxa2Sg/AP4qyA+qNzCnqRkanfs0WduNU="
	// The list of what Leafen reviewed of all else people share (shared_list.go), signed with the same key.
	sharedListURL = "https://leafen.org/apps/shared.json"
)
