package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// Mentions in a canvas's words, told as the canvas settles when someone is
// first named in a section: a person who may read the canvas has it in
// their activity, an item for the section, and each section that names them
// later gives an item of its own — however many sections one change names them
// in, they have one item of it, the last such section; whoever may not hears
// nothing of it, not its name —; an app's bot named there hears the Events
// API's document_mention (an app_mention of the document_mention subtype) for
// each section when it listens for its mentions and may read the canvas. Who is
// named where is kept as it changes, a few thousand at a time, so a canvas
// naming people in a great many sections holds the messenger's writes as
// briefly as a small one does.

// mentionsAtOnce is how many of a canvas's kept mentions one write changes.
const mentionsAtOnce = 2000

func (rooms *canvasRooms) tellMentions(ctx context.Context, data *store.Store, file store.File, canvas canvasdoc.Canvas, editor int64) {
	told, err := data.CanvasMentionsTold(ctx, file.PK)
	if err != nil {
		return
	}
	named, fresh := map[[2]string]bool{}, []canvasdoc.Mention{}
	for _, one := range canvasdoc.Mentions(canvas.Blocks) {
		key := [2]string{one.User, one.Section}
		named[key] = true
		if !told[key] {
			fresh = append(fresh, one)
		}
	}
	gone := [][2]string{}
	for key := range told {
		if !named[key] {
			gone = append(gone, key)
		}
	}
	if len(fresh) == 0 && len(gone) == 0 {
		return
	}
	people, err := rooms.mentioned(ctx, data, file, fresh, editor)
	if err != nil {
		return
	}
	added := make([][2]string, 0, len(fresh))
	for _, one := range fresh {
		added = append(added, [2]string{one.User, one.Section})
	}
	// Those named are told first, then what is kept changes piece by piece:
	// a write cut off midway tells someone again, never no one.
	if data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range people {
			if err := writer.NoteCanvasMention(one.person, file.PK, editor, store.CanvasMention{File: file.ID, Section: one.Section, Line: one.Line}, rooms.web.now()); err != nil {
				return err
			}
		}
		return nil
	}) != nil {
		return
	}
	for len(added) > 0 || len(gone) > 0 {
		these, those := added[:min(len(added), mentionsAtOnce)], gone[:min(len(gone), mentionsAtOnce)]
		if data.Write(ctx, func(writer *store.Writer) error { return writer.ChangeCanvasMentions(file.PK, these, those) }) != nil {
			return
		}
		added, gone = added[len(these):], gone[len(those):]
	}
	if editor == 0 || len(fresh) == 0 {
		return
	}
	editors, err := data.PeopleByPK(ctx, store.Workspace{Org: file.Org}, []int64{editor})
	if err != nil || editors[editor].ID == "" {
		return
	}
	channel := ""
	if file.Home != 0 {
		if home, err := data.ChannelByPK(ctx, 0, file.Home); err == nil {
			channel = home.ID
		}
	}
	rooms.web.tellDocumentMentions(ctx, data, file, fresh, editors[editor].ID, channel)
}

// personNamed is a person of the messenger's named in a section.
type personNamed struct {
	canvasdoc.Mention
	person int64
}

// mentioned are the people newly named in a canvas who hear of it, each once
// a change, with the last section it newly names them in: those who may read
// it, but whoever wrote their name, and nobody where no one did. Each is
// found and asked of once, however many sections name them.
func (rooms *canvasRooms) mentioned(ctx context.Context, data *store.Store, file store.File, fresh []canvasdoc.Mention, editor int64) ([]personNamed, error) {
	named := []personNamed{}
	if editor == 0 || len(fresh) == 0 {
		return named, nil
	}
	last, order := map[string]canvasdoc.Mention{}, []string{}
	for _, one := range fresh {
		if _, seen := last[one.User]; !seen {
			order = append(order, one.User)
		}
		last[one.User] = one
	}
	people, err := data.PeopleByID(ctx, store.Workspace{Org: file.Org}, order)
	if err != nil {
		return nil, err
	}
	for _, id := range order {
		person, ok := people[id]
		if !ok || person.PK == editor || person.AccountID == "" || person.Deactivated {
			continue
		}
		if may, err := data.MayReadFile(ctx, person.PK, file); err != nil {
			return nil, err
		} else if may {
			named = append(named, personNamed{Mention: last[id], person: person.PK})
		}
	}
	return named, nil
}

// canvasMentionItem is an activity item of one's name in a canvas, nil once
// the canvas is gone or no longer theirs to read.
func (w *web) canvasMentionItem(ctx context.Context, me caller, item store.Activity) (*canvasMentionWire, error) {
	var said store.CanvasMention
	if err := json.Unmarshal([]byte(item.Detail), &said); err != nil {
		return nil, nil
	}
	file, err := me.data.FileByID(ctx, said.File)
	if errors.Is(err, store.ErrNotFound) || err == nil && file.Deleted {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if may, err := me.data.MayReadFile(ctx, me.user.PK, file); err != nil || !may {
		return nil, err
	}
	return &canvasMentionWire{File: file.ID, Title: file.Title, Section: said.Section, Text: said.Line}, nil
}

// tellDocumentMentions tells each app whose bot a canvas newly names, a
// section at a time: those that listen for their mentions and may read it,
// each asked of once.
func (w *web) tellDocumentMentions(ctx context.Context, data *store.Store, file store.File, fresh []canvasdoc.Mention, editor, channel string) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	hearing := map[string][]heardBy{}
	for _, one := range installed {
		if one.installation.Org != file.Org || one.installation.BotUser == 0 {
			continue
		}
		if asBot, _ := one.manifest.Hears("app_mention"); !asBot || !slices.Contains(one.installation.BotScopes, eventScopes["app_mention"]) {
			continue
		}
		hearing[one.bot.ID] = append(hearing[one.bot.ID], one)
	}
	if len(hearing) == 0 {
		return
	}
	reads := map[int64]bool{}
	for _, mention := range fresh {
		for _, one := range hearing[mention.User] {
			may, asked := reads[one.installation.BotUser]
			if !asked {
				var err error
				if may, err = data.MayReadFile(ctx, one.installation.BotUser, file); err != nil {
					may = false
				}
				reads[one.installation.BotUser] = may
			}
			if may {
				w.tellDocumentMention(ctx, one, file, mention, editor, channel)
			}
		}
	}
}

// tellDocumentMention tells an app its bot was named in a section of a
// canvas.
func (w *web) tellDocumentMention(ctx context.Context, one heardBy, file store.File, mention canvasdoc.Mention, editor, channel string) {
	ts := store.TS(w.now().UnixMicro())
	event := realtime.Event{"type": "app_mention", "subtype": "document_mention", "user": editor, "text": "<@" + mention.User + "> was mentioned in a canvas",
		"document_mention": map[string]any{"file_id": file.ID, "section_id": mention.Section, "mentioning_user_ids": []string{editor}},
		"blocks":           []any{map[string]any{"type": "section", "block_id": mention.Section, "text": map[string]any{"type": "mrkdwn", "text": "&gt;&gt;&gt;" + mention.Line, "verbatim": false}}},
		"team":             one.installation.Workspace, "ts": ts, "event_ts": ts}
	if channel != "" {
		event["channel"] = channel
	}
	w.apps.tell(ctx, one, event, one.bot.ID, true)
}
