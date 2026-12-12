package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// workspaceWriteFactsKey is a workspace's owner and organization, which no
// content change alters, as a change keeps them for its length
// (write_lookup_memo.go): a paste into a thousand rows read the workspace
// twice for each row, for its pages' histories and their activity lines.
type workspaceWriteFactsKey struct{ workspaceID string }

type workspaceWriteFacts struct{ owner, organization string }

func workspaceWriteFactsOf(app core.App, workspaceID string) (workspaceWriteFacts, error) {
	return writeLookup(app, workspaceWriteFactsKey{workspaceID}, func() (workspaceWriteFacts, error) {
		workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
		if err != nil {
			return workspaceWriteFacts{}, err
		}
		return workspaceWriteFacts{owner: workspace.GetString("owner"), organization: workspace.GetString("organization")}, nil
	})
}
