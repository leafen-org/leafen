package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A follower's notice of a database row's change says what changed, under
// "〈사람〉님이 〈item〉에서 속성 업데이트함": each property's icon and name
// over its value, the words it gained marked. The row's fan-out keeps each
// changed property's value from before the change (databaseRowChangedProperty);
// a follower's notice keeps, for the properties they may see, the value before
// the first change it takes in and after the last (databaseRowNoticeChanges,
// kept where a notice's line spans are: these notices have no such line), and
// the inbox gives them as its reader reads them, each property as it is named
// now (notificationRowChangesNow).

// databaseRowUpdateActivityPrefix heads a follower's row change notice's key,
// "database-row-update:<row>:<actor>:<what began it>" (database_row_notice_joined.go).
const databaseRowUpdateActivityPrefix = "database-row-update:"

// databaseRowNoticeValueRunes is how much of a long text value a notice
// keeps, so a page of words changed doesn't go to every follower whole: the
// part where it changed, its before and after cut alike and marked where
// they go on (databaseRowNoticeShown). Whether it changed at all is told by
// the whole values (databaseRowNoticeWhole), not by the parts kept.
const databaseRowNoticeValueRunes = 1000

// databaseRowNoticeLeadRunes is how much of a long text before the place it
// changed its notice keeps.
const databaseRowNoticeLeadRunes = 100

// databaseRowChangedProperty is a property a row's change touched and the
// value it held before it.
type databaseRowChangedProperty struct {
	ID     string              `json:"id"`
	Before pageHistoryRowValue `json:"before"`
}

// decodeDatabaseRowChangedProperties reads a fan-out's properties: the
// changed ones with their values before, or, kept before these were, their
// IDs alone (no value before, so no change lines).
func decodeDatabaseRowChangedProperties(raw string) ([]databaseRowChangedProperty, bool, error) {
	ids := []string{}
	if json.Unmarshal([]byte(raw), &ids) == nil {
		changed := make([]databaseRowChangedProperty, 0, len(ids))
		for _, id := range ids {
			changed = append(changed, databaseRowChangedProperty{ID: id})
		}
		return changed, false, nil
	}
	changed := []databaseRowChangedProperty{}
	if err := json.Unmarshal([]byte(raw), &changed); err != nil {
		return nil, false, err
	}
	return changed, true, nil
}

// databaseRowStoredValue is a property's stored value as a version keeps it,
// whole: a row's fan-out keeps it once, and a follower's notice the part
// where it changed (databaseRowNoticeShown).
func databaseRowStoredValue(kind, value, spans string) pageHistoryRowValue {
	stored := pageHistoryRowValue{Type: kind, Value: json.RawMessage("null")}
	if strings.TrimSpace(value) != "" && json.Valid([]byte(value)) {
		stored.Value = json.RawMessage(value)
	}
	if strings.TrimSpace(spans) != "" && json.Valid([]byte(spans)) && strings.TrimSpace(spans) != "null" {
		stored.Spans = json.RawMessage(spans)
	}
	return stored
}

// databaseRowNoticeChange is one property's change on a follower's notice.
// A long text's before and after are kept cut alike from the rune From on;
// BeforeWhole and AfterWhole then hold the whole values' fingerprints
// (databaseRowNoticeWhole), empty for a side kept whole.
type databaseRowNoticeChange struct {
	PropertyID string              `json:"propertyId"`
	Before     pageHistoryRowValue `json:"before"`
	After      pageHistoryRowValue `json:"after"`
	From       int                 `json:"from,omitempty"`
	// Again marks a property changed more than once since Before, whose values
	// between the two aren't shown.
	Again       bool   `json:"again,omitempty"`
	BeforeWhole string `json:"beforeWhole,omitempty"`
	AfterWhole  string `json:"afterWhole,omitempty"`
}

// databaseRowNoticeChanges is what a follower's notice keeps of a row's changes.
type databaseRowNoticeChanges struct {
	Changes []databaseRowNoticeChange `json:"changes"`
}

// decodeDatabaseRowNoticeChanges reads a notice's kept changes; false for a
// notice that keeps none (one made before notices kept them).
func decodeDatabaseRowNoticeChanges(stored string) (databaseRowNoticeChanges, bool) {
	kept := databaseRowNoticeChanges{}
	if !strings.HasPrefix(strings.TrimSpace(stored), "{") || json.Unmarshal([]byte(stored), &kept) != nil {
		return kept, false
	}
	return kept, true
}

