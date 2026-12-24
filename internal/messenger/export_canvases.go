package messenger

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/internal/zipentry"
)

// A workspace export's canvases, as a Slack standard export has them: the
// canvases of the channels it holds (canvases.json), each to download as HTML
// by its address; each one's comments in a conversation of its own
// (file_conversations.json and a folder FC:<canvas>:<title>), a thread's first
// comment a line of the bot's quoting what was commented on; and the lists and
// huddle transcripts Slack's standard export holds none of.

// canvasNamed is a person a canvas's Markdown names, as its HTML has it.
var canvasNamed = regexp.MustCompile(`&lt;@([UW][A-Z0-9]+)&gt;`)

// canvasExportKind is what an export's address of a canvas is signed as.
const canvasExportKind = "canvas:"

// writeCanvases writes an export's canvases, of the channels it holds.
func (w *web) writeCanvases(ctx context.Context, archive *zip.Writer, data *store.Store, workspace store.Workspace, public []store.Channel,
	put func(string, any) error) error {
	ids, pks := map[int64]string{}, []int64{}
	for _, channel := range public {
		ids[channel.PK], pks = channel.ID, append(pks, channel.PK)
	}
	canvases, err := data.CanvasesIn(ctx, pks)
	if err != nil {
		return err
	}
	people, err := data.PeopleByPK(ctx, workspace, canvasPeople(canvases))
	if err != nil {
		return err
	}
	listed, rooms := []any{}, []any{}
	for _, canvas := range canvases {
		file := canvas.File
		object := w.fileObject(ctx, file, people)
		shares := []map[string]string{}
		for _, place := range canvas.Places {
			if id, ok := ids[place]; ok {
				shares = append(shares, map[string]string{"team": workspace.ID, "channel": id})
			}
		}
		object["editable"], object["is_public"], object["is_tombstoned"], object["public_url_shared"] = true, true, false, false
		object["date_delete"], object["shares"], object["is_modified_by_ai"], object["export_timestamp"] = 0, shares, false, w.now().Unix()
		object["url_private_download"] = w.canvasExportLink(ctx, file)
		// Its maker, whoever they are now (one brought over too).
		if object["user"] == nil {
			if id, err := data.UserID(ctx, file.User); err == nil {
				object["user"] = id
			}
		}
		listed = append(listed, object)
		room, err := w.writeCanvasComments(ctx, archive, data, file)
		if err != nil {
			return err
		}
		if room != nil {
			rooms = append(rooms, room)
		}
	}
	for _, list := range []struct {
		name   string
		values []any
	}{{"canvases.json", listed}, {"file_conversations.json", rooms}, {"lists.json", nil}, {"huddle_transcripts.json", nil}} {
		// A list with nothing in it holds one empty string, as a Slack export
		// writes it.
		if len(list.values) == 0 {
			list.values = []any{""}
		}
		if err := put(list.name, list.values); err != nil {
			return err
		}
	}
	return nil
}

// canvasPeople are the canvases' makers, by number.
func canvasPeople(canvases []store.CanvasIn) []int64 {
	people := []int64{}
	for _, canvas := range canvases {
		people = append(people, canvas.File.User)
	}
	return people
}

// commentsAtOnce is how many of a canvas's comments an export reads at once.
const commentsAtOnce = 1000

// eachComment walks a canvas's comments in their order, a page at a time,
// to the last.
func eachComment(ctx context.Context, data *store.Store, file int64, do func(store.Comment) error) error {
	for after := ""; ; {
		page, err := data.Comments(ctx, file, after, commentsAtOnce)
		if err != nil {
			return err
		}
		for _, one := range page {
			if err := do(one); err != nil {
				return err
			}
		}
		if len(page) < commentsAtOnce {
			return nil
		}
		after = page[len(page)-1].ID
	}
}

