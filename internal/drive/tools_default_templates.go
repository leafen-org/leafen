package drive

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// defaultTemplateTools keep the organization's default templates, an
// administrator's work; which unit or group has one is a setting
// (drive-admin-set-setting).
func defaultTemplateTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-admin-list-default-templates", Title: "List the default templates", Reads: true,
			Description: "Lists the organization's default templates in Leafen Drive, for the server's administrator: PowerPoint files whose " +
				"slides and look a new presentation shows beside it to use. Each has the copy people see (fileId), the file it was made of " +
				"(source), and whether that file changed since (changedSince). Which unit or group has one is the setting " +
				"settings/drive_and_docs.default_templates (drive-admin-list-settings), its field presentation the template's id.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, defaultTemplatesListHTTPMethod, defaultTemplatesListPath, url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-admin-add-default-template", Title: "Make a default template of a file", RouteAsks: true,
			Description: "Makes a default template of a PowerPoint file (.pptx) the administrator may change, in Leafen Drive: a copy of it is " +
				"kept in the organization's branding shared drive, where everyone in the organization can open it. Give the answer's id to a " +
				"unit or group with drive-admin-set-setting, type settings/drive_and_docs.default_templates, value {\"presentation\": id}; an " +
				"empty id takes theirs away.",
			Input: schema(map[string]any{"fileId": text("The PowerPoint file's id.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, defaultTemplatesPublishHTTPMethod, defaultTemplatesPublishPath, url.Values{}, inOrder{defaultTemplateSourceWire{FileID: id}}, "")
			},
		},
		{
			Name: "drive-admin-sync-default-template", Title: "Sync a default template with its file", RouteAsks: true,
			Description: "Gives the copy of a default template people see what the file it was made of is now, in Leafen Drive, for the " +
				"server's administrator.",
			Input: schema(map[string]any{"templateId": text("The default template's id (drive-admin-list-default-templates).")}, "templateId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ TemplateID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				return toolRequest(ctx, defaultTemplatesSyncHTTPMethod, routed(defaultTemplatesSyncPath, in.TemplateID), url.Values{}, nil, "")
			},
		},
	}
}
