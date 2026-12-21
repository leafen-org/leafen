package messenger

import (
	"cmp"
	"strings"

	"leafen.org/leafen/internal/messenger/store"
)

// What an agent reads of messages and people (brief, an argument the
// messenger's agent tools always give): the words and who said them, without
// what a screen draws by — blocks, profiles whole, addresses for every size
// of a photo — that would fill what an agent takes in at once.

// briefed is a message as an agent reads it.
func briefed(message map[string]any, people map[string]string) map[string]any {
	short := map[string]any{}
	for _, name := range []string{"ts", "text", "user", "bot_id", "thread_ts", "reply_count", "latest_reply", "subtype", "username", "permalink", "channel", "topic", "purpose", "name", "old_name"} {
		if value, ok := message[name]; ok && value != "" && value != 0 {
			short[name] = value
		}
	}
	if user, ok := message["user"].(string); ok && people[user] != "" {
		short["username"] = people[user]
	}
	if profile, ok := message["bot_profile"].(map[string]any); ok && short["username"] == nil {
		short["username"] = profile["name"]
	}
	if message["edited"] != nil {
		short["edited"] = true
	}
	if reactions, _ := message["reactions"].([]map[string]any); len(reactions) > 0 {
		words := []map[string]any{}
		for _, reaction := range reactions {
			words = append(words, map[string]any{"name": reaction["name"], "count": reaction["count"]})
		}
		short["reactions"] = words
	}
	if files, _ := message["files"].([]map[string]any); len(files) > 0 {
		words := []map[string]any{}
		for _, file := range files {
			words = append(words, map[string]any{"id": file["id"], "name": file["name"], "mimetype": file["mimetype"], "size": file["size"], "url_private": file["url_private"]})
		}
		short["files"] = words
	}
	return short
}

func briefedAll(messages []map[string]any, people map[int64]store.Person) []map[string]any {
	names := map[string]string{}
	for _, person := range people {
		names[person.ID] = person.Name()
	}
	short := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		short = append(short, briefed(message, names))
	}
	return short
}

// briefConversation is a conversation as an agent reads it in a list: what
// it is called and about, or who it is with, and whether the person is in
// it.
func briefConversation(me caller, channel store.Channel, people map[int64]store.Person) map[string]any {
	short := map[string]any{"id": channel.ID, "is_member": channel.IsMember}
	for name, value := range map[string]string{"name": cmp.Or(channel.Name, channel.GroupName), "topic": channel.Topic, "purpose": channel.Purpose,
		"latest_ts": latestTS(channel)} {
		if value != "" {
			short[name] = value
		}
	}
	for name, is := range map[string]bool{"is_private": channel.Kind == "private", "is_im": channel.Kind == "im", "is_mpim": channel.Kind == "mpim",
		"is_archived": channel.Archived} {
		if is {
			short[name] = true
		}
	}
	if channel.Kind == "public" || channel.Kind == "private" {
		short["num_members"] = channel.Members
		return short
	}
	// Who a direct message is with: the person, where it is with nobody else.
	others := channel.Others
	if len(others) == 0 {
		others = []int64{me.user.PK}
	}
	with := []map[string]any{}
	for _, pk := range others {
		if person, ok := people[pk]; ok {
			with = append(with, map[string]any{"id": person.ID, "name": person.Name()})
		}
	}
	short["people"] = with
	return short
}

// briefPerson is someone of the workspace as an agent reads them.
func briefPerson(person store.Person) map[string]any {
	short := map[string]any{"id": person.ID, "name": person.Name()}
	for name, value := range map[string]string{"real_name": person.RealName, "title": person.Profile.Title, "email": person.Profile.Email,
		"status": strings.TrimSpace(person.Profile.StatusEmoji + " " + person.Profile.StatusText), "tz": person.Profile.TZ} {
		if value != "" && value != short["name"] {
			short[name] = value
		}
	}
	if person.Deactivated {
		short["deleted"] = true
	}
	if person.Kind == "bot" {
		short["is_bot"] = true
	}
	return short
}

// saysOf says whether what someone is asked for by holds a person's names,
// title or address.
func saysOf(person store.Person, query string, also ...string) bool {
	query = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(query), "@"))
	for _, words := range append([]string{person.RealName, person.DisplayName, person.Profile.Title, person.Profile.Email, person.ID}, also...) {
		if strings.Contains(strings.ToLower(words), query) {
			return true
		}
	}
	return false
}
