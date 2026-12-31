package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a person's edit of a database page changed of its properties, as its
// entry lists them under the edit ("〈속성〉 A → B"). A database page's
// history keeps its values with its state, a version
// each change (database_row_page_history.go): the person's versions of it in
// the group's ten minutes say what changed — its values before the first and
// after the last, spelled as the page's history spells them. Its title is one,
// "Aa 〈its name〉" over the new title (workspace_activity_title_change.go). A
// text value keeps its formatting. A value its history doesn't spell — a
// relation's pages, people, files — changed when its value did: a relation
// names the pages it gained and lost that its reader can open, as the page's
// updates tab does (relationChangeRowTitles).
// They are its record's update, apart from its body's
// (workspaceActivityRowPart).

// workspaceActivityPropertySlack is how far around a group's times its page's
// versions are looked for: the database's change and the page's version are
// written apart.
const workspaceActivityPropertySlack = 2000

// workspaceActivityValue is a value as stored, sent as it is.
type workspaceActivityValue = json.RawMessage

var (
	// The kinds whose value is words, shown by them.
	workspaceActivityTextTypes = map[string]bool{graphValueTypeTitle: true, graphValueTypeRichText: true, graphValueTypeURL: true,
		graphValueTypeEmail: true, graphValueTypePhone: true}
	// The kinds whose value is drawn by the property's own options or format.
	workspaceActivityFormattedTypes = map[string]bool{graphValueTypeSelect: true, graphValueTypeStatus: true,
		graphValueTypeMultiSelect: true, graphValueTypeNumber: true, graphValueTypeDate: true}
	// The kinds the history spells (pageHistoryRowValueText), compared by their
	// words; any other by its value.
	workspaceActivitySpelledTypes = map[string]bool{graphValueTypeCheckbox: true, graphValueTypeUniqueID: true}
)

