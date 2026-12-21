package messenger

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// A canvas of this server's that is a tab of a channel another server keeps
// is edited here, where it is kept, whoever edits it: the line saying it was
// updated is that server's to say in its channel, as it says one of its own
// canvas's (canvas_said.go), so it is told who updated it (canvas_updated,
// by file.event) — each server keeping such a channel, and none further.
// The lines a channel's host says reach its copies as its other lines do.

const canvasUpdatedEvent = "canvas_updated"

// tellUpdatedElsewhere tells the servers a canvas kept here is a tab on who
// updated it, by their IDs there.
func (rooms *canvasRooms) tellUpdatedElsewhere(ctx context.Context, data *store.Store, file store.File, editors []int64) {
	ids := []any{}
	for _, pk := range editors {
		if id, err := data.UserID(ctx, pk); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		rooms.web.tellServers(ctx, data, file.ID, realtime.Event{"type": canvasUpdatedEvent, "editors": ids})
	}
}

// updatedThere says, in the channels kept here a canvas another server keeps
// is a tab of, that those it names updated it: each one known here by this
// server's ID, or of the keeper's.
func (rooms *canvasRooms) updatedThere(ctx context.Context, data *store.Store, keeper, id string, event realtime.Event, yours []string) {
	named, _ := event["editors"].([]any)
	editors := []int64{}
	for _, one := range named {
		said, _ := one.(string)
		var pk int64
		// One of this server's people, as the keeper renamed them; one of
		// the keeper's; or one of a third server's the keeper knows through
		// this one (KnownTo), by the ID this one gave them.
		here, kind, err := data.UserPK(ctx, said)
		if err == nil && kind != "remote" && slices.Contains(yours, said) {
			pk = here
		} else if user, err := data.RemoteUserOf(ctx, keeper, said); err == nil {
			pk = user.PK
		} else if kind == "remote" {
			if known, err := data.KnownTo(ctx, keeper, here); err == nil && known {
				pk = here
			}
		}
		if pk != 0 && !slices.Contains(editors, pk) {
			editors = append(editors, pk)
		}
	}
	file, err := data.FileByID(ctx, id)
	if len(editors) == 0 || err != nil || file.Deleted || fileKeeper(file) != keeper {
		return
	}
	tabs, err := data.CanvasTabs(ctx, id)
	if err != nil {
		return
	}
	for _, tab := range tabs {
		if host, err := data.HostOf(ctx, tab.Conversation); err == nil && host == "" && !tab.Quiet {
			rooms.sayUpdateIn(ctx, data, file, tab.Conversation, editors)
		}
	}
}

// updaterOf is who a canvas's line is said as: its first editor — one of
// another server's too, in the workspace the line is said in.
func (w *web) updaterOf(ctx context.Context, data *store.Store, workspace string, editor int64) (caller, error) {
	me, err := w.callerOf(ctx, data, workspace, editor)
	if err == nil {
		return me, nil
	}
	outsider, failed := data.OutsiderOf(ctx, editor)
	place, ok := workspaceByID(ctx, data, workspace)
	if failed != nil || !ok {
		return me, err
	}
	id, failed := data.UserID(ctx, editor)
	if failed != nil {
		return me, err
	}
	return caller{data: data, user: store.User{PK: editor, ID: id}, workspace: place, remote: outsider.Server}, nil
}

// canvasLineFields are what a canvas's line says beside its words, kept by a
// copy as its host says them.
var canvasLineFields = []string{"canvas", "canvas_title", "editors"}

// canvasLineWords are a host's canvas line's fields, its editors as they go
// here: those of this server's as the host renamed them (theirIDs), and
// those known here of the host's; nobody else is taken at its word.
func (said hostSays) canvasLineWords(ctx context.Context, object map[string]any, kept map[string]string) {
	if mcpArg(object, "subtype") != canvasUpdateSubtype {
		return
	}
	for _, field := range canvasLineFields {
		if word := mcpArg(object, field); word != "" {
			kept[field] = cutTo(word, maxTopic)
		}
	}
	editors := []string{}
	for _, one := range strings.Split(kept["editors"], ",") {
		pk := said.here(ctx, one)
		if user, err := said.data.RemoteUserOf(ctx, said.server.ID, one); pk == 0 && err == nil {
			pk = user.PK
		}
		if id, err := said.data.UserID(ctx, pk); pk != 0 && err == nil && !slices.Contains(editors, id) {
			editors = append(editors, id)
		}
	}
	kept["editors"] = strings.Join(editors, ",")
}
