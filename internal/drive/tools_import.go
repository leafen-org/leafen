package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// importTools are the tools an agent moves a person's files in from another
// drive with, following drive-import-guide. The files never pass through a
// call: the agent's computer sends them to the import's own address, which
// drive-import-start answers. Sharing the items again as they were waits
// for the person's yes (tools.go).
func importTools() []agenttools.Tool {
	one := map[string]any{"importId": text("The import's id.")}
	// onImport asks at a route of one import, the contract's, by its id.
	onImport := func(method, path string) func(context.Context, json.RawMessage) (*http.Request, error) {
		return func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
			id, err := importID(arguments)
			if err != nil {
				return nil, err
			}
			return toolRequest(ctx, method, routed(path, id), nil, nil, "")
		}
	}
	return []agenttools.Tool{
		{
			Name: "drive-import-guide", Title: "Read how to move files in from another drive", Reads: true,
			Description: "How to move a person's files into Leafen Drive from Google Drive, Dropbox, OneDrive or SharePoint, step by " +
				"step: read it first, whatever they called the move. The files go from their computer to the drive by a command, " +
				"never through the conversation.",
			Input: schema(map[string]any{"source": importSource}, "source"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Source string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				return toolRequest(ctx, importsGuideHTTPMethod, importsGuidePath, url.Values{"source": {in.Source}}, nil, "")
			},
		},
		{
			Name: "drive-import-start", Title: "Start an import",
			Description: "Starts bringing files in from another drive, into a folder of their own in parentId (My Drive by default), or on " +
				"into the folder an earlier import from the source made there, where only what changed comes; newFolder true keeps " +
				"another account's files apart. Give archives, the name and size in bytes of each ZIP the source exported, or list " +
				"true to send a list and then files one by one. Answers the import, door, the address that takes them, and " +
				"doorLogin, the line a command logs in to it with from a file, as drive-import-guide says.",
			Input: schema(map[string]any{
				"source":    importSource,
				"parentId":  text("The folder to bring them into; My Drive by default."),
				"folderId":  text("An earlier import's own folder, to go on in it."),
				"newFolder": boolean("Make a new folder though an earlier import from the source made one there."),
				"list":      boolean("Send a list of what there is, then the files it needs."),
				"archives": map[string]any{"type": "array", "description": "The ZIPs to send, each by its file name and size in bytes.",
					"items": map[string]any{"type": "object", "properties": map[string]any{"name": text("The ZIP's file name."),
						"size": number("Its size in bytes."), "fileId": text("Instead of both: a ZIP already in the drive.")}}},
			}, "source"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in importCreateWire
				if err := decodeRecord(arguments, &in); err != nil {
					return nil, err
				}
				in.Door = true
				return toolRequest(ctx, importsCreateHTTPMethod, importsCreatePath, nil, inOrder{in}, "")
			},
		},
		{
			Name: "drive-import-status", Title: "Follow an import", Reads: true,
			Description: "How far an import is: its state, the files looked at of all there are, what came, changed, stayed or was left out, " +
				"and, for one by list, its plan. Without importId, the person's imports, newest first.",
			Input: schema(one),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ ImportID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.ImportID != "" {
					return toolRequest(ctx, importsGetHTTPMethod, routed(importsGetPath, in.ImportID), nil, nil, "")
				}
				return toolRequest(ctx, importsListHTTPMethod, importsListPath, nil, nil, "")
			},
		},
		{
			Name: "drive-import-list-left", Title: "List what an import left out", Reads: true,
			Description: "Every file an import didn't bring, with why; count is how many files a line stands for.",
			Input:       schema(map[string]any{"importId": one["importId"], "pageToken": text("The nextPageToken of the answer before.")}, "importId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ ImportID, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.ImportID == "" {
					return nil, errors.New("give importId, the import's id")
				}
				query := url.Values{}
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, importsFailuresHTTPMethod, routed(importsFailuresPath, in.ImportID), query, nil, "")
			},
		},
		{
			Name: "drive-import-finish", Title: "End an import by list",
			Description: "Ends an import whose files were sent by a list: call it once no file is needed any more, or the rest can't come. " +
				"The drive then writes the items' times, owners and empty folders, and names what never came. One of ZIPs ends by itself.",
			Input: schema(one, "importId"), Request: onImport(importsFinishHTTPMethod, importsFinishPath),
		},
		{
			Name: "drive-import-check", Title: "Check an import against its source", Reads: true,
			Description: "Compares what an import brought with what its source listed, by size and hash, and says what was changed or deleted " +
				"here since. A ZIP's files were checked as they were unpacked.",
			Input: schema(one, "importId"), Request: onImport(importsCheckHTTPMethod, importsCheckPath),
		},
		{
			Name: "drive-import-stop", Title: "Stop an import",
			Description: "Stops an import where it is; what came stays, and drive-import-resume goes on.",
			Input:       schema(one, "importId"), Request: onImport(importsStopHTTPMethod, importsStopPath),
		},
		{
			Name: "drive-import-resume", Title: "Go on with a stopped import",
			Description: "Goes on with an import that was stopped, or that stopped itself (its reason says why), from where it was.",
			Input:       schema(one, "importId"), Request: onImport(importsResumeHTTPMethod, importsResumePath),
		},
		{
			Name: "drive-import-new-door", Title: "Get an import a new address",
			Description: "Gives an import that goes on a new doorLogin for its door, when the one it had is lost; that one no longer works.",
			Input:       schema(one, "importId"), Request: onImport(importsDoorHTTPMethod, importsDoorPath),
		},
		{
			Name: "drive-import-list-shares", Title: "List whom imported items were shared with", Reads: true,
			Description: "Whom an import's items were shared with at their source, with how many items and in what roles, and the member of " +
				"the organization here who has the same address (match; with proven false they only gave it, so ask the person whether it is them). Nothing is shared by an import itself.",
			Input: schema(one, "importId"), Request: onImport(importsSharesHTTPMethod, importsSharesPath),
		},
		{
			Name: "drive-import-share", Title: "Share imported items as they were", RouteAsks: true,
			Description: "Shares an import's items again with those they were shared with at the source: people, each by the address there " +
				"(source) and whom it is here (here: an address, or the permissionId of a match). links shares again by link what was, organization with the organization what " +
				"was shared with a domain. No one is notified. drive-import-status follows it.",
			Input: schema(map[string]any{
				"importId": one["importId"],
				"people": map[string]any{"type": "array", "description": "Whom to share with.", "items": map[string]any{"type": "object",
					"properties": map[string]any{"source": text("Their address at the source."), "here": text("Their address here, or their permissionId.")},
					"required":   []string{"source", "here"}}},
				"links":        boolean("Share again by link what was shared with anyone who has the link."),
				"organization": boolean("Share with the organization what was shared with a whole domain."),
			}, "importId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					ImportID            string
					People              []struct{ Source, Here string }
					Links, Organization bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.ImportID == "" {
					return nil, errors.New("give importId, the import's id")
				}
				people := map[string]string{}
				for _, each := range in.People {
					people[each.Source] = each.Here
				}
				return toolRequest(ctx, importsShareHTTPMethod, routed(importsSharePath, in.ImportID), nil,
					inOrder{importSharesWantedWire{People: people, Links: in.Links, Organization: in.Organization}}, "")
			},
		},
	}
}

var importSource = map[string]any{"type": "string", "enum": []string{"googleDrive", "dropbox", "oneDrive", "sharePoint"},
	"description": "The drive the files are in now."}

func importID(arguments json.RawMessage) (string, error) {
	var in struct{ ImportID string }
	if err := decode(arguments, &in); err != nil {
		return "", err
	}
	if in.ImportID == "" {
		return "", errors.New("give importId, the import's id")
	}
	return in.ImportID, nil
}
