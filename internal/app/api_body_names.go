package app

import (
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	"io"
	"slices"
	"strings"
)

// The names a request's body holds are looked through as the body is read,
// against what its operation reads of it (apiOperationInputOf): of a body of
// any size only the names of the objects around the place being read are
// held, and of a value no more than whether it asks anything. Held whole and
// read into maps, a body of many small entries takes ten times its size, so
// only one up to 64 KB was looked through, and a longer one was written over
// what it said it had read, its name for it misspelt (2026-12-27).

// apiNamesComparedMost bounds how many names one body has compared letter by
// letter with those its operation reads. The same names in every entry of a
// list are compared once, so only a body made of ever new ones reaches it.
const apiNamesComparedMost = 20_000

// apiUnreadNames finds what a request names that its operation doesn't read.
type apiUnreadNames struct {
	input apiOperationInput
	// every tells each name that isn't read, as an agent is told; else those
	// plainly meant for one that is (misnamedField).
	every   bool
	records map[string]*apiRecordNames
	settled map[string]bool
	left    int
	found   []apiUnreadName
}

type apiUnreadName struct {
	name  string
	depth int
	reads []string
}

// apiRecordNames are the names one record's object is read by.
type apiRecordNames struct {
	fields []nativeOperationInputField
	// own is how many of the fields are the record's, before those the body's
	// other actions read.
	own   int
	reads []string
	at    map[string]int
	// others are the names seen that aren't read as they are: which one a
	// name is in other capitals, or whether it may be meant for one.
	others map[string]int
}

const (
	apiNameAsksNothing = -1
	apiNameMayBeMeant  = -2
)

func newAPIUnreadNames(input apiOperationInput, every bool) *apiUnreadNames {
	return &apiUnreadNames{
		input: input, every: every, left: apiNamesComparedMost,
		records: map[string]*apiRecordNames{}, settled: map[string]bool{},
	}
}

// fields are the names found as a refusal tells them, those nearest the
// body's own level first.
func (names *apiUnreadNames) fields() []apiErrorField {
	fields := make([]apiErrorField, 0, len(names.found))
	for _, found := range names.found {
		allowed := slices.Compact(slices.Sorted(slices.Values(found.reads)))
		if len(allowed) > apiErrorFieldsMax {
			allowed = append(allowed[:apiErrorFieldsMax:apiErrorFieldsMax], "…")
		}
		fields = append(fields, apiErrorField{Name: found.name, Problem: apiErrorFieldUnknown, Allowed: allowed})
	}
	return fields
}

// tell keeps a name that isn't read, once however many entries hold it.
func (names *apiUnreadNames) tell(prefix, name string, reads []string) {
	found := apiUnreadName{name: prefix + name, depth: strings.Count(prefix, "."), reads: reads}
	at, told := slices.BinarySearchFunc(names.found, found, func(one, other apiUnreadName) int {
		return cmp.Or(cmp.Compare(one.depth, other.depth), strings.Compare(one.name, other.name))
	})
	if told || at >= apiErrorFieldsMax {
		return
	}
	names.found = slices.Insert(names.found, at, found)
	names.found = names.found[:min(len(names.found), apiErrorFieldsMax)]
}

// meant is whether a name is plainly meant for one of reads that wasn't given.
func (names *apiUnreadNames) meant(name string, reads []string, given func(string) bool) bool {
	if names.left <= 0 {
		return false
	}
	names.left--
	return misnamedField(name, reads, given) != ""
}

// note tells which of the names an object asks by are meant for one of reads:
// exact for a query's, read only as they are, and not a body's, whose
// capitals don't matter.
func (names *apiUnreadNames) note(prefix string, reads []string, asked []string, exact bool) {
	given := func(read string) bool {
		return slices.ContainsFunc(asked, func(name string) bool { return apiNameReadAs(name, read, exact) })
	}
	for _, name := range asked {
		if !slices.ContainsFunc(reads, func(read string) bool { return apiNameReadAs(name, read, exact) }) && names.meant(name, reads, given) {
			names.tell(prefix, name, reads)
		}
	}
}

