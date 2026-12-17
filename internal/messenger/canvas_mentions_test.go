package messenger

import (
	"testing"
	"time"
)

// A bot named in a channel canvas's words hears Slack's document_mention
// once, with the canvas, the section and who named it; editing elsewhere
// in the canvas tells it nothing again.
func TestDocumentMention(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "plans")
	_, token, own := installedBot(t, routes, admin)
	botUser := ok(t, asToken(t, routes, token, "auth.test", nil), "auth.test as the bot")["user_id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": botUser}), "invite the bot")
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	made := ok(t, call(t, routes, admin, "conversations.canvases.create", map[string]string{"channel_id": channel,
		"document_content": `{"type":"markdown","markdown":"# Plans"}`}), "create")["canvas_id"].(string)
	ok(t, call(t, routes, admin, "canvases.edit", map[string]string{"canvas_id": made,
		"changes": `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"Hey <@` + botUser + `> look"}}]`}), "edit")
	heard := func() map[string]any {
		deadline := time.After(6 * time.Second)
		for {
			select {
			case told := <-listening.told:
				payload, _ := told["payload"].(map[string]any)
				if event, _ := payload["event"].(map[string]any); event["subtype"] == "document_mention" {
					return event
				}
			case <-deadline:
				return nil
			}
		}
	}
	event := heard()
	if event == nil {
		t.Fatal("never heard document_mention")
	}
	mention, _ := event["document_mention"].(map[string]any)
	if event["type"] != "app_mention" || event["user"] != ids[admin] || event["channel"] != channel || mention["file_id"] != made || mention["section_id"] == "" {
		t.Fatalf("document_mention: %v", event)
	}
	ok(t, call(t, routes, admin, "canvases.edit", map[string]string{"canvas_id": made,
		"changes": `[{"operation":"insert_at_end","document_content":{"type":"markdown","markdown":"Another line"}}]`}), "edit again")
	if again := heard(); again != nil {
		t.Fatalf("told again: %v", again)
	}
}
