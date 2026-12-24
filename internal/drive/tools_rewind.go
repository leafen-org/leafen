package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// rewindTools are the drive's tools on the content and names of many files at
// once: the changes lately that the person may take back, and going back to a
// time before them. Going back waits for the person's yes, asked where its request
// goes (RouteAsks): it reaches others' files and what others changed in them
// since. The answer carries the time that undoes it whole (undoTime).
func rewindTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-changes", Title: "List changes to files' content and names", Reads: true,
			Description: "Lists the changes to files' content in Leafen Drive over the last 25 days that the person may undo, and " +
				"the renames (renamedFrom, the name before), newest first: theirs to any file they may edit, in shared drives too, and " +
				"anyone's to the files of their My Drive. Says when, which file under the name it had then and who made it. A file's " +
				"first upload isn't a change. from and until keep to a span. Use it to find the time to go back to with drive-restore-to-time.",
			Input: schema(map[string]any{
				"from":      text("Only changes at or after this RFC 3339 time, such as 2026-12-13T00:00:00+09:00."),
				"until":     text("Only changes before this RFC 3339 time."),
				"pageToken": text("The nextPageToken of the answer before, for its next page."),
			}),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ From, Until, PageToken string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				query := url.Values{}
				set(query, "from", in.From)
				set(query, "until", in.Until)
				set(query, "pageToken", in.PageToken)
				return toolRequest(ctx, versionsListHTTPMethod, versionsListPath, query, nil, "")
			},
		},
		{
			Name: "drive-restore-to-time", Title: "Take files back to a time", RouteAsks: true,
			Description: "Takes files in Leafen Drive back to the version and the name they had before a time within the last 25 days: " +
				"every one the person changed or renamed at or after it, others' and shared drives' they may edit too, and every file of " +
				"their My Drive anyone did. It may change many files at once: look at drive-list-changes from that time first, and " +
				"say to the person what it will undo. What the files held stays among their versions: the answer's undoTime, given to " +
				"this tool, puts it all back. Locked files stay as they are, and so do those made since. For one file, use drive-restore-version.",
			Input: schema(map[string]any{"time": text("The RFC 3339 time to go back to: a change's own time undoes that change and all after it.")}, "time"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Time string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.Time == "" {
					return nil, errors.New("give time, the RFC 3339 time to go back to")
				}
				return toolRequest(ctx, versionsRestoreHTTPMethod, versionsRestorePath, nil, inOrder{versionRestoreWire{Time: in.Time}}, "")
			},
		},
	}
}
