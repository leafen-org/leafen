package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Canvas update lines: a canvas that is a tab of a channel or a direct message
// says in it who updated it once its editing has stopped for a while — when it
// gained a heading or a paragraph, an item of a list, or a checklist item done.
// Edits within a few hours join the last line while nothing else was said there
// since. A tab may say nothing of its canvas, a workspace may turn them off
// (admin › settings), and a channel whose posting is kept to some hears none.

var (
	// canvasUpdateWait is how long after the last edit a line is said.
	canvasUpdateWait = 5 * time.Minute
	// canvasUpdateJoins is for how long a newer update joins the last line.
	canvasUpdateJoins = 4 * time.Hour
)

// canvasUpdateSubtype is the line's subtype (the messenger's name: the Web API
// has none).
const canvasUpdateSubtype = "canvas_update"

// canvasEdit is a canvas's editing not yet said: who edited it, and the
// timer that says it.
type canvasEdit struct {
	timer   *time.Timer
	editors []int64
}

// noteEdit counts an edit of a canvas by a person toward its next line.
func (rooms *canvasRooms) noteEdit(id string, by int64) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	edit := rooms.editing[id]
	if edit == nil {
		edit = &canvasEdit{}
		rooms.editing[id] = edit
	}
	if by != 0 && !slices.Contains(edit.editors, by) {
		edit.editors = append(edit.editors, by)
	}
	if edit.timer != nil {
		edit.timer.Stop()
	}
	edit.timer = guard.After(canvasUpdateWait, "canvas update said", func() { rooms.sayUpdate(id) })
}

// noteworthy are a canvas's blocks a line tells of: each heading, paragraph
// and list item with words in it, and each checklist item done.
func noteworthy(blocks []canvasdoc.Node) []string {
	noted := []string{}
	var walk func(nodes []canvasdoc.Node)
	walk = func(nodes []canvasdoc.Node) {
		for _, node := range nodes {
			id := node.Attr("id")
			switch {
			case id == "":
			case node.Type == canvasdoc.TaskItem:
				if checked, _ := node.Attrs["checked"].(bool); checked {
					noted = append(noted, "done:"+id)
				}
			case (node.Type == canvasdoc.Heading || node.Type == canvasdoc.Paragraph || node.Type == canvasdoc.ListItem) && strings.TrimSpace(canvasdoc.Words([]canvasdoc.Node{node})) != "":
				noted = append(noted, id)
			}
			walk(node.Content)
		}
	}
	walk(blocks)
	return noted
}

// noteCanvasNow keeps what a canvas has now as what its lines have told, as
// it becomes a tab: what it held before says nothing.
func (rooms *canvasRooms) noteCanvasNow(ctx context.Context, data *store.Store, file store.File) {
	state, err := data.CanvasState(ctx, file.PK)
	if err != nil {
		return
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return
	}
	_ = data.Write(ctx, func(writer *store.Writer) error { return writer.NoteCanvas(file.PK, noteworthy(canvas.Blocks)) })
}

// sayUpdate says a canvas's update in the conversations it is a tab of, if
// it gained something worth a line.
func (rooms *canvasRooms) sayUpdate(id string) {
	rooms.mu.Lock()
	edit := rooms.editing[id]
	delete(rooms.editing, id)
	rooms.mu.Unlock()
	data := rooms.web.service.Data()
	if edit == nil || len(edit.editors) == 0 || data == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	file, err := data.FileByID(ctx, id)
	if err != nil || file.Deleted || file.Hidden {
		return
	}
	state, err := data.CanvasState(ctx, file.PK)
	if err != nil {
		return
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return
	}
	now := noteworthy(canvas.Blocks)
	was, known, err := data.CanvasNoted(ctx, file.PK)
	if err != nil || data.Write(ctx, func(writer *store.Writer) error { return writer.NoteCanvas(file.PK, now) }) != nil {
		return
	}
	if !known || !slices.ContainsFunc(now, func(one string) bool { return !slices.Contains(was, one) }) {
		return
	}
	tabs, err := data.CanvasTabs(ctx, file.ID)
	if err != nil {
		return
	}
	for _, tab := range tabs {
		if !tab.Quiet {
			rooms.sayUpdateIn(ctx, data, file, tab.Conversation, edit.editors)
		}
	}
	// The servers keeping channels it is a tab of say it there.
	if fileKeeper(file) == "" {
		rooms.tellUpdatedElsewhere(ctx, data, file, edit.editors)
	}
}