// body looks through a request's JSON body and is whether it read as one
// object. One that didn't names nothing: its operation can't read it either.
func (names *apiUnreadNames) body(body io.Reader) bool {
	decoder := jsontext.NewDecoder(&shortTexts{Reader: body}, jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	before := slices.Clone(names.found)
	if decoder.PeekKind() != jsontext.KindBeginObject {
		return false
	}
	if _, err := names.object(decoder, names.input.Record, ""); err != nil {
		names.found = before
		return false
	}
	return true
}

// recordNames are the names a record's object is read by; at the body's own
// level those its other actions read too.
func (names *apiUnreadNames) recordNames(record string, body bool) *apiRecordNames {
	key := record
	if body {
		key += "."
	}
	if held, known := names.records[key]; known {
		return held
	}
	own := names.input.Records[record]
	held := &apiRecordNames{fields: slices.Clone(own), own: len(own), at: map[string]int{}, others: map[string]int{}}
	if body {
		for _, other := range names.input.Actions {
			held.fields = append(held.fields, names.input.Records[other]...)
		}
	}
	for index, field := range held.fields {
		held.reads = append(held.reads, field.Name)
		if _, seen := held.at[field.Name]; !seen {
			held.at[field.Name] = index
		}
	}
	names.records[key] = held
	return held
}

// readAs is which of a record's fields a name that isn't one's own is read
// as, whatever its capitals, or whether it may be meant for one.
func (names *apiUnreadNames) readAs(held *apiRecordNames, name string) int {
	if at, known := held.others[name]; known {
		return at
	}
	if names.left <= 0 {
		return apiNameAsksNothing
	}
	at := slices.IndexFunc(held.reads, func(read string) bool { return apiNameReadAs(name, read, false) })
	if at < 0 && names.meant(name, held.reads, func(string) bool { return false }) {
		at = apiNameMayBeMeant
	}
	held.others[name] = at
	return at
}

// object looks through one object read as a record, and what its fields hold;
// it asks something unless it is empty (namesAsked).
func (names *apiUnreadNames) object(decoder *jsontext.Decoder, record, prefix string) (asks bool, _ error) {
	held := names.recordNames(record, prefix == "")
	// Nothing is known of what some records read. An operation that reads no
	// body has an agent told what it sent in one, but for the mutationId made
	// for it (native_api_body_mutation_id.go).
	if len(prefix) > apiErrorPathBytes || held.own == 0 && (record != "" || !names.every) {
		return eachHeld(decoder, func(string) error { return decoder.SkipValue() })
	}
	given, unread := make([]byte, len(held.reads)), []string{}
	asks, err := eachHeld(decoder, func(name string) error {
		at, read := held.at[name]
		field := nativeOperationInputField{}
		if read && (names.every || at < held.own) {
			field = held.fields[at]
		}
		asks, err := names.value(decoder, record, prefix, name, field)
		switch {
		case err != nil:
			return err
		case !read && names.every:
			if record != "" || name != nativeMutationIDField {
				names.tell(prefix, name, held.reads)
			}
			return nil
		case !asks:
			return nil
		case !read:
			at = names.readAs(held, name)
		}
		if at >= 0 {
			given[at] = 1
		} else if at == apiNameMayBeMeant && !slices.Contains(unread, name) {
			unread = append(unread, name)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	for _, name := range unread {
		if names.meantBeside(held, record, name, given) {
			names.tell(prefix, name, held.reads)
		}
	}
	return asks, nil
}

// meantBeside is whether a name is meant for one its object reads and wasn't
// given, compared once for all the entries that hold the same.
func (names *apiUnreadNames) meantBeside(held *apiRecordNames, record, name string, given []byte) bool {
	key := record + " " + string(given) + " " + name
	meant, known := names.settled[key]
	if !known {
		meant = names.meant(name, held.reads, func(read string) bool {
			for at, other := range held.reads {
				if given[at] == 1 && strings.EqualFold(other, read) {
					return true
				}
			}
			return false
		})
		names.settled[key] = meant
	}
	return meant
}

// value looks through what a name holds — the records its field is read into,
// what narrows a view — and is whether it asks anything (namesAsked).
func (names *apiUnreadNames) value(decoder *jsontext.Decoder, record, prefix, name string, field nativeOperationInputField) (asks bool, _ error) {
	kind := decoder.PeekKind()
	switch kind {
	case jsontext.KindString:
		text, err := decoder.ReadValue()
		return len(text) > len(`""`), err
	case jsontext.KindBeginObject, jsontext.KindBeginArray:
	default:
		asks = kind != jsontext.KindNull && (kind != jsontext.KindFalse || !falseAsksNothing(name))
		return asks, decoder.SkipValue()
	}
	if record == "GraphView" && field.Name == "config" && kind == jsontext.KindBeginObject && !strings.HasSuffix(prefix, ".base.") {
		return names.viewConfig(decoder, prefix+"config.")
	}
	if entries, isMap := strings.CutPrefix(field.Type, "map of "); isMap && kind == jsontext.KindBeginObject {
		return eachHeld(decoder, func(key string) error {
			_, err := names.held(decoder, entries, prefix+name+"."+key)
			return err
		})
	}
	return names.held(decoder, field.Type, prefix+name)
}

// held looks through a value read as its type says: the record it is, or each
// of a list of them. One of another kind than its type is its operation's to
// refuse (api_error_wrong_types.go).
func (names *apiUnreadNames) held(decoder *jsontext.Decoder, fieldType, place string) (asks bool, _ error) {
	record, list := apiInputRecordOf(fieldType), strings.HasSuffix(fieldType, "[]")
	_, isRecord := names.input.Records[record]
	switch kind := decoder.PeekKind(); {
	case kind == jsontext.KindBeginObject && isRecord && !list:
		return names.object(decoder, record, place+".")
	case kind == jsontext.KindBeginArray && isRecord && list:
		return eachHeld(decoder, func(string) error {
			_, err := names.held(decoder, record, place+"[]")
			return err
		})
	case kind == jsontext.KindBeginObject, kind == jsontext.KindBeginArray:
		return eachHeld(decoder, func(string) error { return decoder.SkipValue() })
	}
	return true, decoder.SkipValue()
}

// viewConfig looks through a view's settings, held whole for it: its body's
// operation holds them so too.
func (names *apiUnreadNames) viewConfig(decoder *jsontext.Decoder, prefix string) (asks bool, _ error) {
	raw, err := decoder.ReadValue()
	if err != nil {
		return false, err
	}
	config := map[string]any{}
	if json.Unmarshal(raw, &config) == nil {
		apiMisnamedInView(prefix, config, names.note)
	}
	return len(config) > 0, nil
}

// eachHeld reads the object or the list a decoder is at, each reading one of
// its values, with its name in an object; held is whether it had any.
func eachHeld(decoder *jsontext.Decoder, each func(name string) error) (held bool, _ error) {
	opened, err := decoder.ReadToken()
	if err != nil {
		return false, err
	}
	end := jsontext.Kind(jsontext.KindEndArray)
	named := opened.Kind() == jsontext.KindBeginObject
	if named {
		end = jsontext.KindEndObject
	}
	for decoder.PeekKind() != end {
		name := ""
		if named {
			token, err := decoder.ReadToken()
			if err != nil {
				return false, err
			}
			name = token.String()
		}
		if err := each(name); err != nil {
			return false, err
		}
		held = true
	}
	_, err = decoder.ReadToken()
	return held, err
}

// shortTextBytes is how much of a text is read on to look through a body's names.
const shortTextBytes = 1 << 10

// shortTexts reads JSON with its long texts, names among them, cut: the
// decoder holds a text whole, and one may be nearly all of a body.
type shortTexts struct {
	io.Reader
	inside, cut bool
	length      int
	// escape is how much of an escape is left, 1 before its letter.
	escape int
}

func (texts *shortTexts) Read(data []byte) (int, error) {
	for {
		count, err := texts.Reader.Read(data)
		kept := data[:0]
		for _, letter := range data[:count] {
			if texts.passes(letter) {
				kept = append(kept, letter)
			}
		}
		if len(kept) > 0 || err != nil || len(data) == 0 {
			return len(kept), err
		}
	}
}

// passes is whether the next byte is read on.
func (texts *shortTexts) passes(letter byte) bool {
	switch {
	case !texts.inside:
		texts.inside, texts.cut, texts.length = letter == '"', false, 0
		return true
	case texts.escape == 1 && letter == 'u':
		texts.escape = 5
	case texts.escape == 1:
		texts.escape = 0
	case texts.escape > 1:
		// Its last digit ends it.
		if texts.escape--; texts.escape == 1 {
			texts.escape = 0
		}
	case letter == '"':
		texts.inside = false
		return true
	default:
		texts.cut = texts.cut || texts.length >= shortTextBytes
		if letter == '\\' {
			texts.escape = 1
		}
	}
	texts.length++
	return !texts.cut
}
