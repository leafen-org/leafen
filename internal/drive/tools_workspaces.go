package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/agenttools"
)

// workspaceTools are the drive's tools on a person's own ground: workspaces
// (groups of files, as Google's), their drive settings and the storage
// their files take.
func workspaceTools() []agenttools.Tool {
	workspaceOf := func(arguments json.RawMessage) (string, error) {
		var in struct{ WorkspaceID string }
		if err := decode(arguments, &in); err != nil {
			return "", err
		}
		if in.WorkspaceID == "" {
			return "", errors.New("give workspaceId, the workspace's id")
		}
		return in.WorkspaceID, nil
	}
	return []agenttools.Tool{
		{
			Name: "drive-list-workspaces", Title: "List workspaces", Reads: true,
			Description: "Lists the person's workspaces in Leafen Drive — named groups of files they keep together — with their ids.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, workspacesListHTTPMethod, workspacesListPath, url.Values{"fields": {"*"}}, nil, "")
			},
		},
		{
			Name: "drive-create-workspace", Title: "Make a workspace",
			Description: "Makes a workspace in Leafen Drive, a named group of files; add files to it with drive-add-to-workspace.",
			Input:       schema(map[string]any{"name": text("The workspace's name.")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Name string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Name) == "" {
					return nil, errors.New("give the workspace a name")
				}
				return toolRequest(ctx, workspacesCreateHTTPMethod, workspacesCreatePath, url.Values{}, inOrder{workspaceChangeWire{Name: &in.Name}}, "")
			},
		},
		{
			Name: "drive-rename-workspace", Title: "Rename a workspace",
			Description: "Renames one of the person's workspaces in Leafen Drive.",
			Input:       schema(map[string]any{"workspaceId": text("The workspace's id."), "name": text("Its new name.")}, "workspaceId", "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				workspace, err := workspaceOf(arguments)
				if err != nil {
					return nil, err
				}
				var in struct{ Name string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				return toolRequest(ctx, workspacesUpdateHTTPMethod, routed(workspacesUpdatePath, workspace), url.Values{}, inOrder{workspaceChangeWire{Name: &in.Name}}, "")
			},
		},
		{
			Name: "drive-delete-workspace", Title: "Delete a workspace",
			Description: "Deletes one of the person's workspaces in Leafen Drive. Its files stay where they are: only the group goes.",
			Input:       schema(map[string]any{"workspaceId": text("The workspace's id.")}, "workspaceId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				workspace, err := workspaceOf(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, workspacesDeleteHTTPMethod, routed(workspacesDeletePath, workspace), url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-list-workspace-files", Title: "List a workspace's files", Reads: true,
			Description: "Lists the files in one of the person's workspaces in Leafen Drive.",
			Input:       schema(map[string]any{"workspaceId": text("The workspace's id.")}, "workspaceId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				workspace, err := workspaceOf(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, workspacesListFilesHTTPMethod, routed(workspacesListFilesPath, workspace), url.Values{"fields": {"*"}}, nil, "")
			},
		},
		{
			Name: "drive-add-to-workspace", Title: "Add a file to a workspace",
			Description: "Adds a file or folder the person can see to one of their workspaces in Leafen Drive.",
			Input:       schema(map[string]any{"workspaceId": text("The workspace's id."), "fileId": text("The file's or folder's id.")}, "workspaceId", "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				workspace, err := workspaceOf(arguments)
				if err != nil {
					return nil, err
				}
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, workspacesAddFileHTTPMethod, routed(workspacesAddFilePath, workspace), url.Values{}, inOrder{workspaceChangeWire{FileID: id}}, "")
			},
		},
		{
			Name: "drive-remove-from-workspace", Title: "Take a file out of a workspace",
			Description: "Takes a file or folder out of one of the person's workspaces in Leafen Drive; the file itself stays.",
			Input:       schema(map[string]any{"workspaceId": text("The workspace's id."), "fileId": text("The file's or folder's id.")}, "workspaceId", "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				workspace, err := workspaceOf(arguments)
				if err != nil {
					return nil, err
				}
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, workspacesRemoveFileHTTPMethod, routed(workspacesRemoveFilePath, workspace, id), url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-get-settings", Title: "Read the person's drive settings", Reads: true,
			Description: "Reads the person's settings in Leafen Drive: start page, appearance, density, how PDFs open, workspaces " +
				"shown, folders first, notices by browser and email, Hangul files and the rest.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, settingsGetHTTPMethod, settingsGetPath, url.Values{"fields": {"*"}}, nil, "")
			},
		},
		{
			Name: "drive-get-storage", Title: "Read how much storage the person uses", Reads: true,
			Description: "Reads how much storage the person's files take in Leafen Drive, in bytes (storageQuota: usage, and limit " +
				"where their organization sets one). Their largest files: drive-list-files with orderBy `quotaBytesUsed desc`.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, aboutGetHTTPMethod, aboutGetPath, url.Values{"fields": {"storageQuota,user"}}, nil, "")
			},
		},
		{
			Name: "drive-update-settings", Title: "Change the person's drive settings",
			Description: "Changes the person's settings in Leafen Drive; give only what changes, by the names drive-get-settings " +
				"answers with: startPage (home, my-drive), appearance (light, dark, system), density (comfortable, cozy, compact), " +
				"openPdfs (new-tab, preview), and true or false for showWorkspaces, hoverCards, sounds, sharingSuggestions, " +
				"foldersFirst, notifyBrowser, notifyEmail, notifyDigest (a mail of shared files not opened yet) and hangulFiles; " +
				"defaultApps, the whole list of the installed apps (`app:…` ids, drive-list-apps) a file of a kind they open opens in.",
			Input: json.RawMessage(`{"type":"object","properties":{` +
				`"startPage":{"type":"string","enum":["home","my-drive"]},"appearance":{"type":"string","enum":["light","dark","system"]},` +
				`"density":{"type":"string","enum":["comfortable","cozy","compact"]},"openPdfs":{"type":"string","enum":["new-tab","preview"]},` +
				`"showWorkspaces":{"type":"boolean"},"hoverCards":{"type":"boolean"},"sounds":{"type":"boolean"},` +
				`"sharingSuggestions":{"type":"boolean"},"foldersFirst":{"type":"boolean"},"notifyBrowser":{"type":"boolean"},` +
				`"notifyEmail":{"type":"boolean"},"notifyDigest":{"type":"boolean"},"hangulFiles":{"type":"boolean"},` +
				`"defaultApps":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				given := map[string]json.RawMessage{}
				var changes settingsChangeWire
				if err := decode(arguments, &given); err != nil {
					return nil, err
				}
				if len(given) == 0 {
					return nil, errors.New("give at least one setting to change")
				}
				if err := decodeRecord(arguments, &changes); err != nil {
					return nil, err
				}
				return toolRequest(ctx, settingsUpdateHTTPMethod, settingsUpdatePath, url.Values{"fields": {"*"}}, inOrder{changes}, "")
			},
		},
	}
}
