package messenger

import (
	"context"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/slackline"
	"leafen.org/leafen/internal/messenger/store"
)

// A message's words as Slack reads them: whom and what it names is named as
// it is there, or by its name alone when it isn't.

// outward rewrites one message.
type outward struct {
	ctx  context.Context
	line *slackLine
	// failed says something in the blocks is of this messenger alone, so
	// only the words go.
	failed bool
}

// personThere is who someone here is on Slack: found before, or by their
// address; "" for someone who isn't there, and their name here.
func (line *slackLine) personThere(ctx context.Context, person store.Person) string {
	if person.ID == "" {
		return ""
	}
	if id, err := line.data.BroughtFrom(ctx, line.link.Team, "user", person.ID); err != nil || id != "" {
		return id
	}
	mail := person.Profile.Email
	line.mu.Lock()
	asked := line.asked[person.ID]
	line.asked[person.ID] = true
	line.mu.Unlock()
	if mail == "" || asked || person.Kind == "bot" {
		return ""
	}
	answer := struct {
		User slackexport.User `json:"user"`
	}{}
	if line.slack.Call(ctx, "users.lookupByEmail", map[string]any{"email": mail}, &answer) != nil || answer.User.ID == "" {
		return ""
	}
	_ = line.data.Write(ctx, func(writer *store.Writer) error {
		return writer.Bring(line.link.Team, answer.User.ID, "user", person.ID, "")
	})
	return answer.User.ID
}

// face is someone's picture on Slack, "" for none known.
func (line *slackLine) face(ctx context.Context, id string) string {
	if id == "" {
		return ""
	}
	line.mu.Lock()
	face, known := line.faces[id]
	line.mu.Unlock()
	if known {
		return face
	}
	answer := struct {
		User struct {
			Profile struct {
				Image string `json:"image_72"`
			} `json:"profile"`
		} `json:"user"`
	}{}
	if err := line.slack.Call(ctx, "users.info", map[string]any{"user": id}, &answer); err != nil && !slackline.Refused(err) {
		return ""
	}
	if strings.HasPrefix(answer.User.Profile.Image, "https://") {
		face = answer.User.Profile.Image
	}
	line.mu.Lock()
	line.faces[id] = face
	line.mu.Unlock()
	return face
}

// user is a mention of someone: their ID on Slack, or "" and their name.
func (out *outward) user(id string) (there, name string) {
	person, err := out.line.data.PersonByID(out.ctx, out.line.workspace, id)
	if err != nil {
		return "", id
	}
	return out.line.personThere(out.ctx, person), person.Name()
}

func (out *outward) channel(id string) (there, name string) {
	there, err := out.line.data.BroughtFrom(out.ctx, out.line.link.Team, "conversation", id)
	if err != nil || there != "" {
		return there, ""
	}
	channel, err := out.line.data.ConversationByID(out.ctx, 0, out.line.workspace, id)
	// A channel not everyone reads isn't named there.
	if err != nil || channel.Kind != "public" {
		return "", "private"
	}
	return "", channel.Name
}

// text is a message's text as Slack reads it.
func (out *outward) text(text string) string {
	return slackNamed.ReplaceAllStringFunc(text, func(whole string) string {
		found := slackNamed.FindStringSubmatch(whole)
		if found[1] == "@" {
			if there, name := out.user(found[2]); there == "" {
				return "@" + plainWord(name)
			} else {
				return "<@" + there + ">"
			}
		}
		if there, name := out.channel(found[2]); there == "" {
			return "#" + plainWord(name)
		} else {
			return "<#" + there + ">"
		}
	})
}

// plainWord is a name in text that reads &, < and > as its own.
func plainWord(name string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(name)
}

// blocksKept are the kinds of blocks that mean the same there without the
// app that answers them.
var blocksKept = map[string]bool{"rich_text": true, "section": true, "divider": true, "header": true, "context": true, "image": true, "markdown": true, "table": true, "video": true}

// blocks are a message's blocks there, nil when its words say it all.
func (out *outward) blocks(blocks string) []any {
	list := []any{}
	if blocks == "" || json.Unmarshal([]byte(blocks), &list) != nil || len(list) == 0 {
		return nil
	}
	for _, one := range list {
		block, _ := one.(map[string]any)
		if kind, _ := block["type"].(string); !blocksKept[kind] || block["accessory"] != nil {
			return nil
		}
	}
	list, _ = out.walk(list).([]any)
	if out.failed {
		return nil
	}
	return list
}

func (out *outward) walk(node any) any {
	switch node := node.(type) {
	case []any:
		for at, one := range node {
			node[at] = out.walk(one)
		}
		return node
	case map[string]any:
		kind, _ := node["type"].(string)
		named := func(id, sign string, find func(string) (string, string)) any {
			word, _ := node[id].(string)
			there, name := find(word)
			if there != "" {
				node[id] = there
				return node
			}
			said := map[string]any{"type": "text", "text": sign + name}
			if node["style"] != nil {
				said["style"] = node["style"]
			}
			return said
		}
		switch kind {
		case "user":
			return named("user_id", "@", out.user)
		case "channel":
			return named("channel_id", "#", out.channel)
		case "usergroup", "canvas", "list", "message":
			out.failed = true
			return node
		}
		for name, value := range node {
			if name == "slack_file" {
				out.failed = true
			}
			if word, ok := value.(string); ok && name == "text" && (kind == "mrkdwn" || kind == "markdown") {
				node[name] = out.text(word)
			} else if !ok {
				node[name] = out.walk(value)
			}
		}
		return node
	}
	return node
}

// attachments are what a message carries beside its words: a forwarded
// message, an app's card. What Slack makes itself isn't sent.
func (out *outward) attachments(attachments string) []map[string]any {
	given, sent := []map[string]any{}, []map[string]any{}
	if attachments == "" || json.Unmarshal([]byte(attachments), &given) != nil {
		return nil
	}
	for _, one := range given {
		if one["from_url"] != nil && one["is_msg_unfurl"] == nil {
			continue
		}
		kept := map[string]any{}
		for _, name := range []string{"text", "pretext", "fallback", "author_name", "title", "footer", "color", "ts", "fields"} {
			if word, ok := one[name].(string); ok {
				kept[name] = out.text(word)
			} else if one[name] != nil {
				kept[name] = one[name]
			}
		}
		for _, name := range []string{"title_link", "author_link", "author_icon", "image_url", "thumb_url"} {
			if word, _ := one[name].(string); strings.HasPrefix(word, "https://") {
				kept[name] = word
			}
		}
		if len(kept) > 0 {
			kept["mrkdwn_in"] = []string{"text", "pretext", "fields"}
			sent = append(sent, kept)
		}
	}
	return sent
}
