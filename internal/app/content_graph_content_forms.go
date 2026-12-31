package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// The form each key of a block's content is read in, by the screen and by what
// the server makes of a block. A key given in another form was kept and showed
// nothing — a picture whose url is a number, a to-do whose checked is a word —
// or, a caption or a rich text given as words, failed the save as if the
// server were broken (2026-12-28). A change that writes one is refused with
// the key and its form where it comes in; blocks the server brings back or
// copies are as they were stored. Kinds of block whose content is read whole
// (normalizeGraphBlockTypedContent) say their own, and so do a list's mark, a
// quote's size and a to-do's people and date.

// graphContentForm is what a content key holds, in a refusal's words.
type graphContentForm string

const (
	graphContentText   graphContentForm = "text"
	graphContentNumber graphContentForm = "a number"
	graphContentSwitch graphContentForm = "true or false"
	graphContentObject graphContentForm = "an object"
	graphContentSpans  graphContentForm = `a list of spans, each {"text": "…"} with optional marks`
)

// graphContentFormNamed are the forms by their names in the wire contract.
var graphContentFormNamed = map[string]graphContentForm{
	"text": graphContentText, "number": graphContentNumber, "switch": graphContentSwitch, "object": graphContentObject, "spans": graphContentSpans,
}

// graphBlockContentForms are, by block type, the forms of the keys it reads,
// and by no type those of the keys read in one form wherever a block has them:
// a caption, a block's words and its color. The web reads a stored block
// without a key that isn't in its form (blockContentRead.ts).
var graphBlockContentForms = func() map[string]map[string]graphContentForm {
	forms := map[string]map[string]graphContentForm{"": {}}
	for _, read := range graphContentForms {
		types := read.Types
		if len(types) == 0 {
			types = []string{""}
		}
		for _, blockType := range types {
			if forms[blockType] == nil {
				forms[blockType] = map[string]graphContentForm{}
			}
			for _, key := range read.Keys {
				forms[blockType][key] = graphContentFormNamed[read.Form]
			}
		}
	}
	return forms
}()

// graphContentFormAt is the form a key of a block of the type is read in.
func graphContentFormAt(blockType, key string) (graphContentForm, bool) {
	form, known := graphBlockContentForms[blockType][key]
	if !known {
		form, known = graphBlockContentForms[""][key]
	}
	return form, known
}

// graphBlockContentAsRead is what is stored of a block as the writer of a
// change read it: without the keys kept in another form than they are read in,
// which the screen leaves out, but for those the change says it read, base. A
// to-do kept with a word as its checked could else never be checked, as one
// changed elsewhere since.
func graphBlockContentAsRead(blockType string, stored, base map[string]any) map[string]any {
	read := make(map[string]any, len(stored))
	for key, value := range stored {
		if form, known := graphContentFormAt(blockType, key); known {
			_, said := base[key]
			if raw, err := json.Marshal(value); err == nil && !said && !form.holds(raw) {
				continue
			}
		}
		read[key] = value
	}
	return read
}

// graphBlockContentFormProblem says which key of a block's content is given in
// another form than it is read in; "" when none is. A key that is null is left
// out, and one given as its writer read it, base, changes nothing.
func graphBlockContentFormProblem(blockType string, content, base json.RawMessage) string {
	fields, read := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	if json.Unmarshal(content, &fields) != nil {
		// Content that isn't an object is checked where the block is made.
		return ""
	}
	_ = json.Unmarshal(base, &read)
	wrong := []string{}
	for key, value := range fields {
		form, known := graphContentFormAt(blockType, key)
		if !known || form.holds(value) || sameJSONValue(value, read[key]) {
			continue
		}
		wrong = append(wrong, fmt.Sprintf("content.%s is %s, %s", key, form, form.notHeld(value)))
	}
	if len(wrong) == 0 {
		return ""
	}
	return slices.Min(wrong)
}

// holds reports whether a JSON value is in the form.
func (form graphContentForm) holds(value json.RawMessage) bool {
	kind := jsonValueKind(value)
	switch {
	case kind == "null":
		return true
	case form == graphContentSpans:
		return graphSpansReadable(value)
	case form == graphContentText || form == graphContentNumber || form == graphContentSwitch || form == graphContentObject:
		return kind == string(form)
	}
	return false
}

// notHeld says what a value that isn't in the form is.
func (form graphContentForm) notHeld(value json.RawMessage) string {
	if kind := jsonValueKind(value); form != graphContentSpans || kind != "a list" {
		return "not " + kind
	}
	return "and one here isn't"
}

// graphSpansReadable reports whether a JSON value is a list of spans, each
// with its words.
func graphSpansReadable(value json.RawMessage) bool {
	spans, typed := []map[string]any{}, []graphTextSpan{}
	if json.Unmarshal(value, &spans) != nil || json.Unmarshal(value, &typed) != nil {
		return false
	}
	return !slices.ContainsFunc(spans, func(span map[string]any) bool {
		_, words := span["text"].(string)
		return !words
	})
}

// jsonValueKind is what a JSON value is, in a refusal's words.
func jsonValueKind(value json.RawMessage) string {
	value = bytes.TrimSpace(value)
	if len(value) == 0 {
		return "null"
	}
	switch value[0] {
	case '"':
		return string(graphContentText)
	case '{':
		return string(graphContentObject)
	case '[':
		return "a list"
	case 't', 'f':
		return string(graphContentSwitch)
	case 'n':
		return "null"
	}
	return string(graphContentNumber)
}

// sameJSONValue reports whether two JSON values say the same.
func sameJSONValue(one, other json.RawMessage) bool {
	var compactOne, compactOther bytes.Buffer
	return len(other) > 0 && json.Compact(&compactOne, one) == nil && json.Compact(&compactOther, other) == nil &&
		bytes.Equal(compactOne.Bytes(), compactOther.Bytes())
}

// refuseMisformedGraphBlocks refuses a change whose blocks' contents hold a key
// in another form than it is read in, with the block and the key.
func refuseMisformedGraphBlocks(operations []graphOperation) error {
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		block := operation.Block
		if problem := graphBlockContentFormProblem(strings.TrimSpace(block.Type), block.Content, block.BaseContent); problem != "" {
			return graphRefused(errorCodeGraphInvalid, "Check the block content.", "operations[%d].block.%s (%s block %.80q)", index, problem, block.Type, block.ID)
		}
	}
	return nil
}
