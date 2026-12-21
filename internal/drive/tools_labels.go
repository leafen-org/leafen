package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/agenttools"
)

// labelTools are the drive's tools on labels: what the organization's
// labels are, and putting them on files.
func labelTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-labels", Title: "List labels", Reads: true,
			Description: "Lists the organization's labels for files in Leafen Drive — with each label's id, its fields, and a list field's options by " +
				"their ids — that the person may see. all true lists every label and its draft, for the server's administrators. To find files by label, " +
				"give drive-list-files a query such as `'labels/LABEL_ID' in labels` or `labels/LABEL_ID.FIELD_ID = 'OPTION_ID'`.",
			Input: schema(map[string]any{"all": map[string]any{"type": "boolean", "description": "Every label, drafts and disabled ones too; for administrators."}}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ All bool }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{"view": {"LABEL_VIEW_FULL"}}
				if in.All {
					query.Set("useAdminAccess", "true")
				}
				return toolRequest(ctx, labelsListHTTPMethod, labelsListPath, query, nil, "")
			},
		},
		{
			Name: "drive-list-file-labels", Title: "List a file's labels", Reads: true,
			Description: "Lists the labels on a file in Leafen Drive, with their fields' values.",
			Input:       schema(map[string]any{"fileId": text("The file's id.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" {
					return nil, errors.New("give fileId, the file")
				}
				return toolRequest(ctx, filesListLabelsHTTPMethod, routed(filesListLabelsPath, in.FileID), url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-label-file", Title: "Label a file",
			Description: "Puts a label on a file in Leafen Drive and sets its fields, or takes it off (remove true). fields gives each field's new values by " +
				"its id, as text: a whole number, a date as YYYY-MM-DD, a list's option by its id, a person by their address; an empty list clears " +
				"the field. Fields not given keep what they have. drive-list-labels gives the ids and each field's kind.",
			Input: schema(map[string]any{
				"fileId": text("The file's id."), "labelId": text("The label's id."),
				"remove": map[string]any{"type": "boolean", "description": "Takes the label off the file."},
				"fields": map[string]any{"type": "array", "description": "The fields to set.", "items": map[string]any{"type": "object",
					"properties": map[string]any{"fieldId": text("The field's id."),
						"kind":   map[string]any{"type": "string", "enum": labelKinds, "description": "The field's kind."},
						"values": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Its new values; none clears it."}},
					"required": []string{"fieldId", "kind", "values"}, "additionalProperties": false}},
			}, "fileId", "labelId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					FileID, LabelID string
					Remove          bool
					Fields          []struct {
						FieldID, Kind string
						Values        []string
					}
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || in.LabelID == "" {
					return nil, errors.New("give fileId and labelId")
				}
				change := labelModificationWire{ID: in.LabelID, Remove: in.Remove}
				for _, field := range in.Fields {
					if field.FieldID == "" || !slices.Contains(labelKinds, field.Kind) {
						return nil, errors.New("give each field's fieldId and kind: " + strings.Join(labelKinds, ", "))
					}
					one := labelFieldModificationWire{ID: field.FieldID, Unset: len(field.Values) == 0}
					if !one.Unset {
						// The values go in the field of their kind's name (setTextValues, …).
						kinds := map[string]*[]string{"text": &one.Text, "integer": &one.Integer, "date": &one.Date, "selection": &one.Selection, "user": &one.User}
						*kinds[field.Kind] = field.Values
					}
					change.Fields = append(change.Fields, one)
				}
				return toolRequest(ctx, filesModifyLabelsHTTPMethod, routed(filesModifyLabelsPath, in.FileID), url.Values{},
					inOrder{modifyLabelsRequestWire{Changes: []labelModificationWire{change}}}, "")
			},
		},
	}
}

// labelAdminTools make and change the labels themselves, as the admin
// console's label manager does.
func labelAdminTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-admin-create-label", Title: "Make a label",
			Description: "Makes a label for the organization's files in Leafen Drive, a draft until drive-admin-change-label publishes it. fields are as the Drive Labels " +
				"API takes them: each {properties: {displayName, required}} with one of textOptions, integerOptions, dateOptions, selectionOptions " +
				"({listOptions: {maxEntries}, choices: [{properties: {displayName, badgeConfig: {color: {red, green, blue}}}}]}) or userOptions. At most 10 " +
				"fields, 200 options in one, and one list whose options have badges. For the server's administrators.",
			Input: schema(map[string]any{"title": text("The label's name."), "description": text("What it is for."),
				"fields": map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": "Its fields."}}, "title"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					Title, Description string
					Fields             json.RawMessage
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if strings.TrimSpace(in.Title) == "" {
					return nil, errors.New("give title, the label's name")
				}
				body := labelCreateWire{LabelType: "ADMIN", Properties: labelPropertiesInputWire{Title: in.Title, Description: in.Description}}
				if len(in.Fields) > 0 {
					if err := json.Unmarshal(in.Fields, &body.Fields); err != nil {
						return nil, errors.New("give fields as the Drive Labels API takes them: each {properties: {displayName, required}} with its kind's options")
					}
				}
				return toolRequest(ctx, labelsCreateHTTPMethod, labelsCreatePath, url.Values{"useAdminAccess": {"true"}}, inOrder{body}, "")
			},
		},
		{
			Name: "drive-admin-change-label", Title: "Change, publish or disable a label",
			Description: "Changes a label of the organization's in Leafen Drive: delta makes the changes in requests, as the Drive Labels API's labels.delta takes them " +
				"(updateLabel, createField, updateField, disableField, createSelectionChoice and so on), to its draft; publish puts the draft in people's " +
				"hands; disable takes the label out of use, still shown on the files that carry it; enable puts it back. A published label goes on new " +
				"files by itself where drive-admin-set-setting puts it in settings/drive_and_docs.default_classification, as labels: " +
				"[\"<label id>?<list field id>=<option id>\"], and can't be changed meanwhile. For the server's administrators.",
			Input: schema(map[string]any{"labelId": text("The label's id."),
				"action":   map[string]any{"type": "string", "enum": labelActions, "description": "What to do."},
				"requests": map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": "With delta: the changes."}}, "labelId", "action"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					LabelID, Action string
					Requests        json.RawMessage
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.LabelID == "" || !slices.Contains(labelActions, in.Action) {
					return nil, errors.New("give labelId, and action: " + strings.Join(labelActions, ", "))
				}
				var body labelRequestWire
				if in.Action == "delta" {
					if err := json.Unmarshal(in.Requests, &body.Requests); err != nil && len(in.Requests) > 0 {
						return nil, errors.New("give requests as the Drive Labels API's labels.delta takes them")
					}
					if len(body.Requests) == 0 {
						return nil, errors.New("give requests, the changes")
					}
				}
				// What these actions take beside the changes is the tool's to leave out.
				return toolRequest(ctx, http.MethodPost, routed(labelActed[in.Action], in.LabelID), url.Values{"useAdminAccess": {"true"}},
					without{body, []string{"disabledPolicy"}}, "")
			},
		},
		{
			Name: "drive-admin-delete-label", Title: "Delete a label", RouteAsks: true,
			Description: "Deletes a draft or disabled label of the organization's in Leafen Drive for good, with everything files carry of it. For the server's administrators.",
			Input:       schema(map[string]any{"labelId": text("The label's id.")}, "labelId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ LabelID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.LabelID == "" {
					return nil, errors.New("give labelId, the label")
				}
				return toolRequest(ctx, labelsDeleteHTTPMethod, routed(labelsDeletePath, in.LabelID), url.Values{"useAdminAccess": {"true"}}, nil, "")
			},
		},
	}
}

var (
	labelKinds   = []string{"text", "integer", "date", "selection", "user"}
	labelActions = []string{"delta", "publish", "disable", "enable"}
	// labelActed are their routes, the contract's.
	labelActed = map[string]string{"delta": labelsDeltaPath, "publish": labelsPublishPath, "disable": labelsDisablePath, "enable": labelsEnablePath}
)
