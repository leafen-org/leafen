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

// rewindTools are the drive's tools on the content of all the person's
// files at once: what changed lately, and going back to a time before it.
// Going back doesn't wait for the person's yes, as restoring one file's
// version doesn't: nothing is lost by it and nothing is opened to anyone,
// and the answer carries the time that undoes it whole (undoTime).
func rewindTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-list-changes", Title: "List changes to files' content", Reads: true,
			Description: "Lists the changes to the content of the person's files in My Drive in Leafen Drive over the last 25 days, newest " +
				"first: when, which file and who made it. A file's first upload isn't a change. from and until keep to a span. Use it to " +
				"find the time to go back to with drive-restore-to-time.",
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
				return toolRequest(ctx, http.MethodGet, v3.Root+"versions", query, nil, "")
			},
		},
		{
			Name: "drive-restore-to-time", Title: "Take files back to a time", RouteAsks: true,
			Description: "Takes every file of the person's My Drive in Leafen Drive whose content changed at or after a time, within the last " +
				"25 days, back to the version it had before it. It may change many files at once: look at drive-list-changes from that " +
				"time first, and say to the person what it will undo. What the files held stays among their versions: the answer's " +
				"undoTime, given to this tool, puts it all back. Locked files stay as they are, and so do those made since. For one file, use drive-restore-version.",
			Input: schema(map[string]any{"time": text("The RFC 3339 time to go back to: a change's own time undoes that change and all after it.")}, "time"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Time string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.Time == "" {
					return nil, errors.New("give time, the RFC 3339 time to go back to")
				}
				return toolRequest(ctx, http.MethodPost, v3.Root+"versions/restore", nil, map[string]any{"time": in.Time}, "")
			},
		},
	}
}
