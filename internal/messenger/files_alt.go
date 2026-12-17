package messenger

import (
	"context"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A picture's words for what it shows, as Slack's alt text: given as its
// upload begins (files.getUploadURLExternal's alt_txt) or completes, or by
// its uploader after (files.edit — the screens' "ALT"), and written in the
// file's alt_txt.

// mostAlt is the longest a picture's words may be.
const mostAlt = 1000

// altArg is a call's words for a picture, refused when too long.
func altArg(words string) (string, error) {
	words = strings.TrimSpace(words)
	if utf8.RuneCountInString(words) > mostAlt {
		return "", slackapi.Refuse("invalid_arguments")
	}
	return words, nil
}

// filesEdit changes a file's words for what it shows, by its uploader. The
// name is ours: Slack's own screens do it so.
func (w *web) filesEdit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if file.User != me.user.PK {
		return nil, slackapi.Refuse("not_allowed")
	}
	alt, err := altArg(arg(call, "alt_txt"))
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetFileAlt(file.PK, alt) }); err != nil {
		return nil, err
	}
	file.Alt = alt
	w.tellFileReach(ctx, me, file, realtime.Event{"type": "file_change", "file_id": file.ID, "file": map[string]any{"id": file.ID}, "event_ts": store.TS(w.now().UnixMicro())})
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"file": w.fileObject(ctx, file, people)}, nil
}
