package messenger

import (
	"encoding/json"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// carrier rewrites what a workspace's messages on Slack name — its people,
// its channels, its messages' links — as what they became here.
type carrier struct {
	org string
	// users and channels are those that came, by their IDs on Slack; a bot
	// with no user is under "bot:" and its ID or name.
	users    map[string]store.User
	channels map[string]store.Made
	// origin is the server's address, for links to messages.
	origin string
	// place is the workspace they come into, whose name and icon its
	// automatic answers go under.
	place store.Workspace
	// canvases are the titles of the export's canvases, by their IDs;
	// canvasIDs what those brought are here.
	canvases, canvasIDs map[string]string
	// bots are the names of bots by their IDs, and apps those of apps, as
	// the export tells of them being put in; groups are the user groups here.
	bots, apps map[string]string
	groups     map[string]bool
	// called are the handles of those the message at hand calls on that
	// aren't here (calls).
	called map[string]string
}

var (
	slackNamed = regexp.MustCompile(`<([@#])([A-Z0-9]+)(\|[^>]*)?>`)
	slackLink  = regexp.MustCompile(`https://[a-z0-9-]+(?:\.enterprise)?\.slack\.com/archives/([A-Z0-9]+)(/p\d{16})?`)
	// A person's profile: its own link, or beside a conversation as the app's address has it.
	slackProfile = regexp.MustCompile(`https://[a-z0-9-]+(?:\.enterprise)?\.slack\.com/(?:team|client/[A-Z0-9]+/[A-Z0-9]+/user_profile)/([A-Z0-9]+)`)
)

// slackGroup is a user group called on in a message's text, with its handle
// where the text says it.
var slackGroup = regexp.MustCompile(`<!subteam\^(S[A-Z0-9]+)\|@?([^>]+)>`)

// calls learns the handles of the user groups a message's text calls on that
// aren't here: its blocks name them by their IDs alone.
func (carry *carrier) calls(text string) {
	carry.called = map[string]string{}
	for _, found := range slackGroup.FindAllStringSubmatch(text, -1) {
		if !carry.groups[found[1]] {
			carry.called[found[1]] = "@" + found[2]
		}
	}
}

// text is a message's text with what it names as it is here; a user group
// that isn't goes by its handle.
func (carry *carrier) text(text string) string {
	text = slackGroup.ReplaceAllStringFunc(text, func(whole string) string {
		if found := slackGroup.FindStringSubmatch(whole); !carry.groups[found[1]] {
			return "@" + found[2]
		}
		return whole
	})
	text = slackNamed.ReplaceAllStringFunc(text, func(whole string) string {
		found := slackNamed.FindStringSubmatch(whole)
		if found[1] == "@" {
			if user, ok := carry.users[found[2]]; ok {
				return "<@" + user.ID + ">"
			}
			return whole
		}
		if channel, ok := carry.channels[found[2]]; ok {
			return "<#" + channel.ID + found[3] + ">"
		}
		return whole
	})
	text = slackProfile.ReplaceAllStringFunc(text, func(whole string) string {
		if user, ok := carry.users[slackProfile.FindStringSubmatch(whole)[1]]; ok && carry.origin != "" {
			return carry.origin + Prefix + "team/" + user.ID
		}
		return whole
	})
	return slackLink.ReplaceAllStringFunc(text, func(whole string) string {
		found := slackLink.FindStringSubmatch(whole)
		if channel, ok := carry.channels[found[1]]; ok && carry.origin != "" {
			return carry.origin + Prefix + "archives/" + channel.ID + found[2]
		}
		return whole
	})
}

// walk rewrites a message's blocks and attachments the same way.
func (carry *carrier) walk(node any) any {
	switch node := node.(type) {
	case []any:
		for at, one := range node {
			node[at] = carry.walk(one)
		}
	case map[string]any:
		if group, _ := node["usergroup_id"].(string); node["type"] == "usergroup" && carry.called[group] != "" {
			said := map[string]any{"type": "text", "text": plainAgain(carry.called[group])}
			if node["style"] != nil {
				said["style"] = node["style"]
			}
			return said
		}
		for name, value := range node {
			word, ok := value.(string)
			switch {
			case !ok:
				node[name] = carry.walk(value)
			case name == "user_id" || name == "author_id":
				if user, ok := carry.users[word]; ok {
					node[name] = user.ID
				}
			case name == "channel_id":
				if channel, ok := carry.channels[word]; ok {
					node[name] = channel.ID
				}
			default:
				node[name] = carry.text(word)
			}
		}
	}
	return node
}

func (carry *carrier) blocks(raw json.RawMessage) string {
	list := []any{}
	if len(raw) == 0 || json.Unmarshal(raw, &list) != nil || len(list) == 0 {
		return ""
	}
	encoded, err := json.Marshal(carry.walk(list))
	if err != nil {
		return ""
	}
	// Only what would be taken from anyone is taken: blocks that aren't good
	// leave the message its words.
	blocks, _, err := blocksOf(string(encoded))
	if err != nil {
		return ""
	}
	return blocks
}

func (carry *carrier) attachments(given []map[string]any) string {
	if len(given) == 0 {
		return ""
	}
	list := make([]any, len(given))
	for at, one := range given {
		list[at] = one
	}
	encoded, err := json.Marshal(carry.walk(list))
	if err != nil {
		return ""
	}
	return string(encoded)
}

// The lines Slack writes itself in a channel that the messenger has too; a
// private channel's go by their own names there.
var linesKept = map[string]string{
	"channel_join": "channel_join", "channel_topic": "channel_topic", "channel_purpose": "channel_purpose", "channel_name": "channel_name",
	"channel_archive": "channel_archive", "channel_unarchive": "channel_unarchive",
	"group_join": "channel_join", "group_topic": "channel_topic", "group_purpose": "channel_purpose", "group_name": "channel_name",
	"group_archive": "channel_archive", "group_unarchive": "channel_unarchive",
	"me_message":  "me_message",
	"bot_message": "bot_message",
	"bot_add":     "bot_add",
	// This messenger's own exports have these.
	"channel_teams": "channel_teams", reminderAddSubtype: reminderAddSubtype, retentionChangedSubtype: retentionChangedSubtype, bridgeSubtype: bridgeSubtype,
	"channel_convert_to_private": "channel_convert_to_private", "channel_convert_to_public": "channel_convert_to_public",
	"channel_posting_permissions": "channel_posting_permissions",
}

// writer is who a message is from: a person, or a bot by its ID or the name
// it wrote under.
func (carry *carrier) writer(message slackexport.Message) (store.User, bool) {
	for _, key := range []string{message.User, "bot:" + message.BotID, "bot:" + message.Username} {
		if user, ok := carry.users[key]; ok && key != "" && key != "bot:" {
			return user, true
		}
	}
	return store.User{}, false
}

// message is a message of an export as one from before; false for one that
// is nothing to show.
func (carry *carrier) message(conversation int64, message slackexport.Message) (store.Old, bool) {
	ts, ok := slackexport.Time(message.TS)
	if !ok || message.Hidden || message.Subtype == "tombstone" || message.Subtype == "channel_leave" || message.Subtype == "group_leave" {
		return store.Old{}, false
	}
	carry.calls(message.Text)
	old := store.Old{Conversation: conversation, TS: ts, Text: carry.text(message.Text), Subtype: linesKept[message.Subtype],
		Blocks: carry.blocks(message.Blocks), Attachments: carry.attachments(message.Attached)}
	if user, ok := carry.writer(message); ok {
		old.User = user.PK
	}
	metadata := map[string]string{}
	// Who put an app in, or took one out, says so themselves.
	if (message.BotID != "" || message.Subtype == "bot_message") && message.Subtype != "bot_add" && message.Subtype != "bot_remove" {
		if old.Bot = message.BotID; old.Bot == "" {
			old.Bot = "B0"
		}
		if message.Username != "" {
			metadata["username"] = message.Username
		}
	}
	if thread, ok := slackexport.Time(message.ThreadTS); ok && thread < ts {
		old.ThreadTS = thread
		if old.Broadcast = message.Subtype == "thread_broadcast" || message.Subtype == "reply_broadcast"; old.Broadcast {
			old.Subtype = "thread_broadcast"
		}
	}
	carry.systemLine(message, &old, metadata)
	for name, value := range map[string]string{"topic": message.Topic, "purpose": message.Purpose, "name": message.Name, "old_name": message.OldName} {
		if old.Subtype != "" && value != "" {
			metadata[name] = value
		}
	}
	if inviter, ok := carry.users[message.Inviter]; ok {
		metadata["inviter"] = inviter.ID
	}
	if event := (struct {
		Type string `json:"event_type"`
	}{}); len(message.Metadata) > 0 && json.Unmarshal(message.Metadata, &event) == nil && event.Type != "" {
		metadata["event"] = string(message.Metadata)
	}
	if len(metadata) > 0 {
		encoded, _ := json.Marshal(metadata)
		old.Metadata = string(encoded)
	}
	if message.Edited != nil {
		if at, ok := slackexport.Time(message.Edited.TS); ok {
			old.EditedTS, old.EditedBy = at, carry.users[message.Edited.User].PK
		}
	}
	for _, reaction := range message.Reactions {
		kept := store.Reaction{Name: reaction.Name}
		for _, id := range reaction.Users {
			if user, ok := carry.users[id]; ok {
				kept.Users = append(kept.Users, user.PK)
			}
		}
		if emojiRule.MatchString(reaction.Name) && len(kept.Users) > 0 {
			old.Reactions = append(old.Reactions, kept)
		}
	}
	if strings.TrimSpace(old.Text) == "" && old.Blocks != "" {
		old.Text = wordsOf(old.Blocks)
	}
	return old, strings.TrimSpace(old.Text) != "" || old.Subtype != "" || old.Attachments != "" || old.Blocks != "" || len(message.Files) > 0
}
