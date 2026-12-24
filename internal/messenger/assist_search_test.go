package messenger

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// callJSON calls a method with a JSON body, its lists as lists.
func callJSON(t *testing.T, routes http.Handler, who, method string, args map[string]any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(args)
	request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("X-Test-Account", who)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	answer := map[string]any{}
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s: %v: %s", method, err, response.Body)
	}
	return answer
}

// searchContext asks assistant.search.context as someone by a token of an
// app of theirs: the Web API's method is an app's, which a person's own sign-in
// doesn't call.
func searchContext(t *testing.T, routes http.Handler, tokens map[string]string, who string, args map[string]any) map[string]any {
	t.Helper()
	if tokens[who] == "" {
		tokens[who] = mcpPersonToken(t, routes, who)
	}
	return asToken(t, routes, tokens[who], "assistant.search.context", args)
}

// textFile puts a file of someone's in a channel and answers its ID.
func textFile(t *testing.T, routes http.Handler, who, channel, name, body string) string {
	t.Helper()
	got := ok(t, call(t, routes, who, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(body))}), "upload url")
	if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
		t.Fatalf("the bytes: %d %s", status, said)
	}
	id := got["file_id"].(string)
	ok(t, call(t, routes, who, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + id + `"}]`, "channel_id": channel}), "complete")
	return id
}

// TestAssistSearchPages: what is kept to is asked of the search, so a page
// is never empty with more behind it, and every page is told of.
func TestAssistSearchPages(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	tokens := map[string]string{}
	plans := channelOf(t, routes, admin, "plans")
	hush := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hush", "is_private": "true"}), "private")["channel"].(map[string]any)["id"].(string)
	say := func(channel, text string) string {
		return ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": channel, "text": text}), "post")["ts"].(string)
	}
	say(plans, "a contract in the open")
	for at := range 60 {
		say(hush, fmt.Sprintf("contract %d kept quiet", at))
	}
	search := func(args map[string]any) map[string]any {
		return ok(t, searchContext(t, routes, tokens, admin, args), "search")
	}
	texts := func(answer map[string]any) []string {
		said := []string{}
		for _, one := range answer["results"].(map[string]any)["messages"].([]any) {
			said = append(said, one.(map[string]any)["content"].(string))
		}
		return said
	}
	next := func(answer map[string]any) string {
		return answer["response_metadata"].(map[string]any)["next_cursor"].(string)
	}
	// The public one first, behind sixty private ones, and no page after it.
	if got := search(map[string]any{"query": "contract"}); strings.Join(texts(got), "|") != "a contract in the open" || next(got) != "" {
		t.Fatalf("public alone: %v", got)
	}
	// Kinds as a JSON list, as apps write them.
	both := search(map[string]any{"query": "contract", "channel_types": []string{"public_channel", "private_channel"}})
	if len(texts(both)) != 20 || next(both) != "2" {
		t.Fatalf("both kinds: %d %q", len(texts(both)), next(both))
	}
	if got := search(map[string]any{"query": "contract", "channel_types": "public_channel,private_channel", "context_channel_id": plans}); texts(got)[0] != "a contract in the open" {
		t.Fatalf("the channel asked about first: %v", texts(got))
	}
	if got := searchContext(t, routes, tokens, admin, map[string]any{"query": "contract", "context_channel_id": "C404"}); got["error"] != "context_channel_not_found" {
		t.Fatalf("no such channel: %v", got)
	}
	// Files to their end: 20, 20 and 5 — and none of them where only private
	// ones are asked for.
	for at := range 45 {
		textFile(t, routes, admin, plans, fmt.Sprintf("ledger-%d.txt", at), "x")
	}
	sizes, cursor, seen := []int{}, "", map[string]bool{}
	for {
		got := search(map[string]any{"query": "ledger", "content_types": []string{"files"}, "cursor": cursor})
		files := got["results"].(map[string]any)["files"].([]any)
		sizes = append(sizes, len(files))
		for _, one := range files {
			seen[one.(map[string]any)["file_id"].(string)] = true
		}
		if cursor = next(got); cursor == "" {
			break
		}
	}
	if fmt.Sprint(sizes) != "[20 20 5]" || len(seen) != 45 {
		t.Fatalf("the files: %v, %d", sizes, len(seen))
	}
	if got := search(map[string]any{"query": "ledger", "content_types": "files", "channel_types": "private_channel"}); len(got["results"].(map[string]any)["files"].([]any)) != 0 {
		t.Fatalf("a public channel's files among the private: %v", got)
	}
	// The last page that can be read says there is more.
	last := search(map[string]any{"query": "contract", "channel_types": "private_channel", "limit": 1, "cursor": "60"})
	if len(texts(last)) != 1 || next(last) != "" || last["page_limit_reached"] != nil {
		t.Fatalf("the last of them: %v", last)
	}
	for at := range 50 {
		say(hush, fmt.Sprintf("contract %d once more", at))
	}
	last = search(map[string]any{"query": "contract", "channel_types": "private_channel", "limit": 1, "cursor": "100"})
	if len(texts(last)) != 1 || next(last) != "" || last["page_limit_reached"] != true || last["warning"] != "search_page_limit_reached" {
		t.Fatalf("the hundredth page: %v", last)
	}
	// What can't be searched here is said, not passed over.
	if got := search(map[string]any{"query": "contract", "content_types": []string{"messages", "enterprise"}}); got["warning"] != "content_type_search_failed" || len(texts(got)) != 1 {
		t.Fatalf("another company's tools: %v", got)
	}
	if got := searchContext(t, routes, tokens, admin, map[string]any{"query": "contract", "content_types": "songs"}); got["error"] != "invalid_arguments" {
		t.Fatalf("no such content: %v", got)
	}
	// Channels and people by their names.
	if got := search(map[string]any{"query": "hus", "content_types": "channels", "channel_types": "public_channel,private_channel"}); len(got["results"].(map[string]any)["channels"].([]any)) != 1 {
		t.Fatalf("channels: %v", got)
	}
	people := search(map[string]any{"query": "admin", "content_types": "users"})["results"].(map[string]any)["users"].([]any)
	if len(people) != 1 || people[0].(map[string]any)["user_id"] != ids[admin] {
		t.Fatalf("people: %v", people)
	}
	if got := ok(t, searchContext(t, routes, tokens, member, map[string]any{"query": "hus", "content_types": "channels", "channel_types": "private_channel"}), "another's")["results"].(map[string]any)["channels"].([]any); len(got) != 0 {
		t.Fatalf("a private channel found from outside: %v", got)
	}
}

