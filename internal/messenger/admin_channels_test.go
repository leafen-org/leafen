package messenger

import (
	"archive/zip"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// TestAdminChannels has an administrator look after channels they aren't in,
// say who may post in one, and delete one for good.
func TestAdminChannels(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	secret := ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	if got := call(t, routes, member, "admin.conversations.search", nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member searches them all: %v", got)
	}
	found := ok(t, call(t, routes, admin, "admin.conversations.search", map[string]string{"query": "sec"}), "search")["conversations"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["is_private"] != true || found[0].(map[string]any)["member_count"] != float64(1) {
		t.Fatalf("the search: %v", found)
	}
	if got := call(t, routes, admin, "conversations.history", map[string]string{"channel": secret}); got["ok"] == true {
		t.Fatalf("an administrator outside it reads a private channel: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.conversations.rename", map[string]string{"channel_id": secret, "name": "quiet"}), "rename")
	if got := ok(t, call(t, routes, member, "conversations.info", map[string]string{"channel": secret}), "info")["channel"].(map[string]any)["name"]; got != "quiet" {
		t.Fatalf("its name: %v", got)
	}

	// Who may post, and answer.
	news := channelOf(t, routes, admin, "news")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": news}), "join")
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": news, "prefs": `{"who_can_post":"type:admin"}`}), "administrators alone")
	first := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": news, "text": "news"}), "an administrator posts")["ts"].(string)
	if got := call(t, routes, member, "chat.postMessage", map[string]string{"channel": news, "text": "me too"}); got["error"] != "restricted_action_thread_only_channel" {
		t.Fatalf("a member posts: %v", got)
	}
	if got := call(t, routes, member, "chat.scheduleMessage", map[string]string{"channel": news, "text": "later", "post_at": "4102444800"}); got["error"] != "restricted_action_thread_only_channel" {
		t.Fatalf("a member posts later: %v", got)
	}
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": news, "text": "an answer", "thread_ts": first}), "a member answers")
	if rules := ok(t, call(t, routes, member, "conversations.rules", map[string]string{"channel": news}), "rules"); rules["may_post"] != false || rules["may_thread"] != true {
		t.Fatalf("what a member may: %v", rules)
	}
	ok(t, call(t, routes, admin, "admin.conversations.setConversationPrefs", map[string]string{"channel_id": news, "prefs": `{"who_can_post":{"type":["admin"],"user":["` + ids[member] + `"]},"can_thread":{"type":["admin"]}}`}), "and one more")
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": news, "text": "me too"}), "the one more posts")
	if got := call(t, routes, member, "chat.postMessage", map[string]string{"channel": news, "text": "an answer", "thread_ts": first}); got["error"] != "restricted_action_non_threadable_channel" {
		t.Fatalf("a member answers where administrators alone do: %v", got)
	}

	// Deleted, nobody finds it, its name is free and its words go.
	ok(t, call(t, routes, admin, "admin.conversations.delete", map[string]string{"channel_id": news}), "delete")
	if got := call(t, routes, member, "conversations.history", map[string]string{"channel": news}); got["ok"] == true {
		t.Fatalf("a deleted channel is read: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.create", map[string]string{"name": "news"}), "its name again")
	service.web.keepRules(t.Context())
	var gone int64
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) (err error) {
		gone, err = writer.ConversationNumber(news)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if left, err := service.Data().OutdatedIn(t.Context(), gone, math.MaxInt64, 10); err != nil || len(left) != 0 {
		t.Fatalf("what is left of it: %v %v", left, err)
	}
}

func workspaceOf(t *testing.T, service *Service) store.Workspace {
	t.Helper()
	workspaces, err := service.Data().Workspaces(t.Context())
	if err != nil || len(workspaces) != 1 {
		t.Fatalf("the workspace: %v %v", workspaces, err)
	}
	return workspaces[0]
}

// TestLegalHold keeps what someone under a hold wrote as it was, whatever
// they and the workspace's rules do, until the hold is released.
func TestLegalHold(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	plans := channelOf(t, routes, member, "plans")
	ok(t, call(t, routes, third, "conversations.join", map[string]string{"channel": plans}), "join")
	say := func(who, text string) string {
		t.Helper()
		return ok(t, call(t, routes, who, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post")["ts"].(string)
	}
	kept := func() string {
		t.Helper()
		channel, err := service.Data().AnyChannel(t.Context(), 0, workspaceOf(t, service).Org, plans)
		if err != nil {
			t.Fatal(err)
		}
		editions, err := service.Data().Editions(t.Context(), channel.PK, 0, 1<<62)
		if err != nil {
			t.Fatal(err)
		}
		words := []string{}
		for _, list := range editions {
			for _, one := range list {
				words = append(words, one.Text)
			}
		}
		return strings.Join(words, "|")
	}
	before := say(member, "before any hold")
	ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": before}), "delete")
	if got := kept(); got != "" {
		t.Fatalf("what a message said is kept though no hold asks: %q", got)
	}
	if got := call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case"}); got["error"] != "invalid_arguments" {
		t.Fatalf("a hold over nothing: %v", got)
	}
	hold := ok(t, call(t, routes, admin, "admin.legalHolds.create", map[string]string{"name": "Case", "users": ids[member]}), "hold")["hold_id"].(string)
	held := say(member, "held words")
	ok(t, call(t, routes, member, "chat.delete", map[string]string{"channel": plans, "ts": held}), "delete")
	if got := kept(); got != "held words" {
		t.Fatalf("what the hold keeps: %q", got)
	}
	for _, one := range ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": plans}), "history")["messages"].([]any) {
		if text, _ := one.(map[string]any)["text"].(string); strings.Contains(text, "held") {
			t.Fatalf("what was deleted is seen: %v", one)
		}
	}
	// Gathered for the case: a direct message, and what was deleted.
	direct := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": ids[third]}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, third, "chat.postMessage", map[string]string{"channel": direct, "text": "between us"}), "direct")
	if got := call(t, routes, member, "admin.discovery.create", map[string]string{"users": ids[member]}); got["error"] != "not_an_admin" {
		t.Fatalf("a member gathers: %v", got)
	}
	link := ok(t, call(t, routes, admin, "admin.discovery.create", map[string]string{"users": ids[member]}), "gather")["export"].(map[string]any)["download_url"].(string)
	_, _, body := raw(t, routes, "GET", link, "")
	gathered := unzipped(t, body)
	if !strings.Contains(gathered, "held words") || !strings.Contains(gathered, "between us") || !strings.Contains(gathered, "said_before") {
		t.Fatalf("what was gathered: %s", gathered)
	}
	if status, _, _ := raw(t, routes, "GET", strings.Replace(link, "sig=", "sig=x", 1), ""); status != 403 {
		t.Fatalf("a link changed opens: %d", status)
	}
	// Its time over, the rules would take what isn't held.
	old := say(member, "old and held")
	service.web.now = func() time.Time { return time.Now().Add(40 * 24 * time.Hour) }
	ok(t, call(t, routes, admin, "admin.conversations.setCustomRetention", map[string]string{"channel_id": plans, "duration_days": "30"}), "thirty days")
	service.web.keepRules(t.Context())
	shown := func() string {
		return manifestText(ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans}), "history")["messages"])
	}
	if !strings.Contains(shown(), "old and held") {
		t.Fatalf("the rules took what is held (%s)", old)
	}
	ok(t, call(t, routes, admin, "admin.legalHolds.release", map[string]string{"hold_id": hold}), "release")
	service.web.keepRules(t.Context())
	if strings.Contains(shown(), "old and held") || kept() != "" {
		t.Fatalf("kept though no hold does: %q, %s", kept(), shown())
	}
}

