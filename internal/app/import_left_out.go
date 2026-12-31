package app

import (
	"fmt"
	"path"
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
// picture's file) and why it couldn't come in; for a page or a database that
// did, what it wore that didn't (workspace_import_archive_ornaments.go); for
// an automation or a button that waits, what of it is to be chosen again
// (import_left_to_choose.go).
type workspaceImportLeftOut struct {
	PageID string   `json:"pageId,omitempty"`
	ID     string   `json:"id,omitempty"`
	What   string   `json:"what"`
	Name   string   `json:"name,omitempty"`
	Why    string   `json:"why,omitempty"`
	Lost   []string `json:"lost,omitempty"`

	Database string `json:"database,omitempty"`
	Steps    []int  `json:"steps,omitempty"`
	Trigger  bool   `json:"trigger,omitempty"`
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
		if workspaceImportToChoose(place.What) {
			left.countKind(place.What, 1)
		}
		left.keep(place)
	}
}

// countKind counts so many more of a kind.
func (left *workspaceImportLeftOuts) countKind(what string, count int) {
	if at := slices.IndexFunc(left.Kinds, func(kind workspaceImportLeftOutKind) bool { return kind.What == what }); at >= 0 {
		left.Kinds[at].Count += count
	} else {
		left.Kinds = append(left.Kinds, workspaceImportLeftOutKind{What: what, Count: count})
	}
}

// addKind notes count things of one kind on a page, those with a name by it.
func (left *workspaceImportLeftOuts) addKind(pageID, what string, count int, names []string) {
	count = max(count, len(names))
	if count < 1 {
		return
	}
	left.Count += count
	left.countKind(what, count)
	for _, name := range names {
		left.keep(workspaceImportLeftOut{PageID: pageID, What: what, Name: name})
	}
	if len(names) == 0 {
		left.keep(workspaceImportLeftOut{PageID: pageID, What: what})
	}
}

// dropKind takes one kind out, for it to be counted anew.
func (left *workspaceImportLeftOuts) dropKind(what string) {
	for _, kind := range left.Kinds {
		if kind.What == what {
			left.Count -= kind.Count
		}
	}
	left.Kinds = slices.DeleteFunc(left.Kinds, func(kind workspaceImportLeftOutKind) bool { return kind.What == what })
	left.Places = slices.DeleteFunc(left.Places, func(place workspaceImportLeftOut) bool { return place.What == what })
}

// named is how many there are of one kind, and the first of their names, each
// as its file is named, without the folders above it.
func (left workspaceImportLeftOuts) named(what string, most int) (int, []string) {
	count, names := 0, []string{}
	for _, kind := range left.Kinds {
		if kind.What == what {
			count += kind.Count
		}
	}
	for _, place := range left.Places {
		if place.What == what && place.Name != "" && len(names) < most {
			names = append(names, path.Base(place.Name))
		}
	}
	return count, names
}

// keep holds a place while there is room for one, those that wait for their
// importer having theirs, whatever came before them.
func (left *workspaceImportLeftOuts) keep(place workspaceImportLeftOut) {
	if why := []rune(place.Why); len(why) > workspaceImportLeftOutWhyRunes {
		place.Why = string(why[:workspaceImportLeftOutWhyRunes])
	}
	held := 0
	for _, kept := range left.Places {
		if workspaceImportToChoose(kept.What) == workspaceImportToChoose(place.What) {
			held++
		}
	}
	if held < workspaceImportLeftOutKept {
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
	places, plain := []workspaceImportLeftOut{}, 0
	for _, place := range left.Places {
		if !slices.ContainsFunc(left.Kinds, func(kind workspaceImportLeftOutKind) bool { return kind.What == place.What }) {
			if plain++; plain > workspaceImportLeftOutSaidPlaces {
				continue
			}
		}
		places = append(places, place)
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
		one := workspaceImportLeftOutPlace{What: place.What, Name: place.Name, Why: place.Why, Lost: place.Lost,
			Database: place.Database, Steps: place.Steps, Trigger: place.Trigger}
		if title, opens := titles[place.PageID]; opens {
			one.PageID, one.PageTitle = place.PageID, title
		}
		said.Places = append(said.Places, one)
	}
	return said, nil
}

// ofKind is how many of an import's there are of one kind.
func (left *workspaceImportLeftOutSaid) ofKind(what string) int {
	for _, kind := range left.Kinds {
		if kind.What == what {
			return kind.Count
		}
	}
	return 0
}

// workspaceImportLeftOutWarning says them in one line, for whoever reads the
// answer without the screen: those that aren't as they were, then those that
// wait for something to be chosen again.
func workspaceImportLeftOutWarning(left *workspaceImportLeftOutSaid) string {
	if left == nil {
		return ""
	}
	count := left.Count - left.ofKind(workspaceImportLeftOutAutomations) - left.ofKind(workspaceImportLeftOutButtons)
	waits := workspaceImportWarnedToChoose(left)
	if count == 0 {
		return waits
	}
	places := []string{}
	for _, place := range left.Places {
		if workspaceImportToChoose(place.What) || len(places) == workspaceImportLeftOutSaidPlaces {
			continue
		}
		said := firstNonempty(workspaceImportBatchLeftOutWhat[place.What], place.What)
		if place.Name != "" {
			said += fmt.Sprintf(" %q", place.Name)
		}
		if place.PageID != "" {
			said = fmt.Sprintf("%s on %q", said, firstNonempty(place.PageTitle, place.PageID))
		}
		if len(place.Lost) > 0 {
			said += ", without its " + strings.Join(place.Lost, ", ")
		}
		if place.Why != "" {
			said += " (" + strings.TrimSuffix(place.Why, ".") + ")"
		}
		places = append(places, said)
	}
	more := ""
	if count > len(places) {
		more = fmt.Sprintf("; and %d more", count-len(places))
	}
	return strings.TrimSpace(fmt.Sprintf("%d place(s) didn't come in as they were, and are empty or in the nearest shape; everything else came in: %s%s. %s",
		count, strings.Join(places, "; "), more, waits))
}
