package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
)

// withoutOutside is an app's change with what it may not have go outside
// written another way (holdAppGraphOutside): a new block at such an address a
// line that links to it, an HTML file a file block, a file a row names there
// left out of its list, a link its icon and picture. A block in the page
// already stays as it is. False where nothing else is left to write, or where
// what is kept in can't be told from the rest: a button's step, a property's
// or a view's settings.
func (hold *appHold) withoutOutside(input graphMutationInput, kept appKept) (graphMutationInput, bool, error) {
	operations, lines, rest := []graphOperation{}, []graphTextUpdate{}, len(input.TextUpdates)
	for _, operation := range input.Operations {
		needs, err := needsOf(operation)
		if err != nil {
			return input, false, err
		}
		if !kept.has(needs) {
			operations, rest = append(operations, operation), rest+1
			continue
		}
		written, line, told, err := operationWithoutOutside(operation, needs, kept)
		if err != nil || !told {
			return input, false, err
		}
		if operation.Block == nil {
			operations, rest = append(operations, written), rest+1
			continue
		}
		there := 0
		if err := hold.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND [[page_id]] = {:page}`).
			Bind(dbx.Params{"id": operation.Block.ID, "page": hold.pageID}).WithContext(hold.ctx).Row(&there); err != nil {
			return input, false, err
		}
		if there > 0 && written.Block.Type != operation.Block.Type {
			// What it shows is the page's: the app's doesn't take its place.
			hold.asItWas = append(hold.asItWas, needs...)
			continue
		}
		operations = append(operations, written)
		if there > 0 {
			rest++
		}
		if line != nil {
			lines = append(lines, graphTextUpdate{BlockID: operation.Block.ID, Spans: []graphTextSpan{*line}})
		}
	}
	if rest == 0 {
		return input, false, nil
	}
	input.Operations = operations
	updates := []graphTextUpdate{}
	for _, update := range input.TextUpdates {
		update.Spans = spansWithoutOutside(update.Spans, kept)
		updates = append(updates, update)
	}
	if updates = append(updates, lines...); len(updates) > 0 {
		input.TextUpdates = updates
	}
	return input, true, nil
}

// operationWithoutOutside is a block or a row written without what is kept in,
// with the words of the line a block becomes; false for one that can't be told
// from the rest.
func operationWithoutOutside(operation graphOperation, needs []appOutsideNeed, kept appKept) (graphOperation, *graphTextSpan, bool, error) {
	switch {
	case operation.Block != nil:
		block, line, told, err := blockWithoutOutside(*operation.Block, needs, kept)
		operation.Block = &block
		return operation, line, told, err
	case operation.Row != nil:
		row, err := *operation.Row, error(nil)
		row.Values, err = valuesWithoutOutside(row.Values, kept)
		operation.Row = &row
		return operation, nil, true, err
	}
	return operation, nil, false, nil
}

// spansWithoutOutside is a text's words, a link in them without the icon and
// picture kept in.
func spansWithoutOutside(spans []graphTextSpan, kept appKept) []graphTextSpan {
	written := slices.Clone(spans)
	for index, span := range written {
		if kept.has([]appOutsideNeed{{address: shownAddress(graphBlockTypeImage, span.IconURL)}}) {
			written[index].IconURL = ""
		}
		if kept.has([]appOutsideNeed{{address: shownAddress(graphBlockTypeImage, span.ImageURL)}}) {
			written[index].ImageURL = ""
		}
	}
	return written
}

// valuesWithoutOutside are a row's values without the files kept in. A value
// left with none isn't written: the row keeps the files it has.
func valuesWithoutOutside(values map[string]graphRowValue, kept appKept) (map[string]graphRowValue, error) {
	written := make(map[string]graphRowValue, len(values))
	for property, value := range values {
		needs, err := needsOf(value)
		if err != nil {
			return nil, err
		}
		if kept.has(needs) {
			read := any(nil)
			if err := json.Unmarshal(value.Value, &read); err != nil {
				return nil, err
			}
			left := partWithout(read, kept)
			if list, isList := left.([]any); isList && len(list) == 0 {
				continue
			}
			if value.Value, err = json.Marshal(left); err != nil {
				return nil, err
			}
			value.Spans = spansWithoutOutside(value.Spans, kept)
		}
		written[property] = value
	}
	return written, nil
}

// blockWithoutOutside is a block with what it may not have go outside written
// another way, with the words of the line it becomes — a link where its address
// may be one's —, false for one that can't be: a button.
func blockWithoutOutside(block graphBlock, needs []appOutsideNeed, kept appKept) (graphBlock, *graphTextSpan, bool, error) {
	content := map[string]any{}
	if err := json.Unmarshal(block.Content, &content); err != nil {
		return block, nil, false, nil
	}
	if slices.ContainsFunc(needs, func(need appOutsideNeed) bool { return need.sends != "" && slices.Contains(kept.needs, need) }) {
		return block, nil, false, nil
	}
	line := (*graphTextSpan)(nil)
	file, _ := content["fileId"].(string)
	address, _ := content["url"].(string)
	shown := shownAddress(block.Type, address)
	switch {
	case file != "" && kept.has([]appOutsideNeed{{file: file}}):
		block.Type, content = graphBlockTypeFile, map[string]any{"fileId": file}
	case shownBlockTypes[block.Type] && shown != "" && kept.has([]appOutsideNeed{{address: shown}}):
		line = &graphTextSpan{Text: address}
		for _, part := range []string{"title", "name"} {
			if said, _ := content[part].(string); said != "" {
				line.Text = said
				break
			}
		}
		if plainAddress(shown) {
			line.Link = shown
		}
		block.Type, content = graphBlockTypeParagraph, map[string]any{}
	default:
		// A bookmark's own icon and picture, a callout's: the rest of the block as it is.
		without, _ := partWithout(content, kept).(map[string]any)
		content = without
	}
	raw, err := json.Marshal(content)
	block.Content = raw
	if still, stillErr := needsOf(block); err == nil && (stillErr != nil || kept.has(still)) {
		return block, nil, false, stillErr
	}
	return block, line, true, err
}

// partWithout is a part of what is written without the addresses kept in: a
// thing of a list that names one goes, and of anything else the field alone.
func partWithout(value any, kept appKept) any {
	switch value := value.(type) {
	case []any:
		left := []any{}
		for _, each := range value {
			needs := []appOutsideNeed{}
			if needsOutside(&needs, "", each); kept.has(needs) {
				if named, thing := each.(map[string]any); !thing || named["text"] == nil {
					continue
				}
			}
			left = append(left, partWithout(each, kept))
		}
		return left
	case map[string]any:
		left := map[string]any{}
		for part, each := range value {
			needs := []appOutsideNeed{}
			if kind, _ := value["type"].(string); part == "value" && wordValueTypes[kind] {
				// Words, or a link, whatever address they name.
				left[part] = each
				continue
			}
			if _, plain := each.(string); plain {
				if needsOutside(&needs, part, each); kept.has(needs) {
					continue
				}
			}
			left[part] = partWithout(each, kept)
		}
		return left
	}
	return value
}

// leftOutHeader is the answer's header that tells an app what of its change was
// written another way, and why (internal/platform/calls.go,
// nativeOperationAppAnswer).
const leftOutHeader = "Leafen-Left-Out"

type leftOutSaid struct {
	Address string `json:"address,omitempty"`
	File    string `json:"file,omitempty"`
	Now     string `json:"now"`
	Why     string `json:"why"`
}

// leftOutAnswerKey keeps, in an app's call, the headers of its answer.
type leftOutAnswerKey struct{}

// sayLeftOut has the call's answer name what was kept in, and what stands now:
// a link to it, its words alone, the file to open, or what the page had.
func (hold *appHold) sayLeftOut() {
	answer, _ := hold.ctx.Value(leftOutAnswerKey{}).(http.Header)
	if answer == nil || len(hold.kept.needs) == 0 {
		return
	}
	said := []leftOutSaid{}
	for index, need := range hold.kept.needs {
		one := leftOutSaid{Address: need.address, File: need.file, Now: "link", Why: hold.kept.why[index]}
		switch {
		case slices.Contains(hold.asItWas, need):
			one.Now = "as it was"
		case need.file != "":
			one.Now = "file"
		case !plainAddress(need.address):
			one.Now = "words"
		}
		said = append(said, one)
	}
	addLeftOut(answer, said)
}

// addLeftOut says these in an answer beside those it says already: a request
// of several changes answers for all of them.
func addLeftOut(answer http.Header, more []leftOutSaid) {
	said := []leftOutSaid{}
	if before := leftOutOf(answer); before != nil {
		// dropped read: what this server wrote in the answer just before
		_ = json.Unmarshal(before, &said)
	}
	for _, one := range more {
		if !slices.Contains(said, one) && len(said) < 20 {
			said = append(said, one)
		}
	}
	// A header is of plain letters: any other as its escape.
	raw, _ := json.Marshal(said)
	answer.Set(leftOutHeader, strconv.QuoteToASCII(string(raw)))
}

// carryLeftOut has an answer say what the answer to a part of it said.
func carryLeftOut(answer, part http.Header) {
	said := []leftOutSaid{}
	if of := leftOutOf(part); of != nil && json.Unmarshal(of, &said) == nil {
		addLeftOut(answer, said)
	}
}

// leftOutOf is what that header says, nil for an answer without it.
func leftOutOf(header http.Header) json.RawMessage {
	said, err := strconv.Unquote(header.Get(leftOutHeader))
	if err != nil || !json.Valid([]byte(said)) {
		return nil
	}
	return json.RawMessage(said)
}

// holdAppCall is the context of an app's call: where its answer says what was
// left out, and whether the call only brings what is stored.
func holdAppCall(ctx context.Context, answer http.Header, path string) context.Context {
	ctx = context.WithValue(ctx, leftOutAnswerKey{}, answer)
	if appBringsPaths.MatchString(path) {
		ctx = bringingStored(ctx)
	}
	return ctx
}