// TestBarrier keeps two groups' people from speaking between themselves,
// and from nothing else.
func TestBarrier(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	group := func(name, who string) string {
		t.Helper()
		return ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": name, "handle": strings.ToLower(name), "users": ids[who]}), "group")["usergroup"].(map[string]any)["id"].(string)
	}
	traders, advisers := group("Traders", member), group("Advisers", third)
	before := ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": ids[third]}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": before, "text": "hello"}), "before")
	barrier := ok(t, call(t, routes, admin, "admin.barriers.create", map[string]string{"primary_usergroup_id": traders, "barriered_from_usergroup_ids": advisers, "restricted_subjects": "im,mpim,call"}), "barrier")["barrier"].(map[string]any)["id"].(string)
	for _, one := range []struct {
		who, method string
		args        map[string]string
	}{{member, "chat.postMessage", map[string]string{"channel": before, "text": "again"}}, {third, "huddles.join", map[string]string{"channel": before}}, {member, "conversations.open", map[string]string{"users": ids[third] + "," + ids[admin]}}} {
		if got := call(t, routes, one.who, one.method, one.args); got["error"] != "restricted_by_information_barrier" {
			t.Fatalf("%s across the barrier: %v", one.method, got)
		}
	}
	if got := ok(t, call(t, routes, third, "conversations.history", map[string]string{"channel": before}), "history")["messages"].([]any); len(got) != 1 {
		t.Fatalf("what was said before: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.open", map[string]string{"users": ids[admin]}), "open with someone else")
	ok(t, call(t, routes, admin, "admin.barriers.delete", map[string]string{"barrier_id": barrier}), "delete")
	ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": before, "text": "again"}), "after")
}

// unzipped is the words of every file in an archive.
func unzipped(t *testing.T, body string) string {
	t.Helper()
	archive, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Builder{}
	for _, file := range archive.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(&all, reader); err != nil {
			t.Fatal(err)
		}
		_ = reader.Close()
	}
	return all.String()
}
