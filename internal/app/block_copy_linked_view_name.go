package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// nameBlockCopyLinkedView names a linked view copied by itself as a copy, by
// its own name numbered, "Name (1)", as a database copied by itself is
// (nameBlockCopyDatabase) — its source, which the copy shows and does not
// copy, keeping its name, as Notion's linked view does (seen 2026-12-08 in
// Chrome, two tabs at different times: duplicated from its sidebar row and
// from its block's menu). One without a name of its own stays without one,
// going by its source's, as an untitled page's copy stays untitled; one
// carried by a copy of other blocks, or made into a template's page
// (KeepName), keeps its name.
func nameBlockCopyLinkedView(app core.App, job storedBlockMoveJob, sourceBlockID, blockType string, content map[string]any) error {
	if sourceBlockID != job.RootBlockID || blockType != graphBlockTypeInlineDatabase || content["linkedDatabaseSource"] != true {
		return nil
	}
	title, _ := content["linkedTitle"].(string)
	if title == "" {
		return nil
	}
	if placement, err := loadBlockMovePlacement(app, job.ID); err != nil || placement.KeepName {
		return err
	}
	spans := []graphTextSpan{}
	if raw, formatted := content["linkedTitleSpans"]; formatted {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(encoded, &spans); err != nil {
			return err
		}
	}
	named, namedSpans := duplicateCopyName(title, spans)
	content["linkedTitle"] = named
	delete(content, "linkedTitleSpans")
	if len(namedSpans) == 0 {
		return nil
	}
	encoded, err := json.Marshal(namedSpans)
	if err != nil {
		return err
	}
	written := []any{}
	if err := json.Unmarshal(encoded, &written); err != nil {
		return err
	}
	content["linkedTitleSpans"] = written
	return nil
}
