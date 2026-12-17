package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/drive/v3"
)

// templateTools are the drive's tools on the organization's template
// gallery: the files its people start new ones from.
func templateTools() []agenttools.Tool {
	template := func(arguments json.RawMessage) (string, error) {
		id, err := fileID(arguments)
		return v3.Root + "templates/" + url.PathEscape(id), err
	}
	return []agenttools.Tool{
		{
			Name: "drive-list-templates", Title: "List the organization's templates", Reads: true,
			Description: "Lists the organization's template gallery in Leafen Drive: the files its people start new Word, Excel, " +
				"PowerPoint and Hangul files from, with the gallery's categories and whether the person may submit one. To start a " +
				"file from one, copy it with drive-copy-file. One whose status is PENDING waits for an administrator.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				fields := "enabled,submission,canSubmit,canManage,categories,templates(fileId,categoryId,status,submittedTime,submitter,capabilities,file(" + toolFileFields + "))"
				return toolRequest(ctx, http.MethodGet, v3.Root+"templates", url.Values{"fields": {fields}}, nil, "")
			},
		},
		{
			Name: "drive-submit-template", Title: "Submit a template", RouteAsks: true,
			Description: "Puts a file in the organization's template gallery in Leafen Drive, or, with copy true, a copy of it kept in the " +
				"person's My Drive. Everyone in the organization can open the file from then on. Where the organization has an " +
				"administrator look at templates first, it waits as PENDING.",
			Input: schema(map[string]any{
				"fileId":     text("The file's id."),
				"categoryId": text("The category's id (drive-list-templates), or none."),
				"copy":       boolean("Submit a copy instead of the file itself."),
			}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID, CategoryID string
					Copy               bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" {
					return nil, errors.New("give fileId, the file's id")
				}
				body := map[string]any{"fileId": in.FileID, "copy": in.Copy}
				if in.CategoryID != "" {
					body["categoryId"] = in.CategoryID
				}
				return toolRequest(ctx, http.MethodPost, v3.Root+"templates", url.Values{}, body, "")
			},
		},
		{
			Name: "drive-update-template", Title: "Move, approve or decline a template", RouteAsks: true,
			Description: "Moves a template of the organization's gallery in Leafen Drive to another category (categoryId, \"\" for none), or, " +
				"for an administrator, approves one that waits or declines it (status APPROVED or DECLINED); whoever submitted it is told.",
			Input: schema(map[string]any{
				"fileId":     text("The template's file id (drive-list-templates)."),
				"categoryId": text("The category's id, or \"\" for none."),
				"status":     text("APPROVED or DECLINED, an administrator's to give."),
			}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				path, err := template(arguments)
				if err != nil {
					return nil, err
				}
				var in struct {
					CategoryID *string
					Status     string
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				body := map[string]any{}
				if in.CategoryID != nil {
					body["categoryId"] = *in.CategoryID
				}
				if in.Status != "" {
					body["status"] = in.Status
				}
				if len(body) == 0 {
					return nil, errors.New("give what to change: categoryId or status")
				}
				return toolRequest(ctx, http.MethodPatch, path, url.Values{}, body, "")
			},
		},
		{
			Name: "drive-remove-template", Title: "Take a template out of the gallery", RouteAsks: true,
			Description: "Takes a template out of the organization's gallery in Leafen Drive. Its file stays where it is, shared as it was.",
			Input:       schema(map[string]any{"fileId": text("The template's file id (drive-list-templates).")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				path, err := template(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, http.MethodDelete, path, url.Values{}, nil, "")
			},
		},
	}
}

// templateCategoryTools keep the gallery's categories, an administrator's work.
func templateCategoryTools() []agenttools.Tool {
	root := v3.Root + "templateCategories"
	read := func(arguments json.RawMessage) (in struct{ CategoryID, Name, MoveTo string }, err error) {
		return in, decode(arguments, &in)
	}
	return []agenttools.Tool{
		{
			Name: "drive-admin-add-category", Title: "Add a template category",
			Description: "Adds a category to the organization's template gallery in Leafen Drive, for the server's administrator. " +
				"drive-list-templates lists those there are.",
			Input: schema(map[string]any{"name": text("The category's name.")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				in, err := read(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, http.MethodPost, root, url.Values{}, map[string]any{"name": in.Name}, "")
			},
		},
		{
			Name: "drive-admin-rename-category", Title: "Rename a template category",
			Description: "Renames a category of the organization's template gallery in Leafen Drive, for the server's administrator.",
			Input:       schema(map[string]any{"categoryId": text("The category's id (drive-list-templates)."), "name": text("Its new name.")}, "categoryId", "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				in, err := read(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, http.MethodPatch, root+"/"+url.PathEscape(in.CategoryID), url.Values{}, map[string]any{"name": in.Name}, "")
			},
		},
		{
			Name: "drive-admin-delete-category", Title: "Take away a template category",
			Description: "Takes a category away from the organization's template gallery in Leafen Drive, for the server's administrator. Its " +
				"templates go to the category moveTo names, or stay with none; none is taken out of the gallery.",
			Input: schema(map[string]any{"categoryId": text("The category's id (drive-list-templates)."), "moveTo": text("The category its templates go to.")}, "categoryId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				in, err := read(arguments)
				if err != nil {
					return nil, err
				}
				query := url.Values{}
				set(query, "moveTo", in.MoveTo)
				return toolRequest(ctx, http.MethodDelete, root+"/"+url.PathEscape(in.CategoryID), query, nil, "")
			},
		},
	}
}