// TestAssistSearchContext: what was said around a message comes with it, in
// its thread when it is in one; clauses take one word each; bots' words and
// channels one isn't in are kept out as asked.
func TestAssistSearchContext(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	tokens := map[string]string{}
	plans := channelOf(t, routes, admin, "plans")
	say := func(text, thread string) string {
		return ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text, "thread_ts": thread}), "post")["ts"].(string)
	}
	for _, text := range []string{"one", "two", "three", "four"} {
		say(text, "")
	}
	parent := say("the banana milkshake", "")
	say("five", "")
	say("a reply before", parent)
	say("a date milkshake instead", parent)
	say("a reply after", parent)
	find := func(args map[string]any) []map[string]any {
		found := []map[string]any{}
		for _, one := range ok(t, searchContext(t, routes, tokens, admin, args), "search")["results"].(map[string]any)["messages"].([]any) {
			found = append(found, one.(map[string]any))
		}
		return found
	}
	around := func(message map[string]any, side string) string {
		said := []string{}
		for _, one := range message["context_messages"].(map[string]any)[side].([]any) {
			said = append(said, one.(map[string]any)["text"].(string))
		}
		return strings.Join(said, "|")
	}
	four := find(map[string]any{"query": "four", "include_context_messages": true})[0]
	if around(four, "before") != "one|two|three" || around(four, "after") != "the banana milkshake|five" {
		t.Fatalf("around it: %q / %q", around(four, "before"), around(four, "after"))
	}
	reply := find(map[string]any{"query": "date", "include_context_messages": true})[0]
	if around(reply, "before") != "the banana milkshake|a reply before" || around(reply, "after") != "a reply after" {
		t.Fatalf("around a reply: %q / %q", around(reply, "before"), around(reply, "after"))
	}
	if reply["context_messages"] == nil || find(map[string]any{"query": "date"})[0]["context_messages"] != nil {
		t.Fatal("context comes only when asked")
	}
	// A list of words is any of them, and every list counts.
	if got := find(map[string]any{"query": "What do we drink?", "term_clauses": []string{"banana date", "milkshake"}}); len(got) != 2 {
		t.Fatalf("clauses: %v", got)
	}
	if got := find(map[string]any{"query": "What do we drink?", "term_clauses": []string{"banana date", "milkshake"}, "modifiers": "is:thread"}); len(got) != 2 {
		t.Fatalf("clauses and a modifier: %v", got)
	}
	// Someone who isn't in the channel finds it, and not among their own.
	for mine, want := range map[bool]int{false: 1, true: 0} {
		got := ok(t, searchContext(t, routes, tokens, member, map[string]any{"query": "banana", "only_my_channels": mine}), "search")["results"].(map[string]any)["messages"].([]any)
		if len(got) != want {
			t.Fatalf("only mine %v: %v", mine, got)
		}
	}
}

