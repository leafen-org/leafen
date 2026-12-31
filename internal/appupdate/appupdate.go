// Package appupdate is the one rule of which new versions come by
// themselves: whether a newer version Leafen's own list has of an installed
// app is installed with no one asked, or waits for the server's administrator
// as each did before — the dot on the start screen and Update. The apps on the
// app platform (internal/platform) and the page plugins (internal/app) go by
// it alike: each finds out what it asks of its own kind of app, and what
// follows from that is decided here alone.
//
// A version waits where there is something for the administrator to see: one
// that asks more than they let the version installed, changes what people keep
// in their pages, or takes from another app what it uses. So does the app they
// didn't install from the list, and the version they went back from. What
// fails to install leaves the version before as it was, is told once and isn't
// tried again: the next version, or their press, is.
package appupdate

import (
	"encoding/json"
	"time"
)

// Wait is why a version doesn't come by itself, "" for one that does.
type Wait string

const (
	Elsewhere   Wait = "elsewhere"    // the version installed didn't come from Leafen's own list
	NotLater    Wait = "not_later"    // the list has the version installed, or an earlier one
	NeedsLeafen Wait = "needs_leafen" // it needs a newer Leafen than the server runs
	WentBack    Wait = "went_back"    // its administrator went back from it
	AsksMore    Wait = "asks_more"    // it asks more than was let
	OtherKey    Wait = "other_key"    // it is signed where the version installed wasn't
	PageData    Wait = "page_data"    // it changes what is kept in people's pages
	OthersUse   Wait = "others_use"   // another app uses what it drops, or makes do more
	Revoked     Wait = "revoked"      // a list the server trusts revokes it
	Unusable    Wait = "unusable"     // the app's own data can't be used now
	Failed      Wait = "failed"       // it didn't install
	Unread      Wait = "unread"       // its package didn't come
	Busy        Wait = "busy"         // the app is at work: looked at again soon
	Held        Wait = "held"         // nothing to do until something changes, as it was found before
)

const (
	// lookAgain is how long what made a version wait for the administrator is
	// held to, before its package is brought to see again: another app that
	// used what it drops may be gone since.
	lookAgain = 24 * time.Hour
	// tryAgain is how long after a package didn't come it is brought again.
	tryAgain = 5 * time.Hour
	// tellAfter is how many times a package didn't come before that is told:
	// an address that doesn't answer once is no news.
	tellAfter = 2
	// patience is how long a version waits for a moment no one has the app
	// open in a room: one left open for days holds it back no longer.
	patience = 24 * time.Hour
)

// Later says whether one version comes after another, by what installing one
// over the other does (account.Checks.VersionChange): each way asked, so that
// two versions it can't order come after neither.
func Later(change func(installed, next string) string) func(version, than string) bool {
	return func(version, than string) bool {
		return version != "" && than != "" && change != nil && change(than, version) == "update" && change(version, than) == "downgrade"
	}
}

// Listed is a version of an installed app as Leafen's list has it, before its package is brought.
type Listed struct {
	// Catalog and App are the list's id and the app's.
	Catalog, App string
	// Version is the list's, and Package its package's SHA-256.
	Version, Package string
	// NeedsLeafen says the server is older than the oldest Leafen it installs on.
	NeedsLeafen bool
}

// Installed is the version installed.
type Installed struct {
	Version string
	// Official says it came from Leafen's own list.
	Official bool
}

// Found is what a version's own package says of it, against the version installed.
type Found struct {
	NeedsLeafen, Revoked, OtherKey, AsksMore, PageData, OthersUse bool
}

// Kept is what a server remembers of an app's updates from one look to the next, kept beside the app.
type Kept struct {
	// Left is the version the administrator went back from, "" for none:
	// neither it nor one before it comes back by itself.
	Left string `json:"left,omitempty"`
	// Package is the package the rest is about, and Since when the list was first seen with it, in milliseconds.
	Package string `json:"package,omitempty"`
	Since   int64  `json:"since,omitempty"`
	// Waits is why it waits, as found At, and Tries how many times it didn't come.
	Waits Wait  `json:"waits,omitempty"`
	At    int64 `json:"at,omitempty"`
	Tries int   `json:"tries,omitempty"`
}

