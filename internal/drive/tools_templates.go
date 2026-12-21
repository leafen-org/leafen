package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// templateTools are the drive's tools on the organization's template
// gallery: the files its people start new ones from.
func templateTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-templates", Title: "List the organization's templates", Reads: true,
			Description: "Lists the organization's template gallery in Leafen Drive: the files its people start new Word, Excel, " +
				"PowerPoint and Hangul files from, with the gallery's categories and whether the person may submit one. To start a " +
				"file from one, copy it with drive-copy-file. One whose status is PENDING waits for an administrator.",
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				fields := "enabled,submission,canSubmit,canManage,categories,templates(fileId,categoryId,status,submittedTime,submitter,capabilities,file(" + toolFileFields + "))"
				return toolRequest(ctx, templatesListHTTPMethod, templatesListPath, url.Values{"fields": {fields}}, nil, "")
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
				body := templateChangeWire{FileID: in.FileID, Copy: in.Copy}
				if in.CategoryID != "" {
					body.CategoryID = &in.CategoryID
				}
				return toolRequest(ctx, templatesSubmitHTTPMethod, templatesSubmitPath, url.Values{}, inOrder{body}, "")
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
				id, err := fileID(arguments)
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
				if in.CategoryID == nil && in.Status == "" {
					return nil, errors.New("give what to change: categoryId or status")
				}
				return toolRequest(ctx, templatesUpdateHTTPMethod, routed(templatesUpdatePath, id), url.Values{}, inOrder{templateChangeWire{CategoryID: in.CategoryID, Status: in.Status}}, "")
			},
		},
		{
			Name: "drive-remove-template", Title: "Take a template out of the gallery", RouteAsks: true,
			Description: "Takes a template out of the organization's gallery in Leafen Drive. Its file stays where it is, shared as it was.",
			Input:       schema(map[string]any{"fileId": text("The template's file id (drive-list-templates).")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, templatesRemoveHTTPMethod, routed(templatesRemovePath, id), url.Values{}, nil, "")
			},
		},
	}
}

// templateCategoryTools keep the gallery's categories, an administrator's work.
func templateCategoryTools() []agenttools.Tool {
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
				return toolRequest(ctx, templateCategoriesCreateHTTPMethod, templateCategoriesCreatePath, url.Values{}, inOrder{templateCategoryNameWire{Name: in.Name}}, "")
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
				return toolRequest(ctx, templateCategoriesRenameHTTPMethod, routed(templateCategoriesRenamePath, in.CategoryID), url.Values{},
					inOrder{templateCategoryNameWire{Name: in.Name}}, "")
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
				return toolRequest(ctx, templateCategoriesDeleteHTTPMethod, routed(templateCategoriesDeletePath, in.CategoryID), query, nil, "")
			},
		},
	}
}
