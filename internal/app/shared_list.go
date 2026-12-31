package app

import (
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

// Leafen's list of what it reviewed, of anything people share by a link: pages,
// channels, folders, an app's setup. It stands beside the app catalog, which
// it leaves as it is, and is signed with that catalog's key under its own
// words, so a signature of one is none of the other. A review is of bytes: a
// part is reviewed where its fingerprint and size, counted by this server, are
// a line's here (reviewedPart), and no word of a file or of another server
// makes it so. A build without apps reads it too.

const (
	sharedListSignatureMessage = "leafen-shared-list-v1\n"
	sharedListSchema           = 1
	sharedListKind             = "leafen-shared"
	// A list is at most this long, of this many entries, and of this many parts of
	// earlier versions, and as many taken back. One that would be longer isn't made
	// (share_cli_list.go), and one that is isn't read.
	sharedListMaxBytes   = 16 << 20
	sharedListMaxEntries = 5000
	sharedListMaxPassed  = 20000
	// sharedListHolds is how long the list last read says what is reviewed: past
	// it nothing is, as what was taken back since isn't known.
	sharedListHolds = 14 * 24 * time.Hour
	// sharedListAhead is how much later than this server's clock a list may say
	// it was made: a clock may be that far behind, and no list is from after it.
	sharedListAhead = 24 * time.Hour
	// sharedListID is Leafen's list's row in leafen_shared_lists.
	sharedListID = "official"
)

var (
	errSharedListInvalid  = errors.New(errorCodeSharedListInvalid)
	errSharedListNotFound = errors.New(errorCodeSharedListNotFound)

	sharedListDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	sharedListIDPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)*$`)
	sharedListRepoPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+$`)
)

// sharedList is the list as its key signed it. Entries and Revoked are the
// lines that read: one that doesn't is passed over, not the list with it.
type sharedList struct {
	Schema  int
	Serial  int64
	Made    time.Time
	Entries []sharedListEntry
	Passed  []sharedListPassed
	Revoked []sharedListRevoked
	// PassedOver says which lines didn't read, and why.
	PassedOver []string
}

// sharedListEntry is one file someone shares, at the latest version reviewed.
// Share is the file's own number (bringin.About.Share), and Gone says the file
// wasn't at its address, or was another, as the list was made: there is nothing
// to bring in by it, while whoever has the file has what was reviewed.
type sharedListEntry struct {
	Share       string              `json:"share,omitempty"`
	Gone        bool                `json:"gone,omitzero"`
	ID          string              `json:"id"`
	Version     string              `json:"version"`
	Repo        string              `json:"repo"`
	Maker       string              `json:"maker"`
	URL         string              `json:"url"`
	Bytes       int64               `json:"bytes"`
	SHA256      string              `json:"sha256"`
	Title       map[string]string   `json:"title"`
	Words       map[string]string   `json:"words,omitempty"`
	Uses        []string            `json:"uses"`
	License     string              `json:"license"`
	NeedsLeafen string              `json:"needsLeafen,omitempty"`
	Updated     string              `json:"updated"`
	Pictures    []sharedListPicture `json:"pictures,omitempty"`
	Roles       []sharedListRole    `json:"roles,omitempty"`
	Parts       []sharedListPart    `json:"parts"`
}

