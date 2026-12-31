package app

import (
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/reearth/ygo/crdt"
	"leafen.org/leafen/internal/countwords"
)

// Where a run again made something new on a page that was here, changed it,
// moved it, took it away, or left it as a person had it. The run keeps the
// first of each as it goes, and its report folds them under the line that
// counts them, each with its page and its words, so that a person who
// brought the same source again finds what came of it — a line changed both
// here and there stands twice — without reading every page.

// notionMigrationTouch is one such place: a page or a row, or a block on it,
// with its words when it is gone since.
type notionMigrationTouch struct {
	PageID  string `json:"pageId"`
	BlockID string `json:"blockId,omitempty"`
	Words   string `json:"words,omitempty"`
	// A cell's, its property; and what was written over there
	// (notion_migration_overwritten.go).
	PropertyID string `json:"propertyId,omitempty"`
	Was        string `json:"was,omitempty"`
}

// notionMigrationTouches are those of one kind: the first of them and how
// many there are.
type notionMigrationTouches struct {
	Places []notionMigrationTouch `json:"places,omitempty"`
	Count  int                    `json:"count,omitzero"`
}

type notionMigrationTouched struct {
	// The pages and rows it made, and those it changed something on
	// (notion_migration_pages_changed.go), then the blocks: new on a page that
	// was here, and changed. A run from before the two were kept has the pages
	// among the blocks.
	NewPages     notionMigrationTouches `json:"newPages,omitzero"`
	ChangedPages notionMigrationTouches `json:"changedPages,omitzero"`
	New          notionMigrationTouches `json:"new,omitzero"`
	Changed      notionMigrationTouches `json:"changed,omitzero"`
	// What the source moved, and what stayed where somebody moved it here.
	Moved    notionMigrationTouches `json:"moved,omitzero"`
	MoveKept notionMigrationTouches `json:"moveKept,omitzero"`
	// What the source deleted: taken away here too, or kept.
	Removed notionMigrationTouches `json:"removed,omitzero"`
	Kept    notionMigrationTouches `json:"kept,omitzero"`
	// What a person deleted here and the source still gives
	// (notion_migration_taken_away.go).
	TakenAway notionMigrationTouches `json:"takenAway,omitzero"`
	// What was changed here that the source's change took the place of.
	Overwritten notionMigrationTouches `json:"overwritten,omitzero"`
}

const (
	notionMigrationTouchesKept    = 100
	notionMigrationTouchWordRunes = 80
)

func (touches *notionMigrationTouches) add(touch notionMigrationTouch) {
	touches.Count++
	if len(touches.Places) < notionMigrationTouchesKept {
		touches.Places = append(touches.Places, touch)
	}
}

// addBlocks notes blocks of one page.
func (touches *notionMigrationTouches) addBlocks(pageID string, blockIDs []string) {
	for _, id := range blockIDs {
		touches.add(notionMigrationTouch{PageID: pageID, BlockID: id})
	}
}

// notionMigrationTallied is a source the make step counted as made or
// changed.
type notionMigrationTallied struct {
	sourceID, kind string
	made           bool
}

// note keeps where a turn of a run again made or changed something: a page
// or a row, or a block — a new one on a page an earlier run made, as a new
// page's blocks are the page.
func (touched *notionMigrationTouched) note(
	app core.App, migrationID, jobID string, tallied []notionMigrationTallied, mappings *notionApplyMappings,
) error {
	made := map[string]bool{}
	blocks, counted, within := []string{}, []string{}, []string{}
	for _, one := range tallied {
		native, found := mappings.nativeID(one.sourceID, one.kind)
		if !found {
			continue
		}
		switch one.kind {
		case "page", "row":
			if one.made {
				touched.NewPages.add(notionMigrationTouch{PageID: native})
			} else {
				counted = append(counted, native)
			}
		case "block":
			made[native] = one.made
			blocks = append(blocks, native)
		}
	}
	if err := noteNotionMigrationPagesChanged(app, migrationID, jobID, counted, true); err != nil || len(blocks) == 0 {
		return err
	}
	encoded, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	stood := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
		Before bool   `db:"before"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[block]].[[id]], [[block]].[[page_id]],
			EXISTS(SELECT 1 FROM {{leafen_notion_migration_ledger}} AS [[ledger]]
				WHERE [[ledger]].[[migration_id]]={:migrationId} AND [[ledger]].[[native_id]]=[[block]].[[page_id]]
					AND [[ledger]].[[kind]] IN ('page','row')) AS [[before]]
		FROM json_each({:ids}) AS [[asked]] JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]]=[[asked]].[[value]]
		ORDER BY [[asked]].[[key]]
	`).Bind(dbx.Params{"migrationId": migrationID, "ids": string(encoded)}).All(&stood); err != nil {
		return err
	}
	for _, block := range stood {
		if !made[block.ID] {
			touched.Changed.addBlocks(block.PageID, []string{block.ID})
		} else if block.Before {
			touched.New.addBlocks(block.PageID, []string{block.ID})
		} else {
			continue
		}
		within = append(within, block.PageID)
	}
	return noteNotionMigrationPagesChanged(app, migrationID, jobID, within, false)
}