// ReadKept reads what Text wrote; what doesn't read is nothing remembered.
func ReadKept(text string) Kept {
	kept := Kept{}
	_ = json.Unmarshal([]byte(text), &kept)
	return kept
}

// Text is what is kept, as it is written: "" for nothing.
func (kept Kept) Text() string {
	if kept == (Kept{}) {
		return ""
	}
	raw, _ := json.Marshal(kept)
	return string(raw)
}

// Worth says whether a listed version is worth bringing now, "" where it is;
// a package seen for the first time begins what is remembered anew. later says
// whether one version comes after another.
func (kept *Kept) Worth(listed Listed, installed Installed, later func(version, than string) bool, now time.Time) Wait {
	switch {
	case !installed.Official:
		return Elsewhere
	case !later(listed.Version, installed.Version):
		return NotLater
	}
	if kept.Package != listed.Package {
		*kept = Kept{Left: kept.Left, Package: listed.Package, Since: now.UnixMilli()}
	}
	since := now.Sub(time.UnixMilli(kept.At))
	if since < 0 {
		// Found by a clock since put back: it is looked at again.
		since = max(tryAgain, lookAgain)
	}
	switch {
	case listed.NeedsLeafen:
		return NeedsLeafen
	case kept.Left != "" && !later(listed.Version, kept.Left):
		return WentBack
	case kept.Waits == Failed, kept.Waits == Unread && since < tryAgain, kept.Waits != "" && kept.Waits != Unread && since < lookAgain:
		return Held
	}
	return ""
}

// Says is why a listed version waits as far as is known now, "" for one that
// comes by itself at the next look: Worth, and for one found to wait before
// what it was found to wait for. Nothing is brought, and nothing remembered.
func (kept Kept) Says(listed Listed, installed Installed, later func(version, than string) bool, now time.Time) Wait {
	switch wait := kept.Worth(listed, installed, later, now); wait {
	case "", Held:
		return kept.Waits
	default:
		return wait
	}
}

// Waits says why a version waits by what its package was found to be, "" where it comes.
func (found Found) Waits() Wait {
	switch {
	case found.Revoked:
		return Revoked
	case found.NeedsLeafen:
		return NeedsLeafen
	case found.OtherKey:
		return OtherKey
	case found.AsksMore:
		return AsksMore
	case found.PageData:
		return PageData
	case found.OthersUse:
		return OthersUse
	}
	return ""
}

// WaitsFor remembers why the package waits.
func (kept *Kept) WaitsFor(wait Wait, now time.Time) { kept.Waits, kept.At = wait, now.UnixMilli() }

// DidNotCome remembers that the package didn't come, and says whether the administrator hears of it: once, as it keeps not coming.
func (kept *Kept) DidNotCome(now time.Time) (tell bool) {
	kept.WaitsFor(Unread, now)
	kept.Tries++
	return kept.Tries == tellAfter
}

// WaitedLong says whether the version has waited so long for a moment no one has the app open that it waits for one no more.
func (kept Kept) WaitedLong(now time.Time) bool {
	return now.Sub(time.UnixMilli(kept.Since)) >= patience
}

// AfterInstall is what is remembered once a version is installed: only the
// latest version the administrator went back from, where they did, until a
// version after it is installed.
func (kept Kept) AfterInstall(before, installed string, later func(version, than string) bool) Kept {
	left := kept.Left
	if later(before, installed) && (left == "" || later(before, left)) {
		left = before
	}
	if left != "" && !later(left, installed) {
		left = ""
	}
	return Kept{Left: left}
}

// Outcome is what came of an app's newer version.
type Outcome struct {
	// Wait is why it wasn't installed, "" where it was.
	Wait Wait
	// Names are the app's names by language, Version the version, and Target where the administrator sees the app.
	Names   map[string]string
	Version string
	Target  string
	// Tell says the administrators hear of it, and Err is why it failed, for the log.
	Tell bool
	Err  error
}
