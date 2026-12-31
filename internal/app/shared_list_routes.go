package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// Leafen's signed list of what it reviewed among what people shared: looking
// through it, its pictures, which this server fetches and shows only as the
// list signed them, and, for an administrator, what of it was taken back after it
// came in here. Whether a part is one of it is told by the part's fingerprint
// alone (bringin.Fingerprint), which this server counts.

func registerSharedListRoutes(event *core.ServeEvent) {
	event.Router.Route(sharedListEntriesMethod, apiRoot+sharedListEntriesPath, serveSharedList)
	event.Router.Route(sharedListRevokedMethod, apiRoot+sharedListRevokedPath, serveSharedListRevoked)
	event.Router.Route(sharedListEntryMethod, apiRoot+sharedListEntryPath, serveSharedListEntry)
	event.Router.Route(sharedListPictureMethod, apiRoot+sharedListPicturePath, serveSharedListPicture)
}

func sharedListFailed(event *core.RequestEvent, err error) error {
	event.App.Logger().Warn("leafen shared list not read", "error", err)
	return apiError(event, http.StatusInternalServerError, errorCodeSharedListFailed, "The reviewed list couldn’t be read. Try again.")
}

// sharedListLanguage is the language whoever asks reads Leafen in: the list's words come in any.
func sharedListLanguage(event *core.RequestEvent) string {
	person, _ := accountIdentity(event)
	return personLanguageCode(event.App, person.UserID, event.Request)
}

func sharedListMissing(event *core.RequestEvent) error {
	return apiError(event, http.StatusNotFound, errorCodeSharedListNotFound, "The reviewed list doesn’t have this.")
}

// serveSharedList answers what was reviewed, the latest first, a window at a
// time: of one use, of one kind, with these words in what it says. While what
// was read last is too old to go by, it has none.
func serveSharedList(event *core.RequestEvent) error {
	asked := event.Request.URL.Query()
	use, kind, words := asked.Get("use"), asked.Get("kind"), strings.TrimSpace(asked.Get("words"))
	if len([]rune(words)) > sharedListWordsRunes || len(use) > sharedListWordsRunes || len(kind) > sharedListWordsRunes {
		return apiError(event, http.StatusBadRequest, errorCodeSharedListInvalid, "That’s too long to look for.")
	}
	// The list answers in its own time.
	giveTurnsBack(event.Request)
	held, err := freshSharedList(event.Request.Context(), event.App)
	if err != nil {
		return sharedListFailed(event, err)
	}
	answer := sharedListResponse{Entries: []sharedEntry{}, Stale: held.Stale}
	if !held.FetchedAt.IsZero() {
		answer.FetchedAt = held.FetchedAt.UnixMilli()
	}
	language := sharedListLanguage(event)
	for _, entry := range held.shown() {
		if !entry.isFor(use) || kind != "" && !slices.Contains(entry.kinds(), kind) || !entry.says(words, language) {
			continue
		}
		if cursor := asked.Get("cursor"); cursor != "" && strings.Compare(entry.place(), cursor) >= 0 {
			continue
		}
		if len(answer.Entries) == sharedListWindow {
			answer.NextCursor = answer.Entries[sharedListWindow-1].Updated + "/" + answer.Entries[sharedListWindow-1].ID
			break
		}
		answer.Entries = append(answer.Entries, sharedEntryShown(entry, language))
	}
	return event.JSON(http.StatusOK, answer)
}

func serveSharedListEntry(event *core.RequestEvent) error {
	giveTurnsBack(event.Request)
	held, err := freshSharedList(event.Request.Context(), event.App)
	if err != nil {
		return sharedListFailed(event, err)
	}
	entry := held.shownEntry(event.Request.PathValue("entryId"))
	if entry == nil {
		return sharedListMissing(event)
	}
	return event.JSON(http.StatusOK, sharedEntryShown(entry, sharedListLanguage(event)))
}