// joinDatabaseRowNoticeChanges puts a change into those a notice keeps, its
// values whole: a property it already names keeps its value from before the
// first change and takes the new one; a property back to its value before
// goes, as it shows no change — judged by the whole values, however long. A
// long text is kept where it changed (databaseRowNoticeShown): where this
// change falls in the part kept already, the new value is cut alike; where
// not, the part where this change is shows its value just before it. What
// changed now comes first, the notice's others under it.
func joinDatabaseRowNoticeChanges(kept databaseRowNoticeChanges, next []databaseRowNoticeChange) databaseRowNoticeChanges {
	joined := databaseRowNoticeChanges{}
	keeps := make(map[string]databaseRowNoticeChange, len(kept.Changes))
	for _, change := range kept.Changes {
		keeps[change.PropertyID] = change
	}
	for _, change := range next {
		differs, long := databaseRowNoticeDiffers(change.Before, change.After)
		from := 0
		if long {
			from = max(0, differs-databaseRowNoticeLeadRunes)
		}
		held, found := keeps[change.PropertyID]
		if !found {
			joined.Changes = append(joined.Changes, databaseRowNoticeShown(change.PropertyID, change.Before, change.After, from))
			continue
		}
		delete(keeps, change.PropertyID)
		if differs >= held.From && differs < held.From+databaseRowNoticeValueRunes {
			from = held.From
		}
		shown := databaseRowNoticeShown(change.PropertyID, change.Before, change.After, from)
		if from == held.From {
			shown.Before, shown.BeforeWhole = held.Before, held.BeforeWhole
		} else {
			shown.BeforeWhole = databaseRowNoticeKeptWhole(held.Before, held.BeforeWhole)
		}
		shown.Again = true
		joined.Changes = append(joined.Changes, shown)
	}
	for _, change := range kept.Changes {
		if _, untouched := keeps[change.PropertyID]; untouched {
			joined.Changes = append(joined.Changes, change)
		}
	}
	shown := joined.Changes[:0]
	for _, change := range joined.Changes {
		same := databaseRowNotificationSameValue(string(change.Before.Value), string(change.After.Value)) &&
			string(change.Before.Spans) == string(change.After.Spans)
		if change.BeforeWhole != "" || change.AfterWhole != "" {
			same = databaseRowNoticeKeptWhole(change.Before, change.BeforeWhole) == databaseRowNoticeKeptWhole(change.After, change.AfterWhole)
		}
		if !same {
			shown = append(shown, change)
		}
	}
	joined.Changes = shown
	return joined
}

// databaseRowNoticeText reads a value as a text; false for a value of
// another kind.
func databaseRowNoticeText(value pageHistoryRowValue) ([]rune, bool) {
	text := ""
	if json.Unmarshal(value.Value, &text) != nil {
		return nil, false
	}
	return []rune(text), true
}

// databaseRowNoticeDiffers is the first rune where two texts differ, and
// whether either is longer than a notice keeps.
func databaseRowNoticeDiffers(before, after pageHistoryRowValue) (int, bool) {
	was, _ := databaseRowNoticeText(before)
	now, _ := databaseRowNoticeText(after)
	at := 0
	for at < len(was) && at < len(now) && was[at] == now[at] {
		at++
	}
	return at, len(was) > databaseRowNoticeValueRunes || len(now) > databaseRowNoticeValueRunes
}

// databaseRowNoticeShown is a change as a notice keeps it: a long text's
// before and after cut alike from rune `from`, each with its whole value's
// fingerprint.
func databaseRowNoticeShown(propertyID string, before, after pageHistoryRowValue, from int) databaseRowNoticeChange {
	change := databaseRowNoticeChange{PropertyID: propertyID, Before: before, After: after, From: from}
	if cut, ok := databaseRowNoticeCut(before, from); ok {
		change.Before, change.BeforeWhole = cut, databaseRowNoticeWhole(before)
	}
	if cut, ok := databaseRowNoticeCut(after, from); ok {
		change.After, change.AfterWhole = cut, databaseRowNoticeWhole(after)
	}
	return change
}

// databaseRowNoticeCut keeps a text from rune `from`, as much as a notice
// keeps, marked "…" where it goes on before or after, without its spans,
// which would no longer fit it; false for a text kept whole or another kind.
func databaseRowNoticeCut(value pageHistoryRowValue, from int) (pageHistoryRowValue, bool) {
	text, ok := databaseRowNoticeText(value)
	if !ok || (from == 0 && len(text) <= databaseRowNoticeValueRunes) {
		return value, false
	}
	from = min(from, len(text))
	end := min(len(text), from+databaseRowNoticeValueRunes)
	kept := string(text[from:end])
	if from > 0 {
		kept = "…" + kept
	}
	if end < len(text) {
		kept += "…"
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return value, false
	}
	return pageHistoryRowValue{Type: value.Type, Value: encoded}, true
}

