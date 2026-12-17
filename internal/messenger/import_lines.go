package messenger

import (
	"encoding/json"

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
// went on.
func (carry *carrier) systemLine(message slackexport.Message, old *store.Old, metadata map[string]string) {
	if message.User == slackbotID && message.Subtype != "slackbot_response" {
		metadata["slackbot"] = "1"
	}
	switch {
	case message.Subtype == "slackbot_response":
		old.Subtype = "slackbot_response"
		metadata["username"] = carry.place.Name
		if icon, _ := teamIcon(carry.place)["image_68"].(string); icon != "" {
			metadata["icon_url"] = icon
		}
	case message.Subtype == "huddle_thread" && message.Room != nil && message.Room.Ended:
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
		encoded, err := json.Marshal(map[string]any{"id": room.ID, "call_family": "huddle", "name": room.Name, "created_by": creator, "date_start": room.Start,
			"date_end": room.End, "participants": here(room.Participants), "participant_history": here(room.History), "has_ended": true, "channels": channels,
			"thread_root_ts": message.TS})
		if err != nil {
			return
		}
		old.Subtype, old.Text, metadata["room"] = "huddle_thread", "A huddle happened", string(encoded)
	}
}
