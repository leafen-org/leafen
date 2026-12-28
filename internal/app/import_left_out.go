package app

import (
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an import couldn't bring in as it was has one shape, whatever came in:
// a Leafen file (workspace_import_archive_left_out.go) or files of another
// kind, whose converter says what of each it had to leave
// (workspace_import_batch_left_out.go). How the import ended counts them
// (import_ending.go), and its answer, its row under Completed and its log
// page name them, each with the page it is on. A move from Notion or from
// another tool keeps its own under each why, with the pages, in its report
// (notion_migration_report_not_moved.go).

// workspaceImportLeftOut is one such place: the page here it is on, what it
// was, its own name when it has one (the document a link goes to, a
// picture's file) and why it couldn't come in.
type workspaceImportLeftOut struct {
	PageID string `json:"pageId,omitempty"`
	ID     string `json:"id,omitempty"`
	What   string `json:"what"`
	Name   string `json:"name,omitempty"`
	Why    string `json:"why,omitempty"`
}

// workspaceImportLeftOuts are an import's: the first ones, how many of each
// kind the screens have words for, and how many in all.
type workspaceImportLeftOuts struct {
	Places []workspaceImportLeftOut     `json:"places,omitempty"`
	Kinds  []workspaceImportLeftOutKind `json:"kinds,omitempty"`
	Count  int                          `json:"count,omitzero"`
}

const (
	workspaceImportLeftOutKept     = 200
	workspaceImportLeftOutWhyRunes = 300
	workspaceImportLeftOutUnread   = "It names something the bundle doesn't hold, or doesn't fit the bundle's format"
)

// add notes places, one that a later pass meets again once.
func (left *workspaceImportLeftOuts) add(places ...workspaceImportLeftOut) {
	for _, place := range places {
		if place.ID != "" && slices.ContainsFunc(left.Places, func(kept workspaceImportLeftOut) bool {
			return kept.ID == place.ID && kept.What == place.What
		}) {
			continue
		}
		left.Count++
		left.keep(place)
	}
}

// addKind notes count things of one kind on a page, those with a name by it.
func (left *workspaceImportLeftOuts) addKind(pageID, what string, count int, names []string) {
	count = max(count, len(names))
	if count < 1 {
		return
	}
	left.Count += count
	if at := slices.IndexFunc(left.Kinds, func(kind workspaceImportLeftOutKind) bool { return kind.What == what }); at >= 0 {
		left.Kinds[at].Count += count
	} else {
		left.Kinds = append(left.Kinds, workspaceImportLeftOutKind{What: what, Count: count})
	}
	for _, name := range names {
		left.keep(workspaceImportLeftOut{PageID: pageID, What: what, Name: name})
	}
	if len(names) == 0 {
		left.keep(workspaceImportLeftOut{PageID: pageID, What: what})
	}
}

// keep holds a place while there is room for one.
func (left *workspaceImportLeftOuts) keep(place workspaceImportLeftOut) {
	if why := []rune(place.Why); len(why) > workspaceImportLeftOutWhyRunes {
		place.Why = string(why[:workspaceImportLeftOutWhyRunes])
	}
	if len(left.Places) < workspaceImportLeftOutKept {
		left.Places = append(left.Places, place)
	}
}

// workspaceImportLeftOutSaidPlaces is how many of an import's left out places
// its answer names; it counts them all. Those of a kind the screens have
// words for are listed under it, so all that were kept are named.
const workspaceImportLeftOutSaidPlaces = 20

// workspaceImportLeftOutSaidOf is an import's left out places as its answer
// says them once its pages are in, each with its page as its reader opens it;
// nil for none.
func workspaceImportLeftOutSaidOf(
	app core.App, readerID, workspaceID string, left workspaceImportLeftOuts, status string,
) (*workspaceImportLeftOutSaid, error) {
	if left.Count == 0 || status != workspaceImportStatusCompleted {
		return nil, nil
	}
	places := left.Places
	if len(left.Kinds) == 0 {
		places = places[:min(len(places), workspaceImportLeftOutSaidPlaces)]
	}
	pageIDs := []string{}
	for _, place := range places {
		if place.PageID != "" && !slices.Contains(pageIDs, place.PageID) {
			pageIDs = append(pageIDs, place.PageID)
		}
	}
	pages, err := workspaceFilePages(app, readerID, workspaceID, pageIDs)
	if err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(pages))
	for _, page := range pages {
		titles[page.ID] = page.Title
	}
	said := &workspaceImportLeftOutSaid{Count: left.Count, Kinds: left.Kinds, Places: make([]workspaceImportLeftOutPlace, 0, len(places))}
	for _, place := range places {
		one := workspaceImportLeftOutPlace{What: place.What, Name: place.Name, Why: place.Why}
		if title, opens := titles[place.PageID]; opens {
			one.PageID, one.PageTitle = place.PageID, title
		}
		said.Places = append(said.Places, one)
	}
	return said, nil
}

// workspaceImportLeftOutWarning says them in one line, for whoever reads the
// answer without the screen.
func workspaceImportLeftOutWarning(left *workspaceImportLeftOutSaid) string {
	if left == nil {
		return ""
	}
	named := left.Places[:min(len(left.Places), workspaceImportLeftOutSaidPlaces)]
	places := make([]string, 0, len(named))
	for _, place := range named {
		said := firstNonempty(workspaceImportBatchLeftOutWhat[place.What], place.What)
		if place.Name != "" {
			said += fmt.Sprintf(" %q", place.Name)
		}
		if place.PageID != "" {
			said = fmt.Sprintf("%s on %q", said, firstNonempty(place.PageTitle, place.PageID))
		}
		if place.Why != "" {
			said += " (" + strings.TrimSuffix(place.Why, ".") + ")"
		}
		places = append(places, said)
	}
	more := ""
	if left.Count > len(places) {
		more = fmt.Sprintf("; and %d more", left.Count-len(places))
	}
	return fmt.Sprintf("%d place(s) didn't come in as they were, and are empty or in the nearest shape; everything else came in: %s%s.",
		left.Count, strings.Join(places, "; "), more)
}
