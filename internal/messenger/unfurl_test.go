package messenger

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A posted message's links get previews a moment later, as the Web API's unfurl
// attachments on it — a page with neither a picture nor an icon and one that
// fails get none — and its writer alone removes one, which an edit does not
// bring back.
func TestLinkPreviews(t *testing.T) {
	routes, service := serverWith(t)
	service.UseLinkPreviews(func(_ context.Context, _ string, link string) (LinkPreview, error) {
		switch link {
		case "https://example.org/plan":
			return LinkPreview{URL: link, Title: "The plan", Description: "What we do next", ImageURL: "https://example.org/plan.png"}, nil
		case "https://example.org/fails":
			return LinkPreview{}, errors.New("unreachable")
		}
		// Words alone, as a page with no tags of its own reads (example.com).
		return LinkPreview{URL: link, Title: "Bare page", Description: "Its first paragraph"}, nil
	})
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")
	text := "See <https://example.org/plan> and <https://example.org/bare|bare> and <https://example.org/fails>"
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post")["ts"].(string)
	previews := func() []any {
		for wait := 0; wait < 100; wait++ {
			message := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
			if attachments, ok := message["attachments"].([]any); ok {
				return attachments
			}
			time.Sleep(20 * time.Millisecond)
		}
		return nil
	}
	cards := previews()
	if len(cards) != 1 {
		t.Fatalf("previews: %v", cards)
	}
	card := cards[0].(map[string]any)
	if card["from_url"] != "https://example.org/plan" || card["title"] != "The plan" || card["text"] != "What we do next" ||
		card["service_name"] != "example.org" || card["thumb_url"] != "https://example.org/plan.png" || card["id"] != float64(1) {
		t.Fatalf("the preview: %v", card)
	}
	if got := call(t, routes, member, "chat.deleteAttachment", map[string]string{"channel": plans, "ts": ts, "attachment": "1"}); got["error"] != "cant_update_message" {
		t.Fatalf("someone else removed it: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.deleteAttachment", map[string]string{"channel": plans, "ts": ts, "attachment": "1"}), "remove")
	ok(t, call(t, routes, admin, "chat.update", map[string]string{"channel": plans, "ts": ts, "text": text + " again"}), "edit")
	time.Sleep(200 * time.Millisecond)
	message := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)[0].(map[string]any)
	if message["attachments"] != nil {
		t.Fatalf("a removed preview came back: %v", message["attachments"])
	}
	if got := messageLinks("x <https://a.test/1> <https://a.test/2> <https://a.test/3> <https://a.test/4> <https://a.test/5> <https://a.test/6> <https://a.test/1>", ""); len(got) != maxUnfurls {
		t.Fatalf("links read: %v", got)
	}
	blocks := `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"https://b.test/x"},{"type":"text","text":" and "},{"type":"link","url":"mailto:x@b.test"}]}]}]`
	if got := messageLinks("", blocks); len(got) != 1 || got[0] != "https://b.test/x" {
		t.Fatalf("links in rich text: %v", got)
	}
}