// databaseRowNoticeWhole is a value's fingerprint, the same for values
// databaseRowNotificationSameValue finds the same with the same spans.
func databaseRowNoticeWhole(value pageHistoryRowValue) string {
	var decoded any
	if json.Unmarshal(value.Value, &decoded) != nil || decoded == "" {
		decoded = nil
	}
	if list, ok := decoded.([]any); ok && len(list) == 0 {
		decoded = nil
	}
	canonical, _ := json.Marshal(decoded)
	sum := sha256.Sum256([]byte(string(canonical) + "\x00" + strings.TrimSpace(string(value.Spans))))
	return hex.EncodeToString(sum[:16])
}

// databaseRowNoticeKeptWhole is a kept value's whole fingerprint: the one
// kept with it where it was cut, else its own.
func databaseRowNoticeKeptWhole(value pageHistoryRowValue, whole string) string {
	if whole != "" {
		return whole
	}
	return databaseRowNoticeWhole(value)
}

// notificationRowChangesNow gives each row change notice's changes as its
// reader reads them, a mention closed to them closed (historyValuesAsRead),
// each property as it is named now and one gone since left out, and takes
// them out of its line's spans, which they don't spell.
func notificationRowChangesNow(app core.App, readerID string, items []notificationInboxRecord) {
	kept := map[int]databaseRowNoticeChanges{}
	ids := []any{}
	for index, item := range items {
		if !strings.HasPrefix(item.ActivityKey, databaseRowUpdateActivityPrefix) {
			continue
		}
		changes, ok := decodeDatabaseRowNoticeChanges(string(item.PreviewSpans))
		if !ok {
			continue
		}
		items[index].PreviewSpans = nil
		kept[index] = changes
		for _, change := range changes.Changes {
			ids = append(ids, change.PropertyID)
		}
	}
	if len(ids) == 0 {
		return
	}
	properties := []struct {
		ID       string `db:"id"`
		Name     string `db:"name"`
		Type     string `db:"type"`
		Position string `db:"position"`
		Config   string `db:"config"`
	}{}
	// dropped read: lines of a notice only; unread, the notice says its sentence alone
	if app.DB().Select("id", "name", "type", "position", "config").From("leafen_database_properties").
		Where(dbx.In("id", ids...)).All(&properties) != nil {
		return
	}
	named, sight := map[string]notificationChangedProperty{}, newSettingsSight(app, readerID)
	told := map[string][]json.RawMessage{}
	for _, changes := range kept {
		for _, change := range changes.Changes {
			told[change.PropertyID] = append(told[change.PropertyID], change.Before.Value, change.After.Value)
		}
	}
	for _, property := range properties {
		// dropped read: its options only; unread, a value of it is told without its name
		config, _ := sight.changedPropertyConfig(property.ID, property.Type, notificationPropertyConfig(property.Config), told[property.ID]...)
		named[property.ID] = notificationChangedProperty{ID: property.ID, Name: property.Name, Type: property.Type,
			Position: property.Position, Config: config}
	}
	closer := readerCloser(app, readerID)
	order := make([]int, 0, len(kept))
	for index := range kept {
		order = append(order, index)
	}
	sort.Ints(order)
	for _, index := range order {
		before, after := map[string]pageHistoryRowValue{}, map[string]pageHistoryRowValue{}
		for _, change := range kept[index].Changes {
			if _, found := named[change.PropertyID]; found {
				before[change.PropertyID], after[change.PropertyID] = change.Before, change.After
			}
		}
		historyValuesAsRead(before, closer)
		historyValuesAsRead(after, closer)
		for _, change := range kept[index].Changes {
			property, found := named[change.PropertyID]
			if !found {
				continue
			}
			// A relation says by name the pages it gained and lost.
			// dropped read: names of a relation's pages only; unread, its change names none, as one closed to the reader
			titles, _ := relationChangeRowTitles(app, readerID, before[change.PropertyID], after[change.PropertyID])
			items[index].Changes = append(items[index].Changes, notificationPropertyChange{
				Property: property, Before: before[change.PropertyID], After: after[change.PropertyID], Again: change.Again, RelationTitles: titles,
			})
		}
	}
}

// notificationPropertyConfig is a property's settings as stored, none when unreadable.
func notificationPropertyConfig(stored string) json.RawMessage {
	if strings.TrimSpace(stored) == "" || !json.Valid([]byte(stored)) {
		return nil
	}
	return json.RawMessage(stored)
}