// writeCanvasComments writes a canvas's comments as their conversation, a
// day a file, and says what the conversation is (none without comments):
// read through once for who wrote in each thread, then again a page at a
// time, each day written as it ends, so a canvas of any number of comments
// is written whole without being held whole.
func (w *web) writeCanvasComments(ctx context.Context, archive *zip.Writer, data *store.Store, file store.File) (map[string]any, error) {
	writers := map[int64]string{}
	who := func(user int64) string {
		if id, ok := writers[user]; ok {
			return id
		}
		id, _ := data.UserID(ctx, user)
		writers[user] = id
		return id
	}
	// Who wrote in each thread, its first comment's author first; who wrote
	// at all, in the order they first did.
	authors, ids, members := map[string][]string{}, []string{}, map[string]bool{}
	first := int64(-1)
	if err := eachComment(ctx, data, file.PK, func(one store.Comment) error {
		if first < 0 {
			first = one.CreatedAt
		}
		thread := one.Thread
		if thread == "" {
			thread = one.ID
		}
		id := who(one.User)
		if id != "" && !slices.Contains(authors[thread], id) {
			authors[thread] = append(authors[thread], id)
		}
		if id != "" && !members[id] {
			members[id] = true
			ids = append(ids, id)
		}
		return nil
	}); err != nil || first < 0 {
		return nil, err
	}
	name := "FC:" + file.ID + ":" + file.Title
	said := func() map[string]any { return map[string]any{"value": "", "creator": "", "last_set": 0} }
	room := map[string]any{"id": "C" + strings.TrimPrefix(file.ID, "F"), "name": name, "created": first / 1000, "creator": slackbotID, "is_archived": false,
		"members": ids, "topic": said(), "purpose": said()}
	day, lines := "", []map[string]any{}
	flush := func() error {
		if len(lines) == 0 {
			return nil
		}
		part, err := zipentry.Create(archive, name+"/"+day+".json")
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(part)
		encoder.SetIndent("", "    ")
		err = encoder.Encode(lines)
		lines = lines[:0]
		return err
	}
	if err := eachComment(ctx, data, file.PK, func(one store.Comment) error {
		if one.Thread != "" {
			return nil
		}
		// A thread's first comment, as the bot's line of it: what was commented
		// on, and who.
		at := time.UnixMilli(one.CreatedAt)
		if on := at.UTC().Format("2006-01-02"); on != day {
			if err := flush(); err != nil {
				return err
			}
			day = on
		}
		// One made between the two readings has its author alone.
		wrote := authors[one.ID]
		if wrote == nil {
			wrote = []string{who(one.User)}
		}
		line := map[string]any{"user": slackbotID, "subtype": "document_comment_root", "type": "message", "ts": store.TS(at.UnixMicro()), "text": one.Quote,
			"document_comment": map[string]any{"thread_id": one.ID, "authors": wrote, "is_archived": one.ResolvedAt != 0, "is_visible": true,
				"most_recent_editor": who(one.User)},
			"blocks": []any{map[string]any{"type": "rich_text", "block_id": one.Anchor, "elements": []any{map[string]any{"type": "rich_text_section",
				"elements": []any{map[string]any{"type": "text", "text": one.Quote}}}}}}}
		// The files put in the thread, by its one line.
		files, err := data.ThreadFiles(ctx, one.ID)
		if err != nil {
			return err
		}
		if len(files) > 0 {
			put := []map[string]any{}
			for _, file := range files {
				put = append(put, w.fileObject(ctx, file, map[int64]store.Person{file.User: {PK: file.User, ID: who(file.User)}}))
			}
			w.lastingFiles(ctx, files, put)
			line["files"] = put
		}
		lines = append(lines, line)
		return nil
	}); err != nil {
		return nil, err
	}
	return room, flush()
}

// canvasExportLink is the address an export downloads a canvas at, as
// HTML, for as long as an export is of use.
func (w *web) canvasExportLink(ctx context.Context, file store.File) string {
	until := w.now().Add(exportFilesLife).Unix()
	sig, err := w.sign(ctx, canvasExportKind+file.ID, until)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s%sfiles/%s/%s?canvas=1&exp=%d&sig=%s", w.origin(), Prefix, file.ID, url.PathEscape(file.Title+".html"), until, sig)
}

// serveCanvasHTML answers a canvas as HTML, as an export's address of it
// downloads it.
func (w *web) serveCanvasHTML(response http.ResponseWriter, request *http.Request, data *store.Store, file store.File) {
	ctx := request.Context()
	if file.Filetype != store.CanvasFiletype || file.Deleted || !w.canvases.server.FlushRoom(ctx, file.ID) {
		http.NotFound(response, request)
		return
	}
	state, err := data.CanvasState(ctx, file.PK)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	written, err := canvasdoc.HTML(canvas.Blocks, markdownHTML)
	if err != nil {
		http.Error(response, "canvas_unreadable", http.StatusInternalServerError)
		return
	}
	// The people it names, as a Slack export's HTML names them.
	written = canvasNamed.ReplaceAllString(written, `<control><a>@$1</a></control>`)
	page := bytes.NewReader([]byte(`<div class="quip-canvas-content">` + written + `</div>`))
	response.Header().Set("Cache-Control", "private, no-store")
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: file.Title + ".html", Type: "text/html; charset=utf-8"}, true, page); err != nil {
		guard.Failed("canvas answered", err)
	}
}
