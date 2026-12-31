package app

// workspaceImportArchiveChunkKind names the one kind of item a staged
// archive chunk holds, as its turn's failures name it: every item of a chunk
// is of the same kind, and a chunk of operations holds none of the others.
// A chunk that mixes them is refused.
func workspaceImportArchiveChunkKind(chunk workspaceImportStagedChunk) (string, error) {
	kinds := []struct {
		name string
		of   func(workspaceImportStagedItem) bool
	}{
		{"pages", func(item workspaceImportStagedItem) bool { return item.Page != nil }},
		{"comments", func(item workspaceImportStagedItem) bool { return item.Comment != nil }},
		{"templates", func(item workspaceImportStagedItem) bool { return item.Template != nil }},
		{"block-trash", func(item workspaceImportStagedItem) bool { return item.BlockTrash != nil }},
		{"emojis", func(item workspaceImportStagedItem) bool { return item.CustomEmoji != nil }},
		{"row-page-blocks", func(item workspaceImportStagedItem) bool { return item.RowPageBlock != nil }},
		{"row-block-trash", func(item workspaceImportStagedItem) bool { return item.RowBlockTrash != nil }},
		{"automations", func(item workspaceImportStagedItem) bool { return item.Automation != nil }},
		{"teamspaces", func(item workspaceImportStagedItem) bool { return item.Teamspace != nil }},
		{"held", func(item workspaceImportStagedItem) bool { return item.Held != nil }},
	}
	name := "operations"
	for _, kind := range kinds {
		if len(chunk.Items) > 0 && kind.of(chunk.Items[0]) {
			name = kind.name
		}
	}
	for _, item := range chunk.Items {
		held := 0
		for _, kind := range kinds {
			if kind.of(item) {
				held++
				if kind.name != name {
					return "", workspaceImportStateError()
				}
			}
		}
		if held > 1 || held == 0 && name != "operations" {
			return "", workspaceImportStateError()
		}
	}
	return name, nil
}