// sharedListPicture is a picture of it, as it was when it was reviewed.
type sharedListPicture struct {
	URL    string `json:"url"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// sharedListRole is what a role of the file's is called.
type sharedListRole struct {
	ID   string            `json:"id"`
	Name map[string]string `json:"name"`
}

// sharedListPart is a part of the file, by what its fingerprint is of.
type sharedListPart struct {
	N       int               `json:"n"`
	Kind    string            `json:"kind"`
	Version int               `json:"version"`
	Bytes   int64             `json:"bytes"`
	SHA256  string            `json:"sha256"`
	Title   map[string]string `json:"title,omitempty"`
	Needs   []bringin.Need    `json:"needs,omitempty"`
	Holds   bringin.Contents  `json:"holds"`
}

func (part sharedListPart) fingerprint() string {
	return bringin.Fingerprint(part.Kind, part.Version, part.SHA256)
}

// sharedListPassed is a part of an earlier version, reviewed as it was and not
// taken back: whoever has that version has what was reviewed. Its words are that
// version's.
type sharedListPassed struct {
	Fingerprint string            `json:"fingerprint"`
	Bytes       int64             `json:"bytes"`
	Entry       string            `json:"entry"`
	Version     string            `json:"version"`
	Maker       string            `json:"maker,omitempty"`
	License     string            `json:"license,omitempty"`
	Title       map[string]string `json:"title"`
	Needs       []bringin.Need    `json:"needs,omitempty"`
	Roles       []sharedListRole  `json:"roles,omitempty"`
}

// sharedListRevoked is a part taken back, by its fingerprint.
type sharedListRevoked struct {
	Fingerprint string            `json:"fingerprint"`
	Entry       string            `json:"entry"`
	Version     string            `json:"version"`
	Reason      map[string]string `json:"reason"`
	At          string            `json:"at"`
}

// verifySharedList reads a list its key signed.
func verifySharedList(keyText string, raw, signature []byte) (sharedList, error) {
	if len(raw) > sharedListMaxBytes {
		return sharedList{}, refuse(errSharedListInvalid, "the list is over %d bytes", sharedListMaxBytes)
	}
	if !sharedListSigned(keyText, raw, signature) {
		return sharedList{}, refuse(errSharedListInvalid, "the signature isn't the list key's for this list")
	}
	return parseSharedList(raw)
}

// sharedListSigned reports whether the list key signed these bytes as this list.
func sharedListSigned(keyText string, raw, signature []byte) bool {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(keyText))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return false
	}
	signed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	return err == nil && ed25519.Verify(key, append([]byte(sharedListSignatureMessage), raw...), signed)
}

// parseSharedList reads a list's lines. What is wrong with the list itself
// refuses it; a line this Leafen can't read is passed over, as a later Leafen
// may write one.
func parseSharedList(raw []byte) (sharedList, error) {
	written := struct {
		Schema  int               `json:"schema"`
		List    string            `json:"list"`
		Serial  int64             `json:"serial"`
		Made    time.Time         `json:"made"`
		Entries []json.RawMessage `json:"entries"`
		Passed  []json.RawMessage `json:"passed"`
		Revoked []json.RawMessage `json:"revoked"`
	}{}
	if err := json.Unmarshal(raw, &written); err != nil {
		return sharedList{}, refuse(errSharedListInvalid, "the list isn't one in JSON")
	}
	switch {
	case written.Schema != sharedListSchema:
		return sharedList{}, refuse(errSharedListInvalid, "the list's schema is %d, not %d", written.Schema, sharedListSchema)
	case written.List != sharedListKind:
		return sharedList{}, refuse(errSharedListInvalid, "the list is %q, not %q", written.List, sharedListKind)
	case written.Serial < 1:
		return sharedList{}, refuse(errSharedListInvalid, "the list has no serial")
	case written.Made.IsZero():
		return sharedList{}, refuse(errSharedListInvalid, "the list doesn't say when it was made")
	case len(written.Entries) > sharedListMaxEntries:
		return sharedList{}, refuse(errSharedListInvalid, "the list has over %d entries", sharedListMaxEntries)
	case len(written.Passed) > sharedListMaxPassed || len(written.Revoked) > sharedListMaxPassed:
		return sharedList{}, refuse(errSharedListInvalid, "the list has over %d parts of earlier versions, or revoked", sharedListMaxPassed)
	}
	list := sharedList{Schema: written.Schema, Serial: written.Serial, Made: written.Made,
		Entries: []sharedListEntry{}, Passed: []sharedListPassed{}, Revoked: []sharedListRevoked{}}
	named := map[string]bool{}
	for at, line := range written.Entries {
		entry := sharedListEntry{}
		problem := "isn't an entry in JSON"
		if json.Unmarshal(line, &entry) == nil {
			if problem = sharedListEntryProblem(entry); problem == "" && named[entry.ID] {
				problem = "is listed twice"
			}
		}
		if problem != "" {
			list.PassedOver = append(list.PassedOver, fmt.Sprintf("entries[%d] (%q) %s", at, entry.ID, problem))
			continue
		}
		named[entry.ID] = true
		list.Entries = append(list.Entries, entry)
	}
	for at, line := range written.Passed {
		passed := sharedListPassed{}
		if json.Unmarshal(line, &passed) != nil || !sharedListFingerprint(passed.Fingerprint) || passed.Entry == "" || passed.Version == "" || passed.Title["en"] == "" {
			list.PassedOver = append(list.PassedOver, fmt.Sprintf("passed[%d] (%q) has no fingerprint, entry, version or title", at, passed.Entry))
			continue
		}
		list.Passed = append(list.Passed, passed)
	}
	for at, line := range written.Revoked {
		revoked := sharedListRevoked{}
		if json.Unmarshal(line, &revoked) != nil || !sharedListFingerprint(revoked.Fingerprint) {
			list.PassedOver = append(list.PassedOver, fmt.Sprintf("revoked[%d] (%q) has no fingerprint", at, revoked.Entry))
			continue
		}
		list.Revoked = append(list.Revoked, revoked)
	}
	return list, nil
}

// sharedListEntryProblem says why a line can't be used, "" where it can: what
// finds and shows it. A use or a license this Leafen has no word for is none.
func sharedListEntryProblem(entry sharedListEntry) string {
	switch {
	case !sharedListIDPattern.MatchString(entry.ID) || len(entry.ID) > 100:
		return "has an id that isn't lowercase words joined by dots and hyphens"
	case entry.Version == "" || len(entry.Version) > 64:
		return "has no version"
	case !sharedListRepoPattern.MatchString(entry.Repo) || entry.Maker == "":
		return "doesn't say whose repository it is in"
	case !allowedReleaseManifestURL(entry.URL):
		return "has no https address"
	case readBringInLink(entry.URL, func(string) bool { return false }).leads():
		// What a link gives is whatever its Leafen makes for it then, and not the bytes that were reviewed.
		return "has a link of someone's Leafen for its file's address"
	case entry.Bytes < 1 || !sharedListDigestPattern.MatchString(entry.SHA256):
		return "has no size or digest of its file"
	case entry.Title["en"] == "":
		return "has no title in English"
	case entry.License == "" || len(entry.License) > 64:
		return "has no license"
	case len(entry.Parts) < 1 || len(entry.Parts) > bringin.PartsMost:
		return fmt.Sprintf("has %d parts, not 1 to %d", len(entry.Parts), bringin.PartsMost)
	}
	if len(entry.Pictures) > sharedPicturesMost {
		return fmt.Sprintf("has over %d pictures", sharedPicturesMost)
	}
	for _, picture := range entry.Pictures {
		if !allowedReleaseManifestURL(picture.URL) || picture.Bytes < 1 || !sharedListDigestPattern.MatchString(picture.SHA256) {
			return "has a picture with no https address, size or digest"
		}
	}
	seen := map[int]bool{}
	for _, part := range entry.Parts {
		if part.N < 1 || seen[part.N] || part.Bytes < 0 || !sharedListFingerprint(part.fingerprint()) {
			return fmt.Sprintf("has a part %d with no fingerprint", part.N)
		}
		seen[part.N] = true
	}
	return ""
}

// sharedListFingerprint reports whether it reads as bringin.Fingerprint writes one.
func sharedListFingerprint(text string) bool {
	named, digest, found := strings.Cut(text, ":")
	kind, version, versioned := strings.Cut(named, "@")
	return found && versioned && bringInKindPattern.MatchString(kind) && regexpWholeNumber.MatchString(version) && sharedListDigestPattern.MatchString(digest)
}

var regexpWholeNumber = regexp.MustCompile(`^[1-9][0-9]{0,5}$`)

// storedSharedList is the row of the list as it was last read, without the list.
type storedSharedList struct {
	URL       string `db:"url"`
	PublicKey string `db:"public_key"`
	Serial    int64  `db:"serial"`
	MadeAt    int64  `db:"made_at"`
	FetchedAt int64  `db:"fetched_at"`
	LastError string `db:"last_error"`
}

func loadStoredSharedList(app core.App) (storedSharedList, error) {
	stored := storedSharedList{}
	err := app.DB().NewQuery(`SELECT [[url]], [[public_key]], [[serial]], [[made_at]], [[fetched_at]], [[last_error]]
		FROM {{leafen_shared_lists}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": sharedListID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return storedSharedList{}, nil
	}
	return stored, err
}

