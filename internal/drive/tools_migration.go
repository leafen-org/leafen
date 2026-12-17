package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/drive/v3"
)

// migrationTools are the tools an administrator's agent moves a whole
// organization's files in with: whose files at the source go to whom here,
// each line then brought as an import is (importTools), by the same guide.
func migrationTools() []agenttools.Tool {
	id := text("The migration's id.")
	who := map[string]any{"type": "array", "description": "Who people at the source are here, for sharing again.", "items": map[string]any{"type": "object",
		"properties": map[string]any{"source": text("Their address at the source."), "here": text("Their address here, or their permissionId.")},
		"required":   []string{"source", "here"}}}
	on := func(method, rest string) func(context.Context, json.RawMessage) (*http.Request, error) {
		return func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
			var in struct{ MigrationID string }
			if err := decode(arguments, &in); err != nil {
				return nil, err
			}
			return migrationRequest(ctx, method, in.MigrationID, rest, nil)
		}
	}
	return []agenttools.Tool{
		{
			Name: "drive-list-data-migrations", Title: "List the organization's data migrations", Reads: true,
			Description: "The organization's moves from other drives, newest first, with how far each is. For administrators.",
			Input:       schema(map[string]any{}),
			Request: func(ctx context.Context, _ json.RawMessage) (*http.Request, error) {
				return toolRequest(ctx, http.MethodGet, v3.MigrationsPath, nil, nil, "")
			},
		},
		{
			Name: "drive-get-data-migration", Title: "Follow a data migration", Reads: true,
			Description: "A move's lines, each with whom it goes to, its state and the import that brought it (its importId works with the " +
				"drive-import tools: what it left out, its check, stopping it and going on), and who the people at the source are here.",
			Input: schema(map[string]any{"migrationId": id}, "migrationId"), Request: on(http.MethodGet, ""),
		},
		{
			Name: "drive-save-data-migration", Title: "Make or add to a data migration",
			Description: "Sets up the move of many people's files, or of team folders, from another drive: lines, each whose files or which folder " +
				"there (source) and whom or which shared drive here they go to (target: a person's address, or a shared drive's id or name " +
				"you can add files to), and people. With migrationId, adds lines to that move, and people given take the place of those it " +
				"had. Nothing moves yet. A list with lines that can't be taken is refused whole, naming each. For administrators.",
			Input: schema(map[string]any{
				"migrationId": text("The move to add to; without it a new one is made."),
				"name":        text("What the move is called."),
				"source":      importSource,
				"lines": map[string]any{"type": "array", "description": "Whose files go to whom.", "items": map[string]any{"type": "object",
					"properties": map[string]any{"source": text("Whose files, by their address there, or which folder."), "target": text("To whom here, by address, or to which shared drive, by id or name.")},
					"required":   []string{"source", "target"}}},
				"people": who,
				"settings": map[string]any{"type": "object", "description": "The move's settings, as the admin console's fourth step; given, they take the place of those it had.",
					"properties": map[string]any{
						"unmapped": map[string]any{"type": "string", "enum": []string{"keep", "domain"}, "description": "Who an address at the source the people don't name is " +
							"here when sharing again: keep, the organization's account at the same address; domain, at its name at domain. Others are never shared with."},
						"domain":  text("The domain for unmapped domain, such as company.example."),
						"since":   text("A day, YYYY-MM-DD: files created before it stay out, or last changed before it with sinceBy modified."),
						"sinceBy": map[string]any{"type": "string", "enum": []string{"created", "modified"}, "description": "Which time since is of; created unless said."},
						"skip":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Endings whose files stay out, such as pdf."},
						"largest": map[string]any{"type": "integer", "description": "The most bytes a file that comes holds; 0 for no limit."},
					}},
			}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					MigrationID, Name, Source string
					Lines                     []struct{ Source, Target string }
					People                    []struct{ Source, Here string }
					Settings                  json.RawMessage
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				lines := []map[string]string{}
				for _, each := range in.Lines {
					lines = append(lines, map[string]string{"source": each.Source, "target": each.Target})
				}
				body := map[string]any{"lines": lines}
				if len(in.Settings) > 0 && string(in.Settings) != "null" {
					body["settings"] = in.Settings
				}
				if in.Name != "" {
					body["name"] = in.Name
				}
				if in.People != nil {
					people := map[string]string{}
					for _, each := range in.People {
						people[each.Source] = each.Here
					}
					body["people"] = people
				}
				if in.MigrationID != "" {
					return migrationRequest(ctx, http.MethodPatch, in.MigrationID, "", body)
				}
				if in.Source == "" || len(lines) == 0 {
					return nil, errors.New("give source, the drive the files are in now, and lines, or migrationId to add to a move")
				}
				body["source"] = in.Source
				return toolRequest(ctx, http.MethodPost, v3.MigrationsPath, nil, body, "")
			},
		},
		{
			Name: "drive-start-data-migration-line", Title: "Start a line of a data migration",
			Description: "Starts bringing one line's files, as drive-import-start does for a person's own: give archives, or list true. Answers the " +
				"import, its door and its doorLogin; go on as drive-import-guide says. What comes is the line's person's, or the shared " +
				"drive's. The same line again brings only what changed. For administrators.",
			Input: schema(map[string]any{
				"migrationId": id, "line": number("The line's number."),
				"list": boolean("Send a list of what there is, then the files it needs."),
				"archives": map[string]any{"type": "array", "description": "The ZIPs to send, each by its file name and size in bytes.",
					"items": map[string]any{"type": "object", "properties": map[string]any{"name": text("The ZIP's file name."), "size": number("Its size in bytes.")}}},
			}, "migrationId", "line"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					MigrationID string
					Line        int
					List        bool
					Archives    []struct {
						Name string `json:"name"`
						Size int64  `json:"size"`
					}
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				return migrationRequest(ctx, http.MethodPost, in.MigrationID, "/lines/"+strconv.Itoa(in.Line)+"/start",
					map[string]any{"list": in.List, "archives": in.Archives})
			},
		},
		{
			Name: "drive-share-data-migration", Title: "Share a data migration's items as they were", RouteAsks: true,
			Description: "Shares the items of every line that is done again with those they were shared with at the source, by the move's people: " +
				"set them first with drive-save-data-migration. links and organization as in drive-import-share. No one is notified. For administrators.",
			Input: schema(map[string]any{"migrationId": id,
				"links":        boolean("Share again by link what was shared with anyone who has the link."),
				"organization": boolean("Share with the organization what was shared with a whole domain.")}, "migrationId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					MigrationID         string
					Links, Organization bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				return migrationRequest(ctx, http.MethodPost, in.MigrationID, "/shares", map[string]any{"links": in.Links, "organization": in.Organization})
			},
		},
		{
			Name: "drive-end-data-migration", Title: "End a data migration",
			Description: "Puts a move away with its report: the lines still coming stop, and every file that came stays with whom it went to. For administrators.",
			Input:       schema(map[string]any{"migrationId": id}, "migrationId"), Request: on(http.MethodDelete, ""),
		},
	}
}

func migrationRequest(ctx context.Context, method, id, rest string, body any) (*http.Request, error) {
	if id == "" {
		return nil, errors.New("give migrationId, the migration's id")
	}
	return toolRequest(ctx, method, v3.MigrationsPath+"/"+url.PathEscape(id)+rest, nil, body, "")
}