// shown are the entries to look through, the latest first: none while the list
// is too old, and none with a part taken back.
func (held *heldSharedList) shown() []*sharedListEntry {
	entries := []*sharedListEntry{}
	for id := range held.entries {
		if entry := held.shownEntry(id); entry != nil {
			entries = append(entries, entry)
		}
	}
	slices.SortFunc(entries, func(one, other *sharedListEntry) int { return strings.Compare(other.place(), one.place()) })
	return entries
}

func (held *heldSharedList) shownEntry(id string) *sharedListEntry {
	entry := held.entries[id]
	if entry == nil || held.Stale {
		return nil
	}
	for _, part := range entry.Parts {
		if _, taken := held.revoked[part.SHA256]; taken {
			return nil
		}
	}
	return entry
}

// place is where an entry stands among them all, which a window goes on from.
func (entry *sharedListEntry) place() string { return entry.Updated + "/" + entry.ID }

// sharedListUses are what the shared things are for, as the screens name them.
var sharedListUses = []string{"business", "customers", "team", "planning", "clubs", "study", "home"}

// sharedListUseOther asks for those of a use only a later Leafen has a name for.
const sharedListUseOther = "other"

func (entry *sharedListEntry) isFor(use string) bool {
	if use == sharedListUseOther {
		return !slices.ContainsFunc(entry.Uses, func(each string) bool { return slices.Contains(sharedListUses, each) })
	}
	return use == "" || slices.Contains(entry.Uses, use)
}

func (entry *sharedListEntry) kinds() []string {
	kinds := []string{}
	for _, part := range entry.Parts {
		if !slices.Contains(kinds, part.Kind) {
			kinds = append(kinds, part.Kind)
		}
	}
	return kinds
}

// says looks for each word in what a person sees of the entry, and in its English.
func (entry *sharedListEntry) says(words, language string) bool {
	said := strings.ToLower(strings.Join([]string{inLanguage(entry.Title, language), inLanguage(entry.Words, language), entry.Title["en"], entry.Words["en"], entry.Maker}, "\n"))
	for _, word := range strings.Fields(strings.ToLower(words)) {
		if !strings.Contains(said, word) {
			return false
		}
	}
	return true
}

func sharedEntryShown(entry *sharedListEntry, language string) sharedEntry {
	shown := sharedEntry{ID: entry.ID, Version: entry.Version, Kinds: entry.kinds(), Uses: append([]string{}, entry.Uses...),
		Title: appOneLine(inLanguage(entry.Title, language), takeLinkTitleRunes), Words: inLanguage(entry.Words, language),
		Maker: entry.Maker, Repo: entry.Repo, License: entry.License, Updated: entry.Updated, NeedsLeafen: entry.NeedsLeafen,
		Holds: entry.holds(), Needs: entry.needs(), Bytes: entry.Bytes, Pictures: []string{}, Why: entry.unfit(language)}
	shown.Fits = shown.Why == nil
	for n := range entry.Pictures {
		shown.Pictures = append(shown.Pictures, apiRoot+"/shared-list/"+url.PathEscape(entry.ID)+"/pictures/"+strconv.Itoa(n+1))
	}
	return shown
}

// holds is what all its parts hold together.
func (entry *sharedListEntry) holds() bringin.Contents {
	all := bringin.Contents{}
	for _, part := range entry.Parts {
		for _, count := range part.Holds.Counts {
			at := slices.IndexFunc(all.Counts, func(one bringin.Count) bool { return one.Of == count.Of })
			if at < 0 {
				all.Counts = append(all.Counts, count)
				continue
			}
			all.Counts[at].N += count.N
		}
		all.Risky = append(all.Risky, part.Holds.Risky...)
		for what, count := range part.Holds.Shut {
			if all.Shut == nil {
				all.Shut = map[bringin.HeldWhat]int{}
			}
			all.Shut[what] += count
		}
	}
	return all
}

func (entry *sharedListEntry) needs() []bringin.Need {
	needs, named := []bringin.Need{}, map[string]bool{}
	for _, part := range entry.Parts {
		for _, need := range part.Needs {
			name := "service:" + need.Service
			if need.App != nil {
				name = "app:" + need.App.ID
			} else if need.Plugin != nil {
				name = "plugin:" + need.Plugin.ID
			}
			if !named[name] {
				named[name] = true
				needs = append(needs, need)
			}
		}
	}
	return needs
}

