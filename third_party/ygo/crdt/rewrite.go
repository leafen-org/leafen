package crdt

import (
	"bytes"
	"io"

	"github.com/reearth/ygo/encoding"
)

// RewriteUpdateV1 returns a V1 update with every string value it carries — in
// ContentAny, ContentJSON, ContentEmbed and ContentFormat values, nested maps
// and arrays included, and map entries' keys (ParentSub) — passed through
// rewrite, which answers the new string and whether to change it. Strings in
// a text (ContentString) and format keys stay. Each struct is decoded
// without integrating and encoded again, so its ID, clock and length are the
// update's own (Leafen: a workspace moved to another server names the
// accounts there its people were paired with, inside its pages' history).
func RewriteUpdateV1(update []byte, rewrite func(string) (string, bool)) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(len(update))
	if err := RewriteUpdateV1To(&out, update, rewrite); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// rewriteWritten is how much of a rewritten update RewriteUpdateV1To gathers
// before it writes it on.
const rewriteWritten = 64 << 10

// RewriteUpdateV1To is RewriteUpdateV1 written to w as it goes: the update is
// read a struct at a time, each written as soon as it is rewritten, in the
// order the update gives them, its delete set after them as it came. What is
// held is the update and one struct, never its structs together (Leafen: a
// page's state of 60 MB, decoded whole, held several times that).
func RewriteUpdateV1To(w io.Writer, update []byte, rewrite func(string) (string, bool)) error {
	dec := encoding.NewDecoder(update)
	enc := encoding.NewEncoder()
	written := func(least int) error {
		if len(enc.Bytes()) < least {
			return nil
		}
		_, err := w.Write(enc.Bytes())
		enc.Reset()
		return err
	}
	// The scratch document only resolves the parents' type names.
	scratch := New()
	numClients, err := dec.ReadVarUint()
	if err != nil {
		return wrapUpdateErr(err)
	}
	if numClients > maxV2Items {
		return ErrInvalidUpdate
	}
	enc.WriteVarUint(numClients)
	total := uint64(0)
	for range numClients {
		numStructs, err := dec.ReadVarUint()
		if err != nil {
			return wrapUpdateErr(err)
		}
		if total += numStructs; total > maxV2Items {
			return ErrInvalidUpdate
		}
		start, err := readID(dec)
		if err != nil {
			return wrapUpdateErr(err)
		}
		enc.WriteVarUint(numStructs)
		enc.WriteVarUint(uint64(start.Client))
		enc.WriteVarUint(start.Clock)
		clock := start.Clock
		for range numStructs {
			item, err := decodeItem(dec, scratch, start.Client, clock)
			if err != nil {
				return wrapUpdateErr(err)
			}
			if clock, err = structEnd(clock, uint64(item.Content.Len())); err != nil {
				return err
			}
			if skip, isSkip := item.Content.(*contentSkip); isSkip {
				enc.WriteUint8(10)
				enc.WriteVarUint(uint64(skip.length))
				continue
			}
			rewriteItem(item, rewrite)
			encodeItem(enc, item, 0)
			if err := written(rewriteWritten); err != nil {
				return err
			}
		}
	}
	ds, err := decodeDeleteSet(dec)
	if err != nil {
		return wrapUpdateErr(err)
	}
	encodeDeleteSet(enc, ds)
	return written(0)
}

// rewriteItem passes a struct's strings through rewrite, as RewriteUpdateV1
// says.
func rewriteItem(item *Item, rewrite func(string) (string, bool)) {
	if item.ParentSub != nil {
		if next, ok := rewrite(*item.ParentSub); ok {
			item.ParentSub = &next
		}
	}
	switch content := item.Content.(type) {
	case *ContentAny:
		for index, value := range content.Vals {
			content.Vals[index] = rewriteValue(value, rewrite)
		}
	case *ContentJSON:
		for index, value := range content.Vals {
			content.Vals[index] = rewriteValue(value, rewrite)
		}
	case *ContentEmbed:
		content.Val = rewriteValue(content.Val, rewrite)
	case *ContentFormat:
		content.Val = rewriteValue(content.Val, rewrite)
	}
}

// RewriteValuesV1 returns a V1 update with each value it carries — one of
// ContentAny's or ContentJSON's, what a map's entry or an array's place
// holds, however deep — passed whole to rewrite, which may change it in
// place and answers the value to carry and whether it changed. The structs
// are decoded without integrating and encoded again, as RewriteUpdateV1
// does, so their IDs, clocks and lengths are the update's own, and the
// update itself comes back when nothing changed. A value the update carries
// though the document has replaced it since is passed too. (Leafen: a server
// shows each reader a page's blocks as that reader may read them.)
func RewriteValuesV1(update []byte, rewrite func(value any) (any, bool)) ([]byte, error) {
	perClient, ds, err := buildMergeStore([][]byte{update}, decodeStructsV1)
	if err != nil {
		return nil, err
	}
	changed := false
	each := func(values []any) {
		for index, value := range values {
			if next, ok := rewrite(value); ok {
				values[index], changed = next, true
			}
		}
	}
	for _, client := range clientsSorted(perClient) {
		for _, item := range perClient[client] {
			switch content := item.Content.(type) {
			case *ContentAny:
				each(content.Vals)
			case *ContentJSON:
				each(content.Vals)
			}
		}
	}
	if !changed {
		return update, nil
	}
	return encodeStructStoreV1(perClient, ds, StateVector{}), nil
}

// FormatsV1 passes each format a V1 update puts in a text — its key and its
// value — to each, one whose own update deletes it again left out. The structs
// are decoded without integrating, so a format that waits for what comes
// before it is told as well (Leafen: a server asks before it takes an address
// a reader's screen would ask by itself).
func FormatsV1(update []byte, each func(key string, value any)) error {
	perClient, deleted, err := buildMergeStore([][]byte{update}, decodeStructsV1)
	if err != nil {
		return err
	}
	for _, client := range clientsSorted(perClient) {
		for _, item := range perClient[client] {
			if format, ok := item.Content.(*ContentFormat); ok && !deleted.IsDeleted(item.ID) {
				each(format.Key, format.Val)
			}
		}
	}
	return nil
}

func rewriteValue(value any, rewrite func(string) (string, bool)) any {
	switch typed := value.(type) {
	case string:
		if next, ok := rewrite(typed); ok {
			return next
		}
	case []any:
		for index, item := range typed {
			typed[index] = rewriteValue(item, rewrite)
		}
	case map[string]any:
		renamed := map[string]any{}
		for key, item := range typed {
			if next, ok := rewrite(key); ok {
				delete(typed, key)
				renamed[next] = rewriteValue(item, rewrite)
				continue
			}
			typed[key] = rewriteValue(item, rewrite)
		}
		for key, item := range renamed {
			typed[key] = item
		}
	}
	return value
}
