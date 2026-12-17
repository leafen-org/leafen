package messenger

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// three is a workspace of three people in one channel, with a way to see
// what one of them hasn't read.
type three struct {
	t            *testing.T
	methods      *web
	handler      http.Handler
	call         func(who, method string, args map[string]string) map[string]any
	a, b, c      string
	ids          map[string]string
	plans        string
	unread, news func(who string) int
}

func threePeople(t *testing.T) three {
	t.Helper()
	routes, service := serverWith(t)
	one := three{t: t, a: "admin00000000001", b: "member0000000002", c: "third00000000003", ids: map[string]string{}, handler: routes}
	one.call = func(who, method string, args map[string]string) map[string]any {
		t.Helper()
		return ok(t, call(t, routes, who, method, args), method)
	}
	one.call(one.a, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"})
	for _, who := range []string{one.a, one.b, one.c} {
		one.call(who, "team.info", nil)
		one.ids[who] = one.call(who, "auth.test", nil)["user_id"].(string)
	}
	one.plans = one.call(one.a, "conversations.create", map[string]string{"name": "plans"})["channel"].(map[string]any)["id"].(string)
	one.call(one.a, "conversations.invite", map[string]string{"channel": one.plans, "users": one.ids[one.b] + "," + one.ids[one.c]})
	one.methods = service.canvases.web
	one.unread = func(who string) int {
		t.Helper()
		for _, channel := range one.call(who, "client.counts", nil)["channels"].([]any) {
			if found := channel.(map[string]any); found["id"] == one.plans {
				if found["has_unreads"] == true {
					return 1
				}
			}
		}
		return 0
	}
	one.news = func(who string) int {
		t.Helper()
		return int(one.call(who, "activity.feed", map[string]string{"limit": "1"})["unread_count"].(float64))
	}
	return one
}

func blocksJSON(t *testing.T, blocks any) string {
	t.Helper()
	text, err := json.Marshal(blocks)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func (one three) post(who, text, thread string) string {
	one.t.Helper()
	return one.call(who, "chat.postMessage", map[string]string{"channel": one.plans, "text": text, "thread_ts": thread})["ts"].(string)
}

// What a person sends marks read nothing they haven't seen: a forward, a
// reply in a thread and a message sent at a set time leave the channel's
// unread messages and who called on them as they were; with nothing unread
// before it, one's own message isn't unread either.
func TestOwnMessagesReadNothingElse(t *testing.T) {
	one := threePeople(t)
	one.call(one.b, "conversations.mark", map[string]string{"channel": one.plans, "ts": one.post(one.a, "first", "")})
	one.post(one.b, "mine", "")
	if one.unread(one.b) != 0 {
		t.Fatal("one's own message is unread")
	}
	before := one.news(one.b)
	parent := one.post(one.a, "see this <@"+one.ids[one.b]+">", "")
	if one.unread(one.b) != 1 || one.news(one.b) != before+1 {
		t.Fatalf("called on: unread %d, news %d of %d", one.unread(one.b), one.news(one.b), before)
	}
	one.post(one.b, "a reply from elsewhere", parent)
	one.call(one.b, "chat.scheduleMessage", map[string]string{"channel": one.plans, "text": "in the morning", "post_at": strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)})
	one.methods.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	one.methods.sendDue(context.Background())
	if one.unread(one.b) != 1 || one.news(one.b) != before+1 {
		t.Fatalf("after their own messages: unread %d, news %d of %d", one.unread(one.b), one.news(one.b), before)
	}
}

// An item of one's activity goes with what it is about: a to-do's reminder
// with the to-do, a thread's when its last reply is deleted — and turns to
// the reply before while there is one.
func TestActivityFollowsItsSource(t *testing.T) {
	one := threePeople(t)
	todo := one.call(one.b, "todos.create", map[string]string{"title": "synthetic", "date_due": strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10)})["todo"].(map[string]any)["id"].(string)
	before := one.news(one.b)
	one.methods.now = func() time.Time { return time.Now().Add(time.Hour) }
	one.methods.remindDue(context.Background())
	if one.news(one.b) != before+1 {
		t.Fatalf("no reminder: %d of %d", one.news(one.b), before)
	}
	one.call(one.b, "todos.remove", map[string]string{"todo_id": todo})
	if one.news(one.b) != before {
		t.Fatalf("a removed to-do still calls: %d of %d", one.news(one.b), before)
	}
	parent := one.post(one.b, "a question", "")
	first, second := one.post(one.a, "one", parent), one.post(one.c, "two", parent)
	if one.news(one.b) != before+1 {
		t.Fatalf("the thread: %d of %d", one.news(one.b), before)
	}
	one.call(one.c, "chat.delete", map[string]string{"channel": one.plans, "ts": second})
	if one.news(one.b) != before+1 {
		t.Fatalf("the newest reply deleted took the others' news along: %d of %d", one.news(one.b), before)
	}
	one.call(one.a, "chat.delete", map[string]string{"channel": one.plans, "ts": first})
	if one.news(one.b) != before {
		t.Fatalf("every reply deleted: %d of %d", one.news(one.b), before)
	}
}

