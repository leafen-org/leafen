package messenger

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// searchKinds is how many results of each kind a search finds — messages,
// direct messages, files and canvases —, as a search's kinds say beside
// each (Slack's menu and column of them): search.all asked with kinds
// (ours), one call for them all, each counted and none read.
func (w *web) searchKinds(ctx context.Context, me caller, call *slackapi.Call) (slackapi.Result, error) {
	text := strings.TrimSpace(arg(call, "query"))
	kinds := map[string]any{}
	for _, kind := range []struct {
		name, more string
		files      bool
	}{{"messages", "", false}, {"dms", " is:dm", false}, {"files", "", true}, {"canvases", " type:canvases", true}} {
		read, err := w.parseQuery(ctx, me, text+kind.more)
		if err != nil {
			return nil, err
		}
		keptTo(call, &read)
		total, more, err := w.kindCount(ctx, me, read, kind.files)
		if err != nil {
			return nil, err
		}
		kinds[kind.name] = map[string]any{"total": total, "total_more": more}
	}
	return slackapi.Result{"query": arg(call, "query"), "kinds": kinds}, nil
}

// kindCount counts what a search finds of messages or of files, as their
// own searches count it.
func (w *web) kindCount(ctx context.Context, me caller, read typed, files bool) (int, bool, error) {
	if files {
		query, some := fileQuery(me, read)
		if !some {
			return 0, false, nil
		}
		query.Limit = 1
		found, err := me.data.Files(ctx, query)
		return found.Total, found.More, err
	}
	if read.none {
		return 0, false, nil
	}
	query := read.query
	query.Limit, query.Count, query.Order = 1, true, store.SearchRecent
	found, err := me.data.SearchPage(ctx, me.user.PK, query)
	return found.Total, found.More, err
}