func workspaceActivityPropertyChanges(app core.App, readerID, pageID string, row storedWorkspaceActivity) ([]workspaceActivityChange, error) {
	var container string
	err := app.DB().NewQuery(`SELECT ` + databaseReadPageSQL("[[data_source_id]]", "[[page_id]]") + `
		FROM {{leafen_database_rows}} WHERE [[id]] = {:row}`).Bind(dbx.Params{"row": pageID}).Row(&container)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	versions := []struct {
		Cursor  int    `db:"version_cursor"`
		ActorID string `db:"actor_id"`
		Source  string `db:"source"`
		Created int64  `db:"created_at"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[version_cursor]],[[actor_id]],[[source]],[[created_at]]
		FROM {{leafen_page_history_versions}} INDEXED BY [[idx_leafen_page_history_versions_page_frontier]]
		WHERE [[page_id]] = {:page} ORDER BY [[version_cursor]] DESC LIMIT {:limit}`).
		Bind(dbx.Params{"page": pageID, "limit": workspaceActivityChangeVersions}).All(&versions); err != nil {
		return nil, err
	}
	first, last := 0, 0
	for _, version := range versions {
		if version.ActorID != row.ActorID || version.Source != pageHistoryEventMetadata ||
			version.Created < row.Created-workspaceActivityPropertySlack || version.Created > row.LastAt+workspaceActivityPropertySlack {
			continue
		}
		if first == 0 || version.Cursor < first {
			first = version.Cursor
		}
		last = max(last, version.Cursor)
	}
	start, err := pageHistoryStartCursor(app, pageID)
	if err != nil || first == 0 || first-1 < start {
		return nil, err
	}
	before, err := readPageHistorySnapshotPageState(app, pageID, first-1)
	if err != nil {
		return nil, err
	}
	after, err := readPageHistorySnapshotPageState(app, pageID, last)
	if err != nil {
		return nil, err
	}
	// Edits made while it was a page, before a database took it in, are a
	// page's: its new title, as the line for a page a wiki took in keeps "Aa
	// 제목"; its making there is none of them
	// (pageHistoryVersionRowMade).
	if after.Values == nil {
		title, found, err := workspaceActivityTitleChange(app, readerID, pageID, row)
		if err != nil || !found {
			return nil, err
		}
		return []workspaceActivityChange{title}, nil
	}
	properties, err := loadPageHistoryRowProperties(app, container)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for id := range properties {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(left, right int) bool {
		return properties[ids[left]].Position < properties[ids[right]].Position ||
			properties[ids[left]].Position == properties[ids[right]].Position && ids[left] < ids[right]
	})
	access, err := newPageHistoryPropertyAccess(app, readerID, ids)
	if err != nil {
		return nil, err
	}
	// Both as the reader reads the page's cells (historyValuesAsRead).
	closer := readerCloser(app, readerID)
	historyValuesAsRead(before.Values, closer)
	historyValuesAsRead(after.Values, closer)
	changes := []workspaceActivityChange{}
	text := func(values map[string]pageHistoryRowValue, id string) string {
		value := values[id]
		return pageHistoryRowValueText(pageHistoryCapturedRowValue{Type: value.Type, Value: string(value.Value), Spans: string(value.Spans)}, properties[id].Config)
	}
	for _, id := range ids {
		kind := properties[id].Type
		from, to := text(before.Values, id), text(after.Values, id)
		spelled := workspaceActivityTextTypes[kind] || workspaceActivityFormattedTypes[kind] || workspaceActivitySpelledTypes[kind]
		if from == to && (spelled || workspaceActivityValuesSame(before.Values[id], after.Values[id])) {
			continue
		}
		if hidden, err := access.hidesValue(pageID, id, after.Values); err != nil {
			return nil, err
		} else if hidden {
			continue
		}
		change := workspaceActivityChange{Kind: workspaceActivityChangeProperty, BlockID: id,
			Text: workspaceActivityClip(properties[id].Name), Before: workspaceActivityClip(from), After: workspaceActivityClip(to),
			PropertyType: kind, PropertyIcon: pageHistoryRowPropertyIcon(properties[id].Config)}
		// A relation: its pages before and after, those its reader can open by
		// name, drawn as the page's updates tab draws them (pageUpdateRelation).
		if kind == graphValueTypeRelation {
			// Its pages only put in another order are no change of them.
			if !workspaceActivityRelationChanged(before.Values[id], after.Values[id]) {
				continue
			}
			titles, err := relationChangeRowTitles(app, readerID, before.Values[id], after.Values[id])
			if err != nil {
				return nil, err
			}
			change.Value, change.PreviousValue = workspaceActivityRelationIDs(after.Values[id]), workspaceActivityRelationIDs(before.Values[id])
			change.RelationTitles = titles
			changes = append(changes, change)
			continue
		}
		// The value shown — the new one, or the old one struck when it was
		// cleared — keeps its marks, equations and mentions, while its spans
		// spell it whole.
		change.Cleared = to == "" && (spelled || workspaceActivityValueEmpty(after.Values[id]))
		shown, values := to, after.Values
		if change.Cleared {
			shown, values = from, before.Values
		}
		// And it is drawn as the page's updates tab draws it, as its cell
		// shows it — an option as its chip, a number in its format
		// (PageHistoryProperties HistoryValue) — by its value and the
		// property's formats, one it replaced before it ("완료 › 진행 중",
		// both alike); a text by its words, an added one
		// marked.
		if !workspaceActivityTextTypes[kind] {
			change.Value = workspaceActivityValue(values[id].Value)
			if !change.Cleared && (from != "" || !spelled && !workspaceActivityValueEmpty(before.Values[id])) {
				change.PreviousValue = workspaceActivityValue(before.Values[id].Value)
			}
			if workspaceActivityFormattedTypes[properties[id].Type] && json.Valid([]byte(properties[id].Config)) {
				if change.PropertyConfig, err = newSettingsSight(app, readerID).changedPropertyConfig(id, kind, workspaceActivityValue(properties[id].Config),
					before.Values[id].Value, after.Values[id].Value); err != nil {
					return nil, err
				}
			}
		}
		if spans := databaseStoredSpans(string(values[id].Spans)); len(spans) > 0 && spelledName(spans) == shown &&
			workspaceActivityClip(shown) == shown {
			change.Spans = spans
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// workspaceActivityValueEmpty says a stored value holds nothing: none, no
// words, an empty list.
func workspaceActivityValueEmpty(value pageHistoryRowValue) bool {
	var decoded any
	if len(value.Value) == 0 || json.Unmarshal(value.Value, &decoded) != nil {
		return true
	}
	switch decoded := decoded.(type) {
	case nil:
		return true
	case string:
		return decoded == ""
	case []any:
		return len(decoded) == 0
	}
	return false
}

// workspaceActivityValuesSame says two stored values hold the same, both
// nothing alike.
func workspaceActivityValuesSame(left, right pageHistoryRowValue) bool {
	if workspaceActivityValueEmpty(left) || workspaceActivityValueEmpty(right) {
		return workspaceActivityValueEmpty(left) && workspaceActivityValueEmpty(right)
	}
	var a, b any
	if json.Unmarshal(left.Value, &a) != nil || json.Unmarshal(right.Value, &b) != nil {
		return bytes.Equal(left.Value, right.Value)
	}
	return reflect.DeepEqual(a, b)
}

// workspaceActivityRelationIDs is a relation's stored pages, an empty list
// for none.
func workspaceActivityRelationIDs(value pageHistoryRowValue) workspaceActivityValue {
	if workspaceActivityValueEmpty(value) {
		return workspaceActivityValue(`[]`)
	}
	return workspaceActivityValue(value.Value)
}

// workspaceActivityRelationChanged says a relation gained or lost a page.
func workspaceActivityRelationChanged(before, after pageHistoryRowValue) bool {
	ids := func(value pageHistoryRowValue) map[string]bool {
		list := []string{}
		_ = json.Unmarshal(value.Value, &list)
		set := make(map[string]bool, len(list))
		for _, id := range list {
			set[id] = true
		}
		return set
	}
	was, now := ids(before), ids(after)
	if len(was) != len(now) {
		return true
	}
	for id := range was {
		if !now[id] {
			return true
		}
	}
	return false
}