// sayUpdateIn says a canvas's update in one conversation, as its first
// editor, or joins its editors to the last line there.
func (rooms *canvasRooms) sayUpdateIn(ctx context.Context, data *store.Store, file store.File, conversation int64, editors []int64) {
	w := rooms.web
	channel, err := data.ChannelByPK(ctx, editors[0], conversation)
	if err != nil {
		return
	}
	// A direct message's is its first editor's first workspace.
	workspace := ""
	if len(channel.Workspaces) > 0 {
		workspace = channel.Workspaces[0]
	} else if theirs, err := data.MemberOf(ctx, editors[0]); err != nil || len(theirs) == 0 {
		return
	} else {
		workspace = theirs[0].ID
	}
	set, err := settingsOf(ctx, data, workspace)
	if err != nil || set.CanvasUpdatesOff {
		return
	}
	if rules, err := data.RulesOfChannel(ctx, channel.PK); err != nil || rules.Post != nil {
		return
	}
	me, err := w.updaterOf(ctx, data, workspace, editors[0])
	if err != nil {
		return
	}
	people, err := data.PeopleByPK(ctx, me.workspace, editors)
	if err != nil {
		return
	}
	ids := make([]string, 0, len(editors))
	for _, pk := range editors {
		if person, ok := people[pk]; ok {
			ids = append(ids, person.ID)
		}
	}
	// The last line there, of this canvas and not too old, takes them.
	if last, err := data.LatestMessage(ctx, conversation); err == nil && last.Subtype == canvasUpdateSubtype && w.now().Sub(time.UnixMicro(last.TS)) < canvasUpdateJoins {
		said := map[string]string{}
		if json.Unmarshal([]byte(last.Metadata), &said) == nil && said["canvas"] == file.ID {
			all := strings.Split(said["editors"], ",")
			for _, id := range ids {
				if !slices.Contains(all, id) {
					all = append(all, id)
				}
			}
			said["editors"], said["canvas_title"] = strings.Join(all, ","), file.Title
			kept, _ := json.Marshal(said)
			if data.Write(ctx, func(writer *store.Writer) error { return writer.SetMetadata(conversation, last.TS, string(kept)) }) == nil {
				w.tellChanged(ctx, me, channel, last.TS)
			}
			return
		}
	}
	kept, _ := json.Marshal(map[string]string{"canvas": file.ID, "canvas_title": file.Title, "editors": strings.Join(ids, ",")})
	var ts int64
	if data.Write(ctx, func(writer *store.Writer) (err error) {
		ts, err = writer.Post(store.Message{Conversation: conversation, User: editors[0], Subtype: canvasUpdateSubtype, Metadata: string(kept), At: w.now()})
		return err
	}) != nil {
		return
	}
	title, editing := file.Title, strings.Join(ids, ",")
	w.sendMessage(ctx, me, channel, slackapi.Fields(messageWire{Type: "message", Subtype: canvasUpdateSubtype, User: me.user.ID, Text: "", TS: store.TS(ts),
		Canvas: &file.ID, CanvasTitle: &title, Editors: &editing}))
}

// tellChanged tells a conversation's people a message changed, as it now is.
func (w *web) tellChanged(ctx context.Context, me caller, channel store.Channel, ts int64) {
	message, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User})
	if err != nil {
		return
	}
	accounts, err := me.data.MemberAccounts(ctx, channel.PK)
	if err != nil {
		return
	}
	record := messageRecord(message, people, me.workspace.ID)
	w.filesOn(ctx, message, &record, people)
	w.live.Send(accounts, messageChanged(channel, record, nil, store.TS(w.now().UnixMicro())))
}
