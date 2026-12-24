package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// What a code channel hears of its tabs: one an agent adds is said in it, by
// its name, for the people who weren't looking at the tabs — a page and a
// diff shown under the line as they are now (the screen asks for them). Those
// one agent adds one after another, with nothing said between, share a line.
// A page of a file is shared with the channel on its line; made of another
// file, it is a tab added in the place of the one before. A tab changed any
// other way, or taken away, says nothing.

// viewsAddedSubtype is the line's subtype (the messenger's name: the Web API
// has none).
const viewsAddedSubtype = "agent_views_added"

// viewsAddedJoins is for how long another tab joins the last line.
const viewsAddedJoins = 5 * time.Minute

// noteViewAdded writes that an agent added a tab, or adds it to the line
// that said its last, where the one it takes the place of (gone) goes from;
// it answers the line's time, and whether it is new.
func (w *web) noteViewAdded(writer *store.Writer, me caller, channel store.Channel, view store.AgentView, gone string) (int64, bool, error) {
	added := messageAgentViewWire{ViewID: view.ID, Type: view.Type, Name: cmpOr(view.Name, view.Key)}
	last, err := writer.LastSaid(channel.PK)
	if err != nil {
		return 0, false, err
	}
	if last.Subtype == viewsAddedSubtype && last.User == me.user.PK && w.now().Sub(time.UnixMicro(last.TS)) < viewsAddedJoins {
		said := map[string]string{}
		if json.Unmarshal([]byte(last.Metadata), &said) == nil {
			views := agentViewsSaid(said)
			if slices.ContainsFunc(views, func(one messageAgentViewWire) bool { return one.ViewID == view.ID }) {
				return last.TS, false, nil
			}
			views = slices.DeleteFunc(views, func(one messageAgentViewWire) bool { return gone != "" && one.ViewID == gone })
			said["views"] = jsonOf(append(views, added))
			return last.TS, false, writer.SetMetadata(channel.PK, last.TS, jsonOf(said))
		}
	}
	ts, err := writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Subtype: viewsAddedSubtype, Text: "added to the channel's tabs",
		Metadata: jsonOf(map[string]string{"views": jsonOf([]messageAgentViewWire{added})}), At: w.now()})
	return ts, true, err
}

// agentViewsSaid are the tabs a line says were added.
func agentViewsSaid(metadata map[string]string) []messageAgentViewWire {
	var views []messageAgentViewWire
	if said := metadata["views"]; said != "" {
		_ = json.Unmarshal([]byte(said), &views)
	}
	return views
}

// tellViewAdded has the channel's people see the line.
func (w *web) tellViewAdded(ctx context.Context, me caller, channel store.Channel, ts int64, fresh bool) {
	if !fresh {
		w.tellChanged(ctx, me, channel, ts)
		return
	}
	message, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User})
	if err != nil {
		return
	}
	w.sendMessage(ctx, me, channel, w.messageWithFiles(ctx, message, people, me.workspace.ID))
}