// Only a message that stands in the conversation has a thread: naming a
// reply, or nothing there, is refused whichever way it is posted, and the
// reply stays in its thread. A scheduled reply whose thread is gone comes
// back as a draft, beside the one left there.
func TestThreadsHaveOneParent(t *testing.T) {
	one := threePeople(t)
	parent := one.post(one.a, "a question", "")
	reply := one.post(one.b, "an answer", parent)
	later := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	for _, thread := range []string{reply, "1700000000.000001"} {
		for method, args := range map[string]map[string]string{
			"chat.postMessage":     {"text": "x"},
			"chat.scheduleMessage": {"text": "x", "post_at": later},
		} {
			args["channel"], args["thread_ts"] = one.plans, thread
			if answer := call(t, one.handler, one.c, method, args); answer["error"] != "thread_not_found" {
				t.Fatalf("%s in %s: %v", method, thread, answer)
			}
		}
	}
	if replies := one.call(one.a, "conversations.replies", map[string]string{"channel": one.plans, "ts": parent})["messages"].([]any); len(replies) != 2 {
		t.Fatalf("the thread: %v", replies)
	}
	one.call(one.c, "drafts.create", map[string]string{"destinations": `[{"channel_id":"` + one.plans + `"}]`, "text": "left here"})
	one.call(one.c, "chat.scheduleMessage", map[string]string{"channel": one.plans, "text": "to send", "post_at": later, "thread_ts": parent})
	data := one.methods.service.Data()
	if _, err := data.DB().Exec(`UPDATE scheduled_messages SET thread_ts = 5 WHERE text = 'to send'`); err != nil {
		t.Fatal(err)
	}
	one.methods.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	one.methods.sendDue(context.Background())
	drafts := one.call(one.c, "drafts.list", nil)["drafts"].([]any)
	if len(drafts) != 1 || drafts[0].(map[string]any)["text"] != "left here\nto send" {
		t.Fatalf("the drafts: %v", drafts)
	}
	if waiting := one.call(one.c, "chat.scheduledMessages.list", nil)["scheduled_messages"].([]any); len(waiting) != 0 {
		t.Fatalf("still scheduled: %v", waiting)
	}
}

// Words moved to where a draft is join it.
func TestDraftsJoin(t *testing.T) {
	one := threePeople(t)
	keep := func(text, blocks, join string) {
		t.Helper()
		one.call(one.b, "drafts.create", map[string]string{"destinations": `[{"channel_id":"` + one.plans + `"}]`, "text": text, "blocks": blocks, "join": join})
	}
	keep("first words", "", "")
	keep("second", `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"second","style":{"bold":true}}]}]}]`, "true")
	draft := one.call(one.b, "drafts.list", nil)["drafts"].([]any)[0].(map[string]any)
	if draft["text"] != "first words\nsecond" || !strings.Contains(blocksJSON(t, draft["blocks"]), `"first words"`) || !strings.Contains(blocksJSON(t, draft["blocks"]), `"bold":true`) {
		t.Fatalf("joined: %v", draft)
	}
	keep("typed on", "", "")
	if draft := one.call(one.b, "drafts.list", nil)["drafts"].([]any)[0].(map[string]any); draft["text"] != "typed on" {
		t.Fatalf("the box's own saving: %v", draft)
	}
}
