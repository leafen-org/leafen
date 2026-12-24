package messenger

import (
	"cmp"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// slackbotID is Slackbot on Slack: what it wrote is the messenger's own
// Slackbot's, never a person's to be claimed.
const slackbotID = "USLACKBOT"

// systemLine has a line Slack writes itself come as the messenger's own
// line of the kind, where it has one: Slackbot's as its Slackbot's, the
// workspace's automatic answer under the workspace's name and icon, and a
// huddle that is over as the huddle's line, who was in it and how long it
// went on — one begun in a thread as that thread's reply also sent to the
// conversation, as Slack exports it.
func (carry *carrier) systemLine(message slackexport.Message, old *store.Old, metadata map[string]string) {
	if message.User == slackbotID && message.Subtype != "slackbot_response" {
		metadata["slackbot"] = "1"
	}
	if message.Subtype == canvasUpdateSubtype {
		// As an export of an earlier server has it.
		message.Subtype, message.CanvasUpdated, message.CanvasUpdaters = "tabbed_canvas_updated", message.Canvas, strings.Split(message.Editors, ",")
	}
	switch {
	case message.Subtype == "bot_add":
		metadata["name"] = linkedName(message)
	case message.Subtype == retentionChangedSubtype:
		metadata["retention_days"] = message.RetentionDays
	case message.Subtype == "slackbot_response":
		old.Subtype = "slackbot_response"
		metadata["username"] = carry.place.Name
		if icon := teamIcon(carry.place).Image68; icon != "" {
			metadata["icon_url"] = icon
		}
	case message.Subtype == "tabbed_canvas_updated":
		// A canvas tab's update comes as the messenger's own line of it: who
		// updated which canvas, said in the reader's language — not the
		// English words Slack's export puts in the line.
		editors := []string{}
		for _, id := range message.CanvasUpdaters {
			if user, ok := carry.users[id]; ok && !strings.Contains(user.ID, ",") {
				if len(editors) == 0 {
					old.User = user.PK
				}
				editors = append(editors, user.ID)
			}
		}
		if len(editors) == 0 || message.CanvasUpdated == "" {
			return
		}
		delete(metadata, "slackbot")
		old.Subtype, old.Text, old.Blocks = canvasUpdateSubtype, "", ""
		canvas := message.CanvasUpdated
		if here, ok := carry.canvasIDs[canvas]; ok {
			canvas = here
		}
		metadata["canvas"], metadata["canvas_title"], metadata["editors"] = canvas, cmp.Or(carry.canvases[message.CanvasUpdated], message.CanvasTitle), strings.Join(editors, ",")
	case (message.Subtype == "huddle_thread" || old.Broadcast && message.Subtype == "thread_broadcast") && message.Room != nil && message.Room.Ended:
		// Only one that is over: one going on is on Slack, not here.
		room := message.Room
		here := func(ids []string) []string {
			list := []string{}
			for _, id := range ids {
				if user, ok := carry.users[id]; ok {
					list = append(list, user.ID)
				}
			}
			return list
		}
		// The conversation it is in, as it is here.
		channels := []string{}
		for _, made := range carry.channels {
			if made.PK == old.Conversation {
				channels = append(channels, made.ID)
				break
			}
		}
		creator := ""
		if user, ok := carry.users[room.CreatedBy]; ok {
			creator = user.ID
		}
		root := message.TS
		if old.ThreadTS != 0 {
			root = message.ThreadTS
		}
		encoded, err := json.Marshal(map[string]any{"id": room.ID, "call_family": "huddle", "name": room.Name, "created_by": creator, "date_start": room.Start,
			"date_end": room.End, "participants": here(room.Participants), "participant_history": here(room.History), "has_ended": true, "channels": channels,
			"thread_root_ts": root})
		if err != nil {
			return
		}
		old.Subtype, old.Text, metadata["room"] = "huddle_thread", callHappened, string(encoded)
	}
}