// loadSharedListText is the list itself, as its key signed it, "" for none read yet.
func loadSharedListText(app core.App) (string, error) {
	text := ""
	err := app.DB().NewQuery(`SELECT [[list_json]] FROM {{leafen_shared_lists}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": sharedListID}).Row(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return text, err
}

// heldSharedList is the list this server has, ready to be asked.
type heldSharedList struct {
	// of is the row it was made of: the list, up to 8 MB, is read again once that changed.
	of   storedSharedList
	list sharedList
	// parts are by their fingerprint, entries by their ID, and what was taken back
	// by its bytes' digest: they are as bad read as another kind.
	parts   map[string][]heldSharedPart
	revoked map[string]sharedListRevoked
	entries map[string]*sharedListEntry
	// FetchedAt is when it was last read, zero for never; Stale says that is too
	// long ago for anything to be reviewed by it, and LastError why it wasn't since.
	FetchedAt time.Time
	Stale     bool
	LastError string
}

// heldSharedPart is a part reviewed, at its size, and what the list says of it.
type heldSharedPart struct {
	bytes int64
	said  *reviewedEntry
}

const heldSharedListStoreKey = "leafenHeldSharedList"

// readHeldSharedList answers the list as it was last read, never nil. It was
// verified before it was kept (keepSharedList), so it is read, not verified, here.
func readHeldSharedList(app core.App, now time.Time) (*heldSharedList, error) {
	stored, err := loadStoredSharedList(app)
	if err != nil {
		return nil, err
	}
	why := stored.LastError
	stored.LastError = ""
	// One an earlier build's key signed is none of this build's.
	if stored.PublicKey != appOfficialCatalogKey {
		stored = storedSharedList{}
	}
	answer := heldSharedList{}
	if last, ok := app.Store().Get(heldSharedListStoreKey).(*heldSharedList); ok && last.of == stored {
		answer = *last
	} else {
		text := ""
		if stored.MadeAt > 0 {
			if text, err = loadSharedListText(app); err != nil {
				return nil, err
			}
		}
		answer = indexSharedList(text)
		answer.of = stored
		kept := answer
		app.Store().Set(heldSharedListStoreKey, &kept)
	}
	answer.LastError = why
	if stored.FetchedAt > 0 && stored.MadeAt > 0 {
		answer.FetchedAt = time.UnixMilli(stored.FetchedAt)
	}
	// By when it was made as well as read: whoever stands between may go on
	// giving one from before something was taken back, whose signature is right.
	// The list is signed again each week, changed or not. And read later than
	// now, by a clock put back since, it isn't known how long ago that was.
	made := time.UnixMilli(stored.MadeAt)
	answer.Stale = answer.FetchedAt.IsZero() || now.Sub(answer.FetchedAt).Abs() > sharedListHolds ||
		now.Sub(made) > sharedListHolds || made.Sub(now) > sharedListAhead
	return &answer, nil
}

func indexSharedList(raw string) heldSharedList {
	held := heldSharedList{parts: map[string][]heldSharedPart{}, revoked: map[string]sharedListRevoked{}, entries: map[string]*sharedListEntry{}}
	if raw == "" {
		return held
	}
	list, err := parseSharedList([]byte(raw))
	if err != nil {
		return held
	}
	held.list = list
	for at := range held.list.Entries {
		entry := &held.list.Entries[at]
		held.entries[entry.ID] = entry
		for n := range entry.Parts {
			part := &entry.Parts[n]
			held.parts[part.fingerprint()] = append(held.parts[part.fingerprint()], heldSharedPart{bytes: part.Bytes, said: entry.said(part)})
		}
	}
	for _, passed := range held.list.Passed {
		held.parts[passed.Fingerprint] = append(held.parts[passed.Fingerprint], heldSharedPart{bytes: passed.Bytes, said: &reviewedEntry{
			ID: passed.Entry, Version: passed.Version, Maker: passed.Maker, License: passed.License, Title: passed.Title,
			Roles: sharedRoleNames(passed.Roles), Needs: passed.Needs}})
	}
	for _, revoked := range held.list.Revoked {
		held.revoked[revoked.digest()] = revoked
	}
	return held
}

// reviewedPart is the reviewed entry whose part this is, by its fingerprint and
// size as they were counted here, nil for one that wasn't reviewed, was taken
// back, or while the list couldn't be read. revoked says why it was taken back.
func reviewedPart(app core.App, kind string, version int, sha256 string, bytes int64) (entry *reviewedEntry, revoked map[string]string, err error) {
	held, err := readHeldSharedList(app, time.Now())
	if err != nil {
		return nil, nil, err
	}
	entry, revoked = held.reviewed(kind, version, sha256, bytes)
	// A kind no service here has, as a page plugin is one, is one this Leafen
	// doesn't know yet, whatever the list has of it.
	if _, known := bringInOf(kind); !known {
		entry = nil
	}
	return entry, revoked, nil
}

func (held *heldSharedList) reviewed(kind string, version int, sha256 string, bytes int64) (*reviewedEntry, map[string]string) {
	// One taken back stays so however long ago the list was read.
	if back, taken := held.revoked[sha256]; taken {
		return nil, back.why()
	}
	if held.Stale {
		return nil, nil
	}
	for _, each := range held.parts[bringin.Fingerprint(kind, version, sha256)] {
		if each.bytes == bytes {
			return each.said, nil
		}
	}
	return nil, nil
}

// digest is of the bytes taken back.
func (revoked sharedListRevoked) digest() string {
	_, digest, _ := strings.Cut(revoked.Fingerprint, ":")
	return digest
}

// why is the reason it was taken back, never empty.
func (revoked sharedListRevoked) why() map[string]string {
	if len(revoked.Reason) == 0 {
		return map[string]string{"en": "Leafen revoked its review."}
	}
	return revoked.Reason
}

// said is what the entry says of a part of it.
func (entry *sharedListEntry) said(part *sharedListPart) *reviewedEntry {
	said := &reviewedEntry{ID: entry.ID, Version: entry.Version, Maker: entry.Maker, License: entry.License,
		Title: entry.Title, Whole: entry.Title, Words: entry.Words, Roles: sharedRoleNames(entry.Roles)}
	if part != nil {
		said.Needs = part.Needs
		if len(part.Title) > 0 {
			said.Title = part.Title
		}
	}
	return said
}

func sharedRoleNames(roles []sharedListRole) map[string]map[string]string {
	names := map[string]map[string]string{}
	for _, role := range roles {
		names[role.ID] = role.Name
	}
	return names
}

// reviewedByShare is the reviewed entry the list keeps under a file's own
// number (bringin.About.Share), nil for none, or for one this server can't
// bring in. Anyone can write another's number, so it only finds what to offer
// instead of the file: a part is reviewed by reviewedPart alone.
func reviewedByShare(app core.App, share string) (*reviewedEntry, error) {
	if share == "" {
		return nil, nil
	}
	held, err := readHeldSharedList(app, time.Now())
	if err != nil {
		return nil, err
	}
	var found *sharedListEntry
	for id := range held.entries {
		if held.entries[id].Share != share {
			continue
		}
		// A number two entries go by is no one's to be offered by.
		if found != nil {
			return nil, nil
		}
		found = held.entries[id]
	}
	if found == nil || found.unfit("en") != nil || held.shownEntry(found.ID) == nil {
		return nil, nil
	}
	return found.said(nil), nil
}
