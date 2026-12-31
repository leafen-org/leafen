package app

import (
	"encoding/json"
	"fmt"

	"github.com/reearth/ygo/crdt"
)

var errGraphBlockContentConflict = graphConflictError(errorCodeGraphRevisionConflict, "The block changed elsewhere. Try again.")

// graphBlockContentWasMerged tells whether a block is kept otherwise than its
// writer holds it, who then reads the page again: by its values, whatever
// order its fields were sent in.
func graphBlockContentWasMerged(requested, resolved []graphOperation) bool {
	for index, operation := range requested {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil || len(operation.Block.BaseContent) == 0 {
			continue
		}
		sent, kept := map[string]any{}, map[string]any{}
		if json.Unmarshal(operation.Block.Content, &sent) != nil || json.Unmarshal(resolved[index].Block.Content, &kept) != nil ||
			!graphViewValuesEqual(sent, graphBlockContentAsKept(operation.Block.Type, kept)) {
			return true
		}
	}
	return false
}

// graphBlockContentAsKept is a block's content with its fields as the page
// keeps them once written: a file's, a picture's or a PDF's leaves out those
// that hold nothing — an emptied caption, a full width switched off — and
// takes its name as files' names are kept. Compared as it was sent, a
// writer's own emptied caption, kept as none, looked changed by someone else,
// and the Undo putting its words back was refused. What holds something is
// never left out here, whatever the block keeps of it, and content that
// doesn't read as its block's stays as it is.
func graphBlockContentAsKept(blockType string, content map[string]any) map[string]any {
	raw, err := json.Marshal(content)
	if err != nil {
		return content
	}
	block := graphBlock{Type: blockType, Content: raw}
	if graphBlockCarriesManagedFileReference(&block) {
		requested, err := parseGraphFileBlockContentOf(raw, true)
		if err != nil {
			return content
		}
		if block.Content, err = json.Marshal(graphFileContentAsKept(blockType, requested, requested)); err != nil {
			return content
		}
	} else if normalizeGraphBlockTypedContent(&block) != nil {
		return content
	}
	shaped, kept := map[string]any{}, map[string]any{}
	if json.Unmarshal(block.Content, &shaped) != nil {
		return content
	}
	for key, sent := range content {
		if value, stays := shaped[key]; stays {
			kept[key] = value
		} else if !graphValueHoldsNothing(sent) {
			kept[key] = sent
		}
	}
	return kept
}

// graphValueHoldsNothing is whether a field's value says no more than the
// field left out does, where its block leaves such a field out.
func graphValueHoldsNothing(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return typed == ""
	case bool:
		return !typed
	case float64:
		return typed == 0
	case []any:
		return len(typed) == 0
	}
	return false
}

// The optional base is a writer's observation, never another stored authority.
// Resolve it inside the authorized native transaction, before validating and
// publishing the resulting canonical block. Legacy snapshot upserts stay intact.
func resolveGraphBlockContentUpdates(doc *crdt.Doc, operations []graphOperation) ([]graphOperation, error) {
	var metadata map[string]structuralBlockMetadata
	var resolved []graphOperation
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil || len(operation.Block.BaseContent) == 0 {
			continue
		}
		if metadata == nil {
			var err error
			metadata, err = structuralMetadata(doc)
			if err != nil {
				return nil, err
			}
		}
		block := *operation.Block
		current, exists := metadata[block.ID]
		if !exists {
			return nil, errGraphBlockContentConflict
		}
		if current.Type != block.Type {
			return nil, graphConflictTold(errorCodeGraphRevisionConflict, "The block changed elsewhere. Try again.",
				"operations[%d].block is a %s, and sent as a %s: baseContent changes a block that keeps its type; change the type in a change without it", index, current.Type, block.Type)
		}
		base, next := map[string]any{}, map[string]any{}
		if json.Unmarshal(block.BaseContent, &base) != nil || json.Unmarshal(block.Content, &next) != nil {
			return nil, graphContentRefused("Check the block content.", "block.content and block.baseContent are each a JSON object")
		}
		merged, err := mergeGraphBlockContentAsKept(graphBlockContentAsKept(block.Type, base), next,
			graphBlockContentAsKept(block.Type, next), graphBlockContentAsRead(block.Type, current.Content, base))
		if err != nil {
			return nil, graphRefusalAt(err, fmt.Sprintf("operations[%d].block.baseContent.", index))
		}
		block.Content, err = json.Marshal(merged)
		if err != nil {
			return nil, err
		}
		block.BaseContent = nil
		if err := normalizeGraphBlock(&block); err != nil {
			return nil, err
		}
		if resolved == nil {
			resolved = append([]graphOperation(nil), operations...)
		}
		resolved[index].Block = &block
	}
	if resolved == nil {
		return operations, nil
	}
	return resolved, nil
}