// unfit says why this server can't take any of it, nil where it can.
func (entry *sharedListEntry) unfit(language string) *bringInSaid {
	if entry.Gone {
		return sharedListSays("gone", meant.SharedGone, language)
	}
	if needed := leafenNeeded(entry.NeedsLeafen); needed != "" {
		return sharedListSays("needs_leafen", meant.SharedNeedsLeafen(meant.Name(needed)), language)
	}
	for _, part := range entry.Parts {
		if filler, known := bringInOf(part.Kind); known && filler.reads(part.Version) {
			return nil
		}
	}
	return sharedListSays("kind_unknown", meant.SharedKindUnknown, language)
}

func sharedListSays(code string, line meant.Line, language string) *bringInSaid {
	return &bringInSaid{Code: code, Means: line.Means, Of: line.Of, Text: line.In(textLanguageOfCode(language))}
}

// serveSharedListRevoked answers an administrator what is here of what the list
// took back, and what each left on: its name as the list has it, and for a page
// they may not read no words of it, only how many and where they send.
func serveSharedListRevoked(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	giveTurnsBack(event.Request)
	if _, err := freshSharedList(event.Request.Context(), event.App); err != nil {
		return sharedListFailed(event, err)
	}
	administrator, _ := accountIdentity(event)
	parts, err := revokedPartsHere(event.App, time.Now())
	if err != nil {
		return sharedListFailed(event, err)
	}
	language := sharedListLanguage(event)
	answer := sharedRevokedResponse{Items: []sharedRevokedItem{}}
	for _, part := range parts {
		kept, err := revokedPartHeld(event.Request.Context(), event.App, administrator, part)
		if err != nil && !errors.Is(err, errBringInNotReady) {
			return sharedListFailed(event, err)
		}
		why := inLanguage(part.Why, language)
		answer.Items = append(answer.Items, sharedRevokedItem{BringIn: part.BringIn, Part: part.Part, Why: why, At: part.At, By: part.By, BroughtAt: part.In, Held: kept,
			Entry: reviewedShare{ID: part.Entry, Title: inLanguage(part.Name, language), Version: part.Version, Maker: part.Maker,
				Revoked: &reviewedTakenBack{Why: why, At: part.At}}})
	}
	return event.JSON(http.StatusOK, answer)
}

// heldOfRevoked are how a kind's service tells all that came in shut with a part,
// whoever may see it: only what was revoked is asked for so, and what is its
// people's is taken off before it is told. A kind with none is asked as the
// administrator, whom its service tells what they may turn off.
var heldOfRevoked = map[string]func(app core.App, bringIn string, part int) ([]bringin.Held, error){}

// revokedPartHeld is what of a revoked part stands on this server, by the IDs it
// is turned off by, for an administrator who may not see where it is: that it
// runs and where it sends to, and nothing of its page — no name, and not what
// it sends, a mail's subject among it.
func revokedPartHeld(ctx context.Context, app core.App, administrator account.Identity, part revokedPart) ([]bringin.Held, error) {
	held, err := []bringin.Held{}, error(nil)
	if tell := heldOfRevoked[part.Kind]; tell != nil {
		held, err = tell(app, part.BringIn, part.Part)
		for at := range held {
			held[at].ID = strconv.Itoa(part.Part) + bringInHeldApart + held[at].ID
		}
	} else {
		held, err = revokedPartHeldAsked(ctx, app, administrator, part)
	}
	told := []bringin.Held{}
	for _, thing := range held {
		told = append(told, bringin.Held{ID: thing.ID, What: thing.What, State: thing.State, To: thing.To, Same: thing.Same})
	}
	return told, err
}

func revokedPartHeldAsked(ctx context.Context, app core.App, administrator account.Identity, part revokedPart) ([]bringin.Held, error) {
	bring, parts, err := loadBringIn(app, part.BringIn)
	if err != nil {
		return nil, err
	}
	return bringInHostOf(app).held(ctx, administrator, bring, slices.DeleteFunc(parts, func(each storedBringInPart) bool { return each.N != part.Part }))
}
