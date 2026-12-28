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
}

// notionMigrationTouches are those of one kind: the first of them and how
// many there are.
type notionMigrationTouches struct {
	Places []notionMigrationTouch `json:"places,omitempty"`
	Count  int                    `json:"count,omitzero"`
}

type notionMigrationTouched struct {
	New     notionMigrationTouches `json:"new,omitzero"`
	Changed notionMigrationTouches `json:"changed,omitzero"`
	// What the source moved, and what stayed where somebody moved it here.
	Moved    notionMigrationTouches `json:"moved,omitzero"`
	MoveKept notionMigrationTouches `json:"moveKept,omitzero"`
	// What the source deleted: taken away here too, or kept.
	Removed notionMigrationTouches `json:"removed,omitzero"`
	Kept    notionMigrationTouches `json:"kept,omitzero"`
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
	app core.App, migrationID string, tallied []notionMigrationTallied, mappings *notionApplyMappings,
) error {
	made := map[string]bool{}
	blocks := []string{}
	for _, one := range tallied {
		native, found := mappings.nativeID(one.sourceID, one.kind)
		if !found {
			continue
		}
		into := &touched.Changed
		if one.made {
			into = &touched.New
		}
		switch one.kind {
		case "page", "row":
			into.add(notionMigrationTouch{PageID: native})
		case "block":
			made[native] = one.made
			blocks = append(blocks, native)
		}
	}
	if len(blocks) == 0 {
		return nil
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
		}
	}
	return nil
}

// notionMigrationTouchPlaces reads places as the report lists them: each
// page's title and block's words now, for the person whose move it is. A page deleted since leaves none.
func notionMigrationTouchPlaces(app core.App, readerID, workspaceID string, touches notionMigrationTouches) ([]notionMigrationLossPlace, error) {
	say := pageMentionBlockSayer(app, readerID, workspaceID)
	titles, documents := map[string]*string{}, map[string]*crdt.Doc{}
	places := make([]notionMigrationLossPlace, 0, len(touches.Places))
	for _, touch := range touches.Places {
		title, read := titles[touch.PageID]
		if !read {
			now := ""
			stands, err := queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).
				Bind(dbx.Params{"id": touch.PageID}), &now)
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
		place := notionMigrationLossPlace{PageID: touch.PageID, Title: *title, Name: touch.Words}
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

// notionMigrationTouchWords is what a block reads by, cut to a line's start.
func notionMigrationTouchWords(document *crdt.Doc, block storedNotionBlock, say func(graphTextSpan) string) string {
	words := ""
	if block.Type == graphBlockTypeEquation || document != nil {
		words = pageMentionBlockWordsIn(document, block, say)
	}
	if words == "" {
		content := struct {
			Name string `json:"name"`
		}{}
		_ = json.Unmarshal([]byte(block.Content), &content)
		words = content.Name
	}
	words = strings.Join(strings.Fields(words), " ")
	if runes := []rune(words); len(runes) > notionMigrationTouchWordRunes {
		return string(runes[:notionMigrationTouchWordRunes-1]) + "…"
	}
	return words
}

// notionMigrationTouchedPlaces are a run again's places as its report lists
// them.
type notionMigrationTouchedPlaces struct {
	New, Changed, Moved, MoveKept, Removed, Kept []notionMigrationLossPlace
	Counts                                       notionMigrationTouched
}

func loadNotionMigrationTouchedPlaces(
	app core.App, readerID, workspaceID string, touched notionMigrationTouched,
) (notionMigrationTouchedPlaces, error) {
	places := notionMigrationTouchedPlaces{Counts: touched}
	errs := []error{}
	read := func(touches notionMigrationTouches) []notionMigrationLossPlace {
		found, err := notionMigrationTouchPlaces(app, readerID, workspaceID, touches)
		errs = append(errs, err)
		return found
	}
	places.New, places.Changed = read(touched.New), read(touched.Changed)
	places.Moved, places.MoveKept = read(touched.Moved), read(touched.MoveKept)
	places.Removed, places.Kept = read(touched.Removed), read(touched.Kept)
	return places, errors.Join(errs...)
}

var notionMigrationTouchedText = map[string]map[string]string{
	accountLanguageKo: {
		"new": "새로 생긴 곳 %d곳", "changed": "내용이 바뀐 곳 %d곳",
		"moved": "%s (옮김)", "moveKept": "%s (그대로)", "removed": "%s (삭제)", "kept": "%s (남김)",
	},
	accountLanguageEn: {
		"new": "Where something is new: %d", "changed": "Where something changed: %d",
		"moved": "%s (moved)", "moveKept": "%s (left in place)", "removed": "%s (removed)", "kept": "%s (kept)",
	},
}

// notionMigrationTouchedGroups are the report's lines of what a run again did
// where: what is new and what changed, then the lines that count what the
// source moved and deleted, which stand alone for a run from before it kept
// the places.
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
	if count := places.Counts.New.Count; count > 0 {
		list(group(countwords.Sprintf(words["new"], count), count), "", places.New)
	}
	if count := places.Counts.Changed.Count; count > 0 {
		list(group(countwords.Sprintf(words["changed"], count), count), "", places.Changed)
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
