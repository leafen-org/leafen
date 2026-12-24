package messenger

import (
	"context"
	"encoding/json"
	"reflect"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A message's metadata, as the Web API's: an event's type and payload kept
// beside its words, and told to the apps that hear of it.

// metadataArg is the metadata a call gives a message — its event_type and
// event_payload, as JSON —: "" for an empty one ({}), which takes a
// message's away as it is changed; given is false for none, which keeps it.
func metadataArg(call *slackapi.Call) (event string, given bool, err error) {
	said := struct {
		Type    string          `json:"event_type"`
		Payload json.RawMessage `json:"event_payload"`
	}{}
	if given, err = structured(call, "metadata", &said); err != nil {
		return "", false, slackapi.Refuse("invalid_metadata_format")
	} else if !given || said.Type == "" && len(said.Payload) == 0 {
		return "", given, nil
	} else if said.Type == "" || len(said.Payload) == 0 {
		return "", false, slackapi.Refuse("invalid_metadata_format")
	}
	raw, err := json.Marshal(said)
	if err != nil || len(raw) > 16<<10 {
		return "", false, slackapi.Refuse("metadata_too_large")
	}
	return string(raw), true, nil
}

// withEvent is a message's kept metadata with the event it tells put in
// place of its own, or taken away for "".
func withEvent(kept, event string) string {
	all := map[string]string{}
	if kept != "" && json.Unmarshal([]byte(kept), &all) != nil {
		all = map[string]string{}
	}
	if event == "" {
		delete(all, "event")
	} else {
		all["event"] = event
	}
	if len(all) == 0 {
		return ""
	}
	raw, _ := json.Marshal(all)
	return string(raw)
}

// metadataEvent is a message's metadata as it is told: its event_type and
// event_payload, nil for none.
func metadataEvent(object map[string]any) map[string]any {
	var raw []byte
	switch given := object["metadata"].(type) {
	case json.RawMessage:
		raw = given
	case map[string]any:
		return given
	}
	found := map[string]any{}
	if len(raw) == 0 || json.Unmarshal(raw, &found) != nil {
		return nil
	}
	return found
}

// tellMetadata tells the apps that hear of a message's metadata what became
// of it, as Slack's message_metadata_posted, _updated and _deleted: put on a
// message, changed by an edit, or gone with the message or an edit. now is
// the message as it stands (nil once deleted), before as it was (nil for a
// new one).
func (w *web) tellMetadata(ctx context.Context, me caller, channel store.Channel, now, before map[string]any) {
	current, previous := metadataEvent(now), metadataEvent(before)
	kind := ""
	switch {
	case current != nil && previous == nil:
		kind = "message_metadata_posted"
	case current != nil && !reflect.DeepEqual(current, previous):
		kind = "message_metadata_updated"
	case current == nil && previous != nil:
		kind = "message_metadata_deleted"
	default:
		return
	}
	source := now
	if source == nil {
		source = before
	}
	at := store.TS(w.now().UnixMicro())
	event := realtime.Event{"type": kind, "team_id": me.workspace.ID, "channel_id": channel.ID, "message_ts": source["ts"], "event_ts": at}
	if user, ok := source["user"]; ok {
		event["user_id"] = user
	}
	if bot, _ := source["bot_id"].(string); bot != "" {
		event["bot_id"] = bot
		if installation, err := me.data.InstallationOfBot(ctx, bot); err == nil {
			event["app_id"] = installation.App
		}
	}
	if current != nil {
		event["metadata"] = current
	}
	if kind != "message_metadata_posted" {
		event["previous_metadata"] = previous
	}
	if kind == "message_metadata_deleted" {
		event["deleted_ts"] = at
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, event)
	}
}
