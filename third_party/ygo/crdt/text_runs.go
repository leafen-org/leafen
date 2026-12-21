package crdt

import (
	"maps"
	"slices"
	"unicode/utf16"
)

// TextRun is a string a V1 update carries into a text, or the part of it
// that stands in one place of the document, as RewriteTextRunsV1 and
// TextRunsV1 show it: the name of the root text holding it ("" when that
// isn't known or the text isn't a root), the formatting it has where it
// stands, its characters, and whether the document has deleted it since.
// (Leafen fork.)
type TextRun struct {
	Root       string
	Attributes map[string]any
	Text       string
	Deleted    bool
}

// RewriteTextRunsV1 returns a V1 update with the characters of each string
// it carries into a text passed through rewrite, which answers the new
// characters and whether to change them. A string keeps its place and its
// length: an answer of another length in UTF-16 units is ignored. The
// structs are decoded without integrating and encoded again, as
// RewriteUpdateV1 does, so their IDs, clocks and lengths are the update's
// own, and the update itself comes back when nothing changed.
//
// Where doc holds a string live, its root and formatting are doc's: the
// formats to its left, as a text's delta reads them. A string doc split
// since comes in as many runs, each as it stands. Otherwise — a string doc
// deleted since, or doesn't hold yet — its formatting is what it was written
// with: the formats of the update its origins pass, over those doc has
// where they leave the update; and its root is the update's, or else doc's,
// which knows where a string it deleted stood. The formatting of one doc
// deleted may be gone with it, as a document keeps nothing of what it
// collects, so its run says it was deleted. (Leafen: a server shows each
// reader a text's mentions as that reader may read them.)
func RewriteTextRunsV1(doc *Doc, update []byte, rewrite func(TextRun) (string, bool)) ([]byte, error) {
	changed := false
	perClient, ds, err := visitTextRunsV1(doc, update, func(item *Item, runs []TextRun) {
		next, changes := make([]string, len(runs)), false
		for index, run := range runs {
			next[index] = run.Text
			if text, ok := rewrite(run); ok && text != run.Text && utf16Len(text) == utf16Len(run.Text) {
				next[index], changes = text, true
			}
		}
		if !changes {
			return
		}
		text := ""
		for _, part := range next {
			text += part
		}
		item.Content = NewContentString(text)
		changed = true
	})
	if err != nil {
		return nil, err
	}
	if !changed {
		return update, nil
	}
	return encodeStructStoreV1(perClient, ds, StateVector{}), nil
}

// TextRunsV1 is the runs RewriteTextRunsV1 would pass its rewrite, for an
// update that is only read. (Leafen fork.)
func TextRunsV1(doc *Doc, update []byte) ([]TextRun, error) {
	found := []TextRun{}
	_, _, err := visitTextRunsV1(doc, update, func(_ *Item, runs []TextRun) { found = append(found, runs...) })
	return found, err
}

// visitTextRunsV1 decodes the update and gives visit each string it carries
// into a text, with its runs in order.
func visitTextRunsV1(doc *Doc, update []byte, visit func(*Item, []TextRun)) (map[ClientID][]*Item, DeleteSet, error) {
	perClient, ds, err := buildMergeStore([][]byte{update}, decodeStructsV1)
	if err != nil {
		return nil, DeleteSet{}, err
	}
	written := []*Item{}
	for _, client := range clientsSorted(perClient) {
		for _, item := range perClient[client] {
			if _, ok := item.Content.(*ContentString); ok && !item.Deleted {
				written = append(written, item)
			}
		}
	}
	if len(written) == 0 {
		return perClient, ds, nil
	}
	for index, places := range textRunPlaces(doc, newUpdateStructs(perClient), written) {
		item := written[index]
		text := item.Content.(*ContentString).Str
		runs := make([]TextRun, len(places))
		var units []uint16
		if len(places) > 1 {
			units = utf16.Encode([]rune(text))
		}
		from := 0
		for at, place := range places {
			runs[at] = place.run
			runs[at].Text = text
			if len(places) > 1 {
				runs[at].Text = string(utf16.Decode(units[from : from+place.length]))
				from += place.length
			}
		}
		visit(item, runs)
	}
	return perClient, ds, nil
}

// textRunPlace is where a run stands: its run but for the characters, how
// many UTF-16 units it has, and the formats the update tells of it, which go
// over those doc has there.
type textRunPlace struct {
	run    TextRun
	length int
	told   map[string]any
}

