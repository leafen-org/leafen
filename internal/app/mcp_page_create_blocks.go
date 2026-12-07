package app

import "encoding/json"

// markdownPageBlocks turns the blocks a Markdown plan makes into a page's
// first body.
func markdownPageBlocks(operations []graphOperation, textUpdates []graphTextUpdate) ([]newRowPageBlock, error) {
	spans := make(map[string][]graphTextSpan, len(textUpdates))
	for _, update := range textUpdates {
		spans[update.BlockID] = update.Spans
	}
	blocks := []newRowPageBlock{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		content := map[string]any{}
		if len(operation.Block.Content) > 0 {
			if err := json.Unmarshal(operation.Block.Content, &content); err != nil {
				return nil, err
			}
		}
		parentID := ""
		if operation.Block.ParentID != nil {
			parentID = *operation.Block.ParentID
		}
		blocks = append(blocks, newRowPageBlock{
			ID: operation.Block.ID, ParentID: parentID, Position: operation.Block.Position,
			Type: operation.Block.Type, Content: content, Spans: spans[operation.Block.ID],
		})
	}
	return blocks, nil
}