func mergeGraphBlockContent(base, next, current map[string]any) (map[string]any, error) {
	return mergeGraphBlockContentAsKept(base, next, next, current)
}

// mergeGraphBlockContentAsKept puts what a writer changed between base and
// next on the block as it stands, base and nextKept in the shape it is kept in
// (graphBlockContentAsKept) and next as it was sent.
func mergeGraphBlockContentAsKept(base, next, nextKept, current map[string]any) (map[string]any, error) {
	merged := map[string]any{}
	for key, value := range current {
		merged[key] = value
	}
	keys := map[string]struct{}{}
	for _, side := range []map[string]any{base, next} {
		for key := range side {
			keys[key] = struct{}{}
		}
	}
	// What a database held is the server's own to say (database_source_history.go).
	delete(keys, databaseSourceHistoryField)
	for key := range keys {
		before, wanted, stored := graphViewMergeValue(base, key), graphViewMergeValue(next, key), graphViewMergeValue(current, key)
		wantedKept := graphViewMergeValue(nextKept, key)
		if graphViewValuesEqual(before, wantedKept) {
			continue
		}
		value := wanted
		if !graphViewValuesEqual(stored, before) && !graphViewValuesEqual(stored, wantedKept) {
			var err error
			switch key {
			case "cells":
				value, err = mergeGraphBlockCells(before, wanted, stored)
			case "caption":
				value, err = mergeGraphBlockRichValue(before, wanted, stored)
			default:
				err = errGraphBlockContentConflict
			}
			if err != nil {
				_, unread := before.(graphViewMergeMissing)
				return nil, graphFieldChangedElsewhere(key, unread)
			}
		}
		if _, missing := value.(graphViewMergeMissing); missing {
			delete(merged, key)
		} else {
			merged[key] = value
		}
	}
	return merged, nil
}

// graphFieldChangedElsewhere is a block's field another change took, or one
// its writer changes without saying what they read of it, named: told only
// that the block changed, a writer that left the field out of baseContent read
// the block again, found it the same, and was refused again.
func graphFieldChangedElsewhere(key string, unread bool) error {
	if unread {
		return graphConflictTold(errorCodeGraphRevisionConflict, "The block changed elsewhere. Try again.",
			"%s is left out, and the block has a value for it, which content.%s changes: give the content as you read it", key, key)
	}
	return graphConflictTold(errorCodeGraphRevisionConflict, "The block changed elsewhere. Try again.",
		"%s isn't what the block holds, where content.%s changes it: read the block again", key, key)
}

// mergeGraphBlockCells puts the cells a writer changed on the row as it
// stands, where columns the writer hasn't heard of came, went or moved since
// (graphBlockCellPlaces): a cell they typed goes to its own column.
func mergeGraphBlockCells(base, next, current any) (any, error) {
	b, bok := base.([]any)
	n, nok := next.([]any)
	c, cok := current.([]any)
	if len(b) != len(n) {
		// The writer's own column came or went while cells were typed in
		// elsewhere: those go in the row as the writer left it.
		n, c = c, n
	}
	if !bok || !nok || !cok || len(b) != len(n) {
		return nil, errGraphBlockContentConflict
	}
	places, result := graphBlockCellPlaces(b, c), append([]any(nil), c...)
	for index := range b {
		if graphViewValuesEqual(b[index], n[index]) {
			continue
		}
		at, known := places(index)
		if !known {
			return nil, errGraphBlockContentConflict
		}
		if graphViewValuesEqual(c[at], b[index]) || graphViewValuesEqual(c[at], n[index]) {
			result[at] = n[index]
		} else {
			var err error
			result[at], err = mergeGraphBlockRichValue(b[index], n[index], c[at])
			if err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func mergeGraphBlockRichValue(base, next, current any) (any, error) {
	// An absent caption is the empty editable field. Concurrent first input
	// has two deltas from empty, while deletion of a peer-edited caption still
	// conflicts (the wanted/current missing value is never treated as empty).
	if _, missing := base.(graphViewMergeMissing); missing {
		base = []any{}
	}
	spans := make([][]graphTextSpan, 3)
	for index, value := range []any{base, next, current} {
		encoded, err := json.Marshal(value)
		if err != nil || json.Unmarshal(encoded, &spans[index]) != nil || spans[index] == nil {
			return nil, errGraphBlockContentConflict
		}
	}
	merged, err := mergeGraphRichText(spans[0], spans[1], spans[2])
	if err != nil {
		return nil, err
	}
	// Return the same JSON value representation as the native metadata map.
	encoded, err := json.Marshal(merged)
	var value any
	if err != nil || json.Unmarshal(encoded, &value) != nil {
		return nil, errGraphBlockContentConflict
	}
	return value, nil
}