// textRunPlaces finds, for each string written, its runs and where they
// stand, walking each text of doc they stand in once.
func textRunPlaces(doc *Doc, own *updateStructs, written []*Item) [][]*textRunPlace {
	places := make([][]*textRunPlace, len(written))
	// The places in each text of doc, by the item each stands at or after.
	standing := map[*abstractType]map[*Item][]*textRunPlace{}
	stand := func(at *Item, place *textRunPlace) {
		if at == nil || at.Parent == nil {
			return
		}
		if at.Parent.item == nil && place.run.Root == "" {
			place.run.Root = at.Parent.name
		}
		if standing[at.Parent] == nil {
			standing[at.Parent] = map[*Item][]*textRunPlace{}
		}
		standing[at.Parent][at] = append(standing[at.Parent][at], place)
	}
	if doc != nil {
		doc.mu.RLock()
		defer doc.mu.RUnlock()
	}
	find := func(id *ID) *Item {
		if doc == nil || id == nil {
			return nil
		}
		return doc.store.Find(*id)
	}
	for index, item := range written {
		end := item.ID.Clock + uint64(item.Content.Len())
		for clock := item.ID.Clock; clock < end; {
			at := ID{Client: item.ID.Client, Clock: clock}
			held, until := find(&at), end
			if held != nil {
				until = min(end, held.ID.Clock+uint64(held.Content.Len()))
			}
			place := &textRunPlace{length: int(until - clock)}
			places[index] = append(places[index], place)
			clock = until
			if held != nil && !held.Deleted {
				stand(held, place)
				continue
			}
			// Deleted since, or not held yet: what the update tells of it goes
			// over where doc has it, or has what it follows.
			place.run.Deleted = held != nil
			if parent := own.parent(item); parent != nil && parent.item == nil {
				place.run.Root = parent.name
			}
			followed := own.formattedAfter(item.Origin)
			place.told = followed.formats
			switch {
			case held != nil:
				stand(held, place)
			case at.Clock > item.ID.Clock:
				// Doc holds the string's beginning alone, which it goes on.
				stand(find(&ID{Client: at.Client, Clock: at.Clock - 1}), place)
			default:
				stand(find(followed.left), place)
			}
			if right := find(item.OriginRight); place.run.Root == "" && right != nil && right.Parent != nil && right.Parent.item == nil {
				place.run.Root = right.Parent.name
			}
		}
	}
	for text, wanted := range standing {
		formats, left := map[string]any{}, len(wanted)
		for at := text.start; at != nil && left > 0; at = at.Right {
			if format, ok := at.Content.(*ContentFormat); ok && !at.Deleted {
				formats[format.Key] = format.Val
			}
			here, ok := wanted[at]
			if !ok {
				continue
			}
			left--
			for _, place := range here {
				place.run.Attributes = standingFormats(formats, place.told)
			}
		}
	}
	for _, runs := range places {
		for _, place := range runs {
			if place.run.Attributes == nil {
				place.run.Attributes = standingFormats(nil, place.told)
			}
		}
	}
	return places
}

// standingFormats are formats with those told over them, less the ended ones.
func standingFormats(formats, told map[string]any) map[string]any {
	standing := make(map[string]any, len(formats)+len(told))
	maps.Copy(standing, formats)
	maps.Copy(standing, told)
	maps.DeleteFunc(standing, func(_ string, value any) bool { return value == nil })
	return standing
}

// updateStructs reads the structs of an update decoded without integrating,
// each of which names its type only when it follows no other.
type updateStructs struct {
	store   *StructStore
	parents map[*Item]*abstractType // found so far; nil where the update doesn't tell
	// formatted is the formatting right after a struct, found so far.
	formatted map[*Item]updateFormatting
}

// updateFormatting is the formatting an update tells where a struct of it
// follows another: the formats the structs' origins pass, nil for an ended
// one, and the struct outside the update the first of them follows, nil when
// it follows none.
type updateFormatting struct {
	formats map[string]any
	left    *ID
}

func newUpdateStructs(perClient map[ClientID][]*Item) *updateStructs {
	store := newStructStore()
	store.clients = perClient
	return &updateStructs{store: store, parents: map[*Item]*abstractType{}, formatted: map[*Item]updateFormatting{}}
}

// parent is the type item stands in: its own, or that of the structs it
// follows in the update, each looked through once.
func (structs *updateStructs) parent(item *Item) *abstractType {
	var parent *abstractType
	var passed []*Item
	for at := item; at != nil; {
		if at.Parent != nil {
			parent = at.Parent
			break
		}
		if found, ok := structs.parents[at]; ok {
			parent = found
			break
		}
		structs.parents[at] = nil // a walk that comes back here learns nothing
		passed = append(passed, at)
		switch {
		case at.Origin != nil:
			at = structs.store.Find(*at.Origin)
		case at.OriginRight != nil:
			at = structs.store.Find(*at.OriginRight)
		default:
			at = nil
		}
	}
	for _, at := range passed {
		structs.parents[at] = parent
	}
	return parent
}

// formattedAfter is the formatting right after the struct named, as whoever
// wrote behind it had it, each struct of the update looked through once.
func (structs *updateStructs) formattedAfter(id *ID) updateFormatting {
	formatting := updateFormatting{}
	var passed []*Item
	for id != nil {
		at := structs.store.Find(*id)
		if at == nil {
			formatting.left = id
			break
		}
		if found, ok := structs.formatted[at]; ok {
			formatting = found
			break
		}
		structs.formatted[at] = updateFormatting{} // a walk that comes back here learns nothing
		passed = append(passed, at)
		id = at.Origin
	}
	for _, at := range slices.Backward(passed) {
		if format, ok := at.Content.(*ContentFormat); ok {
			formats := make(map[string]any, len(formatting.formats)+1)
			maps.Copy(formats, formatting.formats)
			formats[format.Key] = format.Val
			formatting.formats = formats
		}
		structs.formatted[at] = formatting
	}
	return formatting
}
