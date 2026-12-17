package messenger

import (
	"archive/zip"
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// packedExport is a small workspace's export as Slack makes them: Ada and Mo,
// who have accounts here, Pat, who has none, and a bot.
func packedExport(t *testing.T, more map[string]string) string {
	t.Helper()
	parts := map[string]string{
		"users.json": `[
			{"id":"U01ADA","team_id":"T01OLD","name":"ada","profile":{"real_name":"Ada Old","email":"ada@example.com"}},
			{"id":"U02MO","team_id":"T01OLD","name":"mo","profile":{"real_name":"Mo Old","email":"someone@example.com"}},
			{"id":"U03PAT","team_id":"T01OLD","name":"pat","profile":{"real_name":"Pat Left","email":"pat@example.com"}},
			{"id":"U04BOT","team_id":"T01OLD","name":"buildbot","is_bot":true,"profile":{"real_name":"Build Bot","bot_id":"B01BUILD"}}]`,
		"channels.json": `[
			{"id":"C01GEN","name":"general","created":1600000000,"creator":"U01ADA","is_general":true,"members":["U01ADA","U02MO","U03PAT"],"topic":{"value":""},"purpose":{"value":""}},
			{"id":"C02OPS","name":"ops","created":1600000100,"creator":"U03PAT","members":["U01ADA","U03PAT"],"topic":{"value":"Ask <@U03PAT>","creator":"U03PAT"},"purpose":{"value":"Keeping it up"},"pins":[{"id":"1700000000.000100","type":"C","user":"U01ADA"}]}]`,
		"groups.json":             `[{"id":"G01SEC","name":"secret","created":1600000200,"creator":"U03PAT","members":["U03PAT"]}]`,
		"dms.json":                `[{"id":"D01PAT","created":1600000300,"members":["U01ADA","U03PAT"]}]`,
		"general/2023-11-14.json": `[{"type":"message","user":"U02MO","text":"The old general","ts":"1700000000.000200"}]`,
		"ops/2023-11-14.json": `[
			{"type":"message","user":"U03PAT","text":"<@U01ADA> the disk in <#C01GEN|general> is full: <https://old.slack.com/archives/C01GEN/p1700000000000200>","ts":"1700000000.000100","thread_ts":"1700000000.000100","reply_count":2,
				"reactions":[{"name":"eyes","users":["U01ADA","U02MO"],"count":2}],"edited":{"user":"U03PAT","ts":"1700000005.000000"},
				"blocks":[{"type":"rich_text","block_id":"a1","elements":[{"type":"rich_text_section","elements":[{"type":"user","user_id":"U01ADA"},{"type":"text","text":" the disk is full"}]}]}]},
			{"type":"message","subtype":"bot_message","bot_id":"B01BUILD","username":"Build","text":"Build 7 passed","ts":"1700000100.000100"}]`,
		"ops/2023-11-15.json": `[
			{"type":"message","user":"U01ADA","text":"Emptied it","ts":"1700090000.000100","thread_ts":"1700000000.000100"},
			{"type":"message","user":"U03PAT","text":"Thanks!","ts":"1700090001.000100","thread_ts":"1700000000.000100"},
			{"type":"message","user":"U01ADA","text":"A reply to what was deleted","ts":"1700090002.000100","thread_ts":"1699000000.000100"},
			{"type":"message","user":"U01ADA","text":"See the report","ts":"1700090003.000100","files":[{"id":"F01REP","name":"report.txt","title":"Report","mimetype":"text/plain","filetype":"text","user":"U01ADA","size":5,"created":1700090003,"url_private_download":"https://files.slack.com/files-pri/T01OLD-F01REP/download/report.txt?t=xoxe-synthetic"}]}]`,
		"secret/2023-11-14.json": `[{"type":"message","user":"U03PAT","text":"Nobody here may read this","ts":"1700000000.000300"}]`,
		"D01PAT/2023-11-14.json": `[{"type":"message","user":"U03PAT","text":"Between us","ts":"1700000000.000400"}]`,
	}
	for name, part := range more {
		parts[name] = part
	}
	var packed bytes.Buffer
	archive := zip.NewWriter(&packed)
	for name, part := range parts {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.String()
}

// TestImport brings a Slack export in: its people as who they are here, or
// names; its channels into those here or as new ones under the IDs they
// had; its messages at their own times, their threads, reactions, pins and
// what they name with them; nothing twice when a later export comes; and
// what someone wrote given to them once they are here.
func TestImport(t *testing.T) {
	routes, service, ids := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	now := ok(t, call(t, routes, admin, "conversations.list", nil), "list")["channels"].([]any)
	general := now[0].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": general, "text": "Written here, the disk is fine"}), "post")

	open := func(body string) map[string]any {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "export.zip", "length": strconv.Itoa(len(body))}), "upload url")
		if status, _, said := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("the bytes: %d %s", status, said)
		}
		return call(t, routes, admin, "imports.open", map[string]string{"upload_id": got["file_id"].(string)})
	}
	if got := open("not a zip"); got["error"] != "not_an_export" {
		t.Fatalf("a file that is no export: %v", got)
	}
	opened := ok(t, open(packedExport(t, nil)), "imports.open")["import"].(map[string]any)
	id, plan := opened["id"].(string), opened["plan"].(map[string]any)
	if len(plan["people"].([]any)) != 4 || len(plan["channels"].([]any)) != 4 {
		t.Fatalf("what there is to bring: %v", plan)
	}
	for _, one := range plan["channels"].([]any) {
		if channel := one.(map[string]any); channel["id"] == "C01GEN" && channel["into"] != general {
			t.Fatalf("the general channel goes elsewhere: %v", channel)
		}
	}
	if got := call(t, routes, member, "imports.start", map[string]string{"import_id": id}); got["error"] != "not_an_admin" {
		t.Fatalf("a member brings a workspace in: %v", got)
	}
	run := func(id string) map[string]any {
		t.Helper()
		ok(t, call(t, routes, admin, "imports.start", map[string]string{"import_id": id, "files": "false", "people": `{"U01ADA":"` + ids[admin] + `","U02MO":"` + ids[member] + `"}`}), "imports.start")
		var info map[string]any
		until(t, "the import", func() bool {
			info = ok(t, call(t, routes, admin, "imports.info", map[string]string{"import_id": id}), "imports.info")["import"].(map[string]any)
			return info["status"] != "running"
		})
		if info["status"] != "completed" {
			t.Fatalf("the import: %v", info)
		}
		return info["plan"].(map[string]any)
	}
	if brought := run(id); brought["messages"] != 8.0 {
		t.Fatalf("messages brought: %v", brought["messages"])
	}

	// The channel under the ID it had, its messages as they were.
	ops := ok(t, call(t, routes, admin, "conversations.info", map[string]string{"channel": "C02OPS"}), "info")["channel"].(map[string]any)
	if ops["name"] != "ops" || ops["topic"].(map[string]any)["value"] != "Ask <@U03PAT>" || ops["is_member"] != true {
		t.Fatalf("the channel: %v", ops)
	}
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": "C02OPS"}), "history")["messages"].([]any)
	first := history[len(history)-1].(map[string]any)
	// The parent of a reply that came without it stands first, deleted.
	if first["subtype"] == "tombstone" || first["text"] == "" {
		first = history[len(history)-2].(map[string]any)
	}
	if first["ts"] != "1700000000.000100" || first["user"] != "U03PAT" || first["reply_count"] != 2.0 || first["edited"] == nil {
		t.Fatalf("a message brought over: %v", first)
	}
	if text := first["text"].(string); !strings.Contains(text, "<@"+ids[admin]+">") || !strings.Contains(text, "<#"+general+"|general>") || !strings.Contains(text, "/messenger/archives/"+general+"/p1700000000000200") {
		t.Fatalf("what it names: %s", text)
	}
	if reactions := first["reactions"].([]any); len(reactions) != 1 || reactions[0].(map[string]any)["count"] != 2.0 {
		t.Fatalf("its reactions: %v", reactions)
	}
	replies := ok(t, call(t, routes, admin, "conversations.replies", map[string]string{"channel": "C02OPS", "ts": "1700000000.000100"}), "replies")["messages"].([]any)
	if len(replies) != 3 {
		t.Fatalf("its thread: %v", replies)
	}
	if pins := ok(t, call(t, routes, admin, "pins.list", map[string]string{"channel": "C02OPS"}), "pins")["items"].([]any); len(pins) != 1 {
		t.Fatalf("its pins: %v", pins)
	}
	if got := call(t, routes, admin, "conversations.info", map[string]string{"channel": "G01SEC"}); got["ok"] == true {
		t.Fatalf("a private channel nobody here was in: %v", got)
	}
	if texts := textsIn(t, routes, member, general); !has(texts, "The old general") || texts[0] != "Written here, the disk is fine" {
		t.Fatalf("the general channel: %v", texts)
	}
	if counts := ok(t, call(t, routes, admin, "client.counts", nil), "counts"); strings.Contains(asJSON(t, counts), `"has_unreads":true,"id":"C02OPS"`) {
		t.Fatalf("what came waits as unread: %v", counts)
	}
	// The search finds what came, the newest written first.
	matches := ok(t, call(t, routes, admin, "search.messages", map[string]string{"query": "disk", "sort": "timestamp"}), "search")["messages"].(map[string]any)["matches"].([]any)
	if len(matches) != 2 || matches[0].(map[string]any)["text"] != "Written here, the disk is fine" {
		t.Fatalf("the search: %v", matches)
	}

	// A later export brings only what is new.
	later := ok(t, open(packedExport(t, map[string]string{"ops/2023-11-16.json": `[{"type":"message","user":"U03PAT","text":"One more","ts":"1700176400.000100"}]`})), "open again")["import"].(map[string]any)["id"].(string)
	if brought := run(later); brought["messages"] != 1.0 {
		t.Fatalf("messages brought again: %v", brought["messages"])
	}

	// Pat comes: what they wrote is theirs.
	people := ok(t, call(t, routes, admin, "imports.people.list", nil), "people")["people"].([]any)
	if len(people) != 1 || people[0].(map[string]any)["name"] != "Pat Left" {
		t.Fatalf("who has no account: %v", people)
	}
	const third = "third00000000003"
	ok(t, call(t, routes, admin, "imports.people.claim", map[string]string{"imported": "U03PAT", "user": ids[third]}), "claim")
	direct := ok(t, call(t, routes, third, "conversations.list", map[string]string{"types": "im"}), "ims")["channels"].([]any)
	if len(direct) == 0 || !has(textsIn(t, routes, third, direct[0].(map[string]any)["id"].(string)), "Between us") {
		t.Fatalf("their direct message: %v", direct)
	}
}
