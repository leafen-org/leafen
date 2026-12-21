package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// outsideEditorTools keep the WOPI editors an administrator adds beside
// Leafen's own.
func outsideEditorTools() []agenttools.Tool {
	given := map[string]any{
		"name":          text("What people see it called under Open with."),
		"address":       text("Its server's address, such as https://office.example.com; its /hosting/discovery is asked what it opens."),
		"serverAddress": text("This server's address as the editor's server reaches it, only where that isn't the address people use; \"\" for none."),
		"kinds":         map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": []string{"document", "spreadsheets", "presentation", "hwp"}}, "description": "The kinds of files it is given."},
	}
	type input struct {
		EditorID                     string
		Name, Address, ServerAddress *string
		Kinds                        *[]string
	}
	body := func(in input) inOrder {
		return inOrder{outsideEditorChangeWire{Name: in.Name, Address: in.Address, ServerAddress: in.ServerAddress, Kinds: in.Kinds}}
	}
	with := func(more map[string]any) map[string]any {
		for name, about := range given {
			more[name] = about
		}
		return more
	}
	return []agenttools.Tool{
		{
			Name: "drive-admin-list-outside-editors", Title: "List the outside editors", Reads: true,
			Description: "Lists the editors outside Leafen added to the drive's Open with — WOPI editors a company runs, such as Collabora " +
				"Online — each with its server's address, whether it answers and the file endings it opens.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, outsideEditorsListHTTPMethod, outsideEditorsListPath, url.Values{"check": {"true"}}, nil, "")
			},
		},
		{
			Name: "drive-admin-add-outside-editor", Title: "Add an outside editor", RouteAsks: true,
			Description: "Adds a WOPI editor the organization runs to the drive's Open with, for the server's administrator. Its server is " +
				"given the files people open in it, as each of them may open them; Leafen's own editors stay the ones files open in.",
			Input: schema(with(map[string]any{}), "name", "address", "kinds"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in input
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				return toolRequest(ctx, outsideEditorsCreateHTTPMethod, outsideEditorsCreatePath, url.Values{}, body(in), "")
			},
		},
		{
			Name: "drive-admin-update-outside-editor", Title: "Change an outside editor", RouteAsks: true,
			Description: "Changes what an outside editor of the drive is called, where its server is or the kinds of files it is given, for the server's administrator.",
			Input:       schema(with(map[string]any{"editorId": text("The editor's id (drive-admin-list-outside-editors).")}), "editorId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in input
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.EditorID == "" {
					return nil, errors.New("give editorId, the editor's id from drive-admin-list-outside-editors")
				}
				return toolRequest(ctx, outsideEditorsUpdateHTTPMethod, routed(outsideEditorsUpdatePath, in.EditorID), url.Values{}, body(in), "")
			},
		},
		{
			Name: "drive-admin-delete-outside-editor", Title: "Take away an outside editor",
			Description: "Takes an outside editor out of the drive's Open with, for the server's administrator. Files it saved stay as they are.",
			Input:       schema(map[string]any{"editorId": text("The editor's id (drive-admin-list-outside-editors).")}, "editorId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in input
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.EditorID == "" {
					return nil, errors.New("give editorId, the editor's id from drive-admin-list-outside-editors")
				}
				return toolRequest(ctx, outsideEditorsDeleteHTTPMethod, routed(outsideEditorsDeletePath, in.EditorID), url.Values{}, nil, "")
			},
		},
	}
}