// loadNotionMigrationTouchPlaces reads places for the report: each page's
// title and block's words now, or its cell's, the names in them marked. A page
// deleted since leaves none.
func loadNotionMigrationTouchPlaces(app core.App, readerID, workspaceID string, touches notionMigrationTouches) ([]notionMigrationLossPlace, error) {
	say := notionMigrationTouchSayer(app, workspaceID)
	cells := newNotionMigrationTouchedCells(app, readerID, say)
	titles, documents := map[string]*string{}, map[string]*crdt.Doc{}
	places := make([]notionMigrationLossPlace, 0, len(touches.Places))
	for _, touch := range touches.Places {
		title, read := titles[touch.PageID]
		if !read {
			now := ""
			stands, err := queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]]={:id} AND [[workspace]]={:workspace}`).
				Bind(dbx.Params{"id": touch.PageID, "workspace": workspaceID}), &now)
			if err != nil {
				return nil, err
			}
			if stands {
				title = &now
			}
			titles[touch.PageID] = title
		}
		if title == nil {
			continue
		}
		place := notionMigrationLossPlace{PageID: touch.PageID, Title: *title, Name: touch.Words, Was: touch.Was}
		if touch.PropertyID != "" {
			cell, stands, err := cells.read(touch.PageID, touch.PropertyID)
			if err != nil {
				return nil, err
			}
			if !stands {
				continue
			}
			place.Column, place.Name, place.PropertyID = cell.Column, cell.Words, touch.PropertyID
		}
		if touch.BlockID != "" {
			block, stands, err := pageMentionAnchorBlock(app, touch.PageID, touch.BlockID)
			if err != nil {
				return nil, err
			}
			if stands {
				document, opened := documents[touch.PageID]
				if !opened {
					// dropped read: words only; unread, the line has its page alone
					document, _, _ = readPageText(app, touch.PageID)
					documents[touch.PageID] = document
				}
				place.BlockID, place.Name = block.ID, notionMigrationTouchWords(document, block, say)
			}
		}
		places = append(places, place)
	}
	return places, nil
}

// placesTold are places as those who hear the report may hear them. One on a
// page closed to the person whose move it is, or of a property that is, leaves
// none; one closed to some who read the report is shut: the report names it
// without its words (2026-12-30: what a page closed to some said stood in a
// report they read).
func (hearing *notionMigrationHearing) placesTold(places []notionMigrationLossPlace) []notionMigrationLossPlace {
	pageIDs := make([]string, 0, len(places))
	for _, place := range places {
		pageIDs = append(pageIDs, place.PageID)
	}
	hearing.expect(pageIDs)
	told := make([]notionMigrationLossPlace, 0, len(places))
	for _, place := range places {
		if !hearing.away && !hearing.opened(place.PageID) {
			continue
		}
		place.Shut = !hearing.page(place.PageID)
		if place.PropertyID != "" {
			if !hearing.away {
				if _, values := hearing.person().shows(place.PropertyID, place.PageID); !values {
					continue
				}
			}
			_, values := hearing.shows(place.PropertyID, place.PageID)
			place.Shut = place.Shut || !values
		}
		place.Name, place.Was = hearing.words(place.PageID, place.Name), hearing.words(place.PageID, place.Was)
		told = append(told, place)
	}
	return told
}

// notionMigrationTouchedPlaces are a run again's places as its report lists
// them.
type notionMigrationTouchedPlaces struct {
	NewPages, ChangedPages, New, Changed, Moved, MoveKept, Removed, Kept, TakenAway, Overwritten []notionMigrationLossPlace
	Counts                                                                                       notionMigrationTouched
}

func loadNotionMigrationTouchedPlaces(app core.App, readerID, workspaceID string, touched notionMigrationTouched) (notionMigrationTouchedPlaces, error) {
	places := notionMigrationTouchedPlaces{Counts: touched}
	errs := []error{}
	read := func(touches notionMigrationTouches) []notionMigrationLossPlace {
		found, err := loadNotionMigrationTouchPlaces(app, readerID, workspaceID, touches)
		errs = append(errs, err)
		return found
	}
	places.NewPages, places.ChangedPages = read(touched.NewPages), read(touched.ChangedPages)
	places.New, places.Changed = read(touched.New), read(touched.Changed)
	places.Moved, places.MoveKept = read(touched.Moved), read(touched.MoveKept)
	places.Removed, places.Kept = read(touched.Removed), read(touched.Kept)
	places.TakenAway, places.Overwritten = read(touched.TakenAway), read(touched.Overwritten)
	return places, errors.Join(errs...)
}

func (places notionMigrationTouchedPlaces) toldTo(hearing *notionMigrationHearing) notionMigrationTouchedPlaces {
	for _, kind := range []*[]notionMigrationLossPlace{
		&places.NewPages, &places.ChangedPages, &places.New, &places.Changed, &places.Moved,
		&places.MoveKept, &places.Removed, &places.Kept, &places.TakenAway, &places.Overwritten,
	} {
		*kind = hearing.placesTold(*kind)
	}
	return places
}

var notionMigrationTouchedText = map[string]map[string]string{
	accountLanguageKo: {
		"newPages": "새로 만든 페이지·행 %d개", "changedPages": "내용이 바뀐 페이지·행 %d개",
		"overwritten": "여기에서도 수정했지만 원본에서 바뀐 내용으로 바꾼 곳 %d곳", "was": "%s (바꾸기 전: “%w”)", "wasEmpty": "%s (바꾸기 전: 비어 있음)",
		"new": "새로 생긴 곳 %d곳", "changed": "내용이 바뀐 곳 %d곳",
		"takenAway": "리펜에서 지워서 넣지 않은 것 %d개",
		"moved":     "%s (옮김)", "moveKept": "%s (그대로)", "removed": "%s (삭제)", "kept": "%s (남김)",
	},
	accountLanguageEn: {
		"newPages": "Pages and rows made new: %d", "changedPages": "Pages and rows with something changed: %d",
		"overwritten": "Changed here too, but replaced by the source’s change: %d", "was": "%s (before: “%w”)", "wasEmpty": "%s (before: empty)",
		"new": "Where something is new: %d", "changed": "Where something changed: %d",
		"takenAway": "Not imported, because you deleted it in Leafen: %d",
		"moved":     "%s (moved)", "moveKept": "%s (left in place)", "removed": "%s (removed)", "kept": "%s (kept)",
	},
}

// notionMigrationTouchedGroups are the report's lines of what a run again did
// where: the pages and rows made and changed, then what is new, what changed
// and what a person had deleted on them, then the lines that count what the
// source moved and deleted, which stand alone for a run from before it kept
// the places. What was changed here and written over comes first.
func notionMigrationTouchedGroups(
	language string, text map[string]string, report notionMigrationRunReport, places notionMigrationTouchedPlaces,
) []notionMigrationReportGroup {
	words := notionMigrationTouchedText[language]
	if words == nil {
		words = notionMigrationTouchedText[accountLanguageEn]
	}
	groups := []notionMigrationReportGroup{}
	group := func(say string, count int) *notionMigrationReportGroup {
		groups = append(groups, notionMigrationReportGroup{Key: say, Say: say, Count: count, Total: count})
		return &groups[len(groups)-1]
	}
	list := func(into *notionMigrationReportGroup, how string, found []notionMigrationLossPlace) {
		for _, place := range found {
			line := notionMigrationLossPlaceLine(text, place)
			if how != "" {
				line = strings.Replace(words[how], "%s", line, 1)
			}
			into.Items = append(into.Items, line)
		}
	}
	// First what a person here would look for.
	if count := places.Counts.Overwritten.Count; count > 0 {
		into := group(countwords.Sprintf(words["overwritten"], count), count)
		for _, place := range places.Overwritten {
			if place.Shut {
				into.Items = append(into.Items, notionMigrationLossPlaceLine(text, place))
				continue
			}
			how := "was"
			switch {
			case place.Was != "":
			case place.Name == "" && place.Column == "":
				// A block that says nothing, as a table's look: nothing was
				// written over in words.
				into.Items = append(into.Items, notionMigrationLossPlaceLine(text, place))
				continue
			default:
				how = "wasEmpty"
			}
			if place.Column != "" {
				place.Name = strings.TrimSuffix(place.Column+": "+place.Name, ": ")
			}
			into.Items = append(into.Items, strings.NewReplacer(
				"%s", notionMigrationLossPlaceLine(text, place), "%w", notionMigrationReportWords(place.Was)).Replace(words[how]))
		}
	}
	if count := places.Counts.NewPages.Count; count > 0 {
		list(group(countwords.Sprintf(words["newPages"], count), count), "", places.NewPages)
	}
	if count := places.Counts.ChangedPages.Count; count > 0 {
		list(group(countwords.Sprintf(words["changedPages"], count), count), "", places.ChangedPages)
	}
	if count := places.Counts.New.Count; count > 0 {
		list(group(countwords.Sprintf(words["new"], count), count), "", places.New)
	}
	if count := places.Counts.Changed.Count; count > 0 {
		list(group(countwords.Sprintf(words["changed"], count), count), "", places.Changed)
	}
	if count := places.Counts.TakenAway.Count; count > 0 {
		list(group(countwords.Sprintf(words["takenAway"], count), count), "", places.TakenAway)
	}
	if report.BlocksMoved > 0 || report.BlocksMoveKept > 0 {
		into := group(countwords.Sprintf(text["placedLine"], report.BlocksMoved, report.BlocksMoveKept), report.BlocksMoved+report.BlocksMoveKept)
		list(into, "moveKept", places.MoveKept)
		list(into, "moved", places.Moved)
	}
	if report.BlocksRemoved > 0 || report.BlocksKept > 0 {
		into := group(countwords.Sprintf(text["removedLine"], report.BlocksRemoved, report.BlocksKept), report.BlocksRemoved+report.BlocksKept)
		list(into, "kept", places.Kept)
		list(into, "removed", places.Removed)
	}
	for index := range groups {
		if len(groups[index].Items) == 0 {
			groups[index].One = groups[index].Say
		}
	}
	return groups
}