// TestSlackMCPKeepsItsWord: each tool does what its arguments say, and says
// what it did and what it couldn't.
func TestSlackMCPKeepsItsWord(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	plans := channelOf(t, routes, admin, "plans")
	for _, text := range []string{"earlier words", "the orchard report", "later words"} {
		ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": text}), "post")
	}
	token := mcpPersonToken(t, routes, member)
	if got := mcpTool(t, routes, token, "slack_search_public", map[string]any{"query": "orchard"}); !strings.Contains(got, "earlier words") || !strings.Contains(got, "later words") {
		t.Fatalf("with what was said around: %s", got)
	}
	if got := mcpTool(t, routes, token, "slack_search_public", map[string]any{"query": "orchard", "max_context_length": 4}); !strings.Contains(got, "earl…") || strings.Contains(got, "earlier") {
		t.Fatalf("cut as asked: %s", got)
	}
	if got := mcpTool(t, routes, token, "slack_search_public", map[string]any{"query": "orchard", "include_context": false}); strings.Contains(got, "earlier words") {
		t.Fatalf("without: %s", got)
	}
	if got := mcpTool(t, routes, token, "slack_search_public", map[string]any{"query": "orchard", "only_my_channels": true}); !strings.Contains(got, "No results found.") {
		t.Fatalf("a channel they aren't in: %s", got)
	}
	// A file's words, a part at a time when they are many.
	short := textFile(t, routes, admin, plans, "memo.txt", strings.Repeat("memo ", 20))
	if got := mcpTool(t, routes, token, "slack_read_file", map[string]any{"file_id": short}); !strings.Contains(got, strings.Repeat("memo ", 19)) || strings.Contains(got, "There is more") {
		t.Fatalf("a short file: %s", got)
	}
	words := strings.Repeat("가나다라 ", 8000) + "the very end"
	long := textFile(t, routes, admin, plans, "long.txt", words)
	first := mcpTool(t, routes, token, "slack_read_file", map[string]any{"file_id": long})
	_, cursor, more := strings.Cut(first, "There is more: call again with the cursor: `")
	if !more || !strings.Contains(first, "Size: "+strconv.Itoa(len(words))+" Bytes") || strings.Contains(first, "the very end") || strings.Contains(first, "�") {
		t.Fatalf("a long file's first part: …%s", first[max(len(first)-200, 0):])
	}
	second := mcpTool(t, routes, token, "slack_read_file", map[string]any{"file_id": long, "cursor": strings.TrimSuffix(strings.TrimSpace(cursor), "`")})
	if !strings.Contains(second, "the very end") || strings.Contains(second, "There is more") || strings.Contains(second, "�") {
		t.Fatalf("its rest: …%s", second[max(len(second)-200, 0):])
	}
	picture := textFile(t, routes, admin, plans, "pic.png", "\x89PNG\r\n\x1a\n\x00synthetic")
	if got := mcpTool(t, routes, token, "slack_read_file", map[string]any{"file_id": picture}); !strings.Contains(got, "isn't plain text") {
		t.Fatalf("a picture: %s", got)
	}
	// A channel is made whoever can't be added to it, and both are said.
	made := mcpTool(t, routes, token, "slack_create_conversation", map[string]any{"channel_name": "orchard", "user_ids": []string{ids[admin], "U404", ids[member]}})
	if !strings.Contains(made, `Name: orchard\nMembers invited: 2`) || !strings.Contains(made, "Could not add: U404 (user_not_found)") {
		t.Fatalf("made, with one who isn't: %s", made)
	}
	if got := mcpTool(t, routes, token, "slack_create_conversation", map[string]any{"channel_name": "lone", "user_ids": []string{"U404"}}); !strings.Contains(got, `Name: lone\nMembers invited: 1`) || !strings.Contains(got, "user_not_found") {
		t.Fatalf("made, with nobody added: %s", got)
	}
}
