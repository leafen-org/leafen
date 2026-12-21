package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackline"
	"leafen.org/leafen/internal/messenger/store"
)

// What is said and done in a joined channel here, on Slack: the app there
// writes it under its writer's name and picture.

// sayNew sends what was said here since the last that went.
func (line *slackLine) sayNew(ctx context.Context, bridge store.Bridge) error {
	for {
		times, paired, err := line.data.Unsent(ctx, bridge, bridge.Sent, 50)
		if err != nil || len(times) == 0 {
			return err
		}
		for at, ts := range times {
			if !paired[at] {
				if _, err := line.say(ctx, bridge, ts); err != nil {
					return err
				}
			}
			if err := line.data.Write(ctx, func(writer *store.Writer) error { return writer.SentUpTo(bridge.ID, ts) }); err != nil {
				return err
			}
			bridge.Sent = ts
		}
	}
}

// refusedOne are refusals of one message alone; any other is of the bridge.
var refusedOne = []string{"msg_too_long", "no_text", "invalid_blocks", "invalid_blocks_format", "msg_blocks_too_long", "invalid_attachments", "too_many_attachments", "thread_not_found", "cannot_reply_to_message", "invalid_arguments",
	"message_not_found", "cant_update_message", "cant_delete_message", "edit_window_closed", "file_not_found"}

// say sends one message and returns its time there, "" for one that isn't
// sent.
func (line *slackLine) say(ctx context.Context, bridge store.Bridge, ts int64) (string, error) {
	message, err := line.data.Message(ctx, bridge.Conversation, ts)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	if message.Deleted || message.Subtype != "" && message.Subtype != "thread_broadcast" && message.Subtype != "me_message" {
		return "", nil
	}
	people, err := line.data.PeopleByPK(ctx, line.workspace, []int64{message.User})
	if err != nil {
		return "", err
	}
	writer := people[message.User]
	args := map[string]any{"channel": bridge.Channel, "username": writer.Name()}
	if face := line.face(ctx, line.personThere(ctx, writer)); face != "" {
		args["icon_url"] = face
	}
	if message.ThreadTS != 0 && message.ThreadTS != ts {
		thread, err := line.data.RemoteTime(ctx, bridge, message.ThreadTS)
		if err != nil {
			return "", err
		}
		if thread == "" || strings.HasPrefix(thread, "-") {
			// The thread began before the channels were joined: what it
			// answers goes first.
			if thread, err = line.say(ctx, bridge, message.ThreadTS); err != nil {
				return "", err
			}
		}
		if thread != "" {
			args["thread_ts"] = thread
			if message.Broadcast {
				args["reply_broadcast"] = true
			}
		}
	}
	links, err := line.filesOut(ctx, message)
	if err != nil {
		return "", err
	}
	line.words(ctx, message, links, args)
	answer := struct {
		TS string `json:"ts"`
	}{}
	line.saying.Lock()
	defer line.saying.Unlock()
	err = line.slack.Call(ctx, "chat.postMessage", args, &answer)
	if slackline.Refused(err, refusedOne...) && args["blocks"] != nil {
		delete(args, "blocks")
		err = line.slack.Call(ctx, "chat.postMessage", args, &answer)
	}
	if slackline.Refused(err, refusedOne...) {
		// Noted as never sent, so it isn't tried for ever.
		answer.TS, err = "-"+store.TS(ts), nil
	}
	if err != nil {
		return "", err
	}
	if err := line.data.Write(ctx, func(writer *store.Writer) error { return writer.PairMessage(bridge.ID, ts, answer.TS, false) }); err != nil {
		return "", err
	}
	if strings.HasPrefix(answer.TS, "-") {
		return "", nil
	}
	return answer.TS, nil
}

// words puts what a message says in a call's arguments.
func (line *slackLine) words(ctx context.Context, message store.Stored, links []string, args map[string]any) {
	out := &outward{ctx: ctx, line: line}
	text := out.text(message.Text)
	if message.Subtype == "me_message" {
		text = "_" + text + "_"
	}
	args["text"] = strings.TrimSpace(text + " " + strings.Join(links, " "))
	// Slack shows a file by its link in a message's text alone.
	if blocks := out.blocks(message.Blocks); blocks != nil && len(links) == 0 {
		args["blocks"] = blocks
	}
	if attachments := out.attachments(message.Attachments); len(attachments) > 0 {
		args["attachments"] = attachments
	}
}

// filesOut puts a message's files on Slack and returns the links that show
// them in a message there; a file Slack won't take goes by its name.
func (line *slackLine) filesOut(ctx context.Context, message store.Stored) ([]string, error) {
	w := line.bridges.web
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	links := []string{}
	for _, file := range message.Files {
		// What a rule hides stays here: it is looked over before it goes.
		file, err := w.looks.now(ctx, line.data, file)
		if err != nil {
			return nil, err
		}
		if file.Deleted || file.Hidden {
			continue
		}
		link := ""
		if file.StoredKey != "" && area != nil {
			if link, err = line.fileOut(ctx, file, area.Open); err != nil && !slackline.Refused(err) {
				return nil, err
			}
		}
		if link == "" {
			link = "📎 " + plainWord(file.Title)
		}
		links = append(links, link)
	}
	return links, nil
}

func (line *slackLine) changeOut(ctx context.Context, bridge store.Bridge, at string) error {
	ts, ok := store.ParseTS(at)
	if !ok {
		return nil
	}
	remote, fromSlack, err := line.data.RemoteOf(ctx, bridge.ID, ts)
	if err != nil || remote == "" || fromSlack || strings.HasPrefix(remote, "-") {
		return err
	}
	message, err := line.data.Message(ctx, bridge.Conversation, ts)
	if err != nil || message.Deleted {
		return err
	}
	// Its files stay as they were sent: a message that has some keeps its
	// words there, which show them.
	if len(message.Files) > 0 {
		return nil
	}
	args := map[string]any{"channel": bridge.Channel, "ts": remote}
	line.words(ctx, message, nil, args)
	// What isn't given there keeps what it had.
	for _, part := range []string{"blocks", "attachments"} {
		if args[part] == nil {
			args[part] = []any{}
		}
	}
	err = line.slack.Call(ctx, "chat.update", args, nil)
	if slackline.Refused(err, refusedOne...) {
		args["blocks"] = []any{}
		err = line.slack.Call(ctx, "chat.update", args, nil)
	}
	return err
}

func (line *slackLine) deleteOut(ctx context.Context, bridge store.Bridge, at string) error {
	ts, ok := store.ParseTS(at)
	if !ok {
		return nil
	}
	remote, fromSlack, err := line.data.RemoteOf(ctx, bridge.ID, ts)
	if err != nil || remote == "" || fromSlack || strings.HasPrefix(remote, "-") {
		return err
	}
	return line.slack.Call(ctx, "chat.delete", map[string]any{"channel": bridge.Channel, "ts": remote}, nil)
}

// reactionOut is what a reaction here asks for there: the app reacts for
// everyone here, so it takes its own away with the last of theirs.
func (line *slackLine) reactionOut(event realtime.Event) (bridgeJob, bool) {
	item, _ := event["item"].(map[string]any)
	channel, _ := item["channel"].(string)
	at, _ := item["ts"].(string)
	name, _ := event["reaction"].(string)
	user, _ := event["user"].(string)
	add := event["type"] == "reaction_added"
	if line.bridges.count(reactionKey(channel, at, name, user, add), -1) {
		return bridgeJob{}, false
	}
	if _, ok := store.ParseTS(at); !ok {
		return bridgeJob{}, false
	}
	kind := "unreact"
	if add {
		kind = "react"
	}
	return bridgeJob{Kind: kind, TS: at, Name: name}, true
}

// reactionDo puts a reaction there, or takes the app's away with the last
// of those here.
func (line *slackLine) reactionDo(ctx context.Context, bridge store.Bridge, job bridgeJob) error {
	ts, ok := store.ParseTS(job.TS)
	if !ok {
		return nil
	}
	name, add := job.Name, job.Kind == "react"
	{
		remote, err := line.data.RemoteTime(ctx, bridge, ts)
		if err != nil || remote == "" || strings.HasPrefix(remote, "-") {
			return err
		}
		method := "reactions.add"
		if !add {
			method = "reactions.remove"
			message, err := line.data.Message(ctx, bridge.Conversation, ts)
			if err != nil {
				return err
			}
			for _, reaction := range message.Reactions {
				people, err := line.data.PeopleByPK(ctx, line.workspace, reaction.Users)
				if err != nil {
					return err
				}
				for _, person := range people {
					if reaction.Name == name && person.Here() {
						return nil
					}
				}
			}
		}
		return line.slack.Call(ctx, method, map[string]any{"channel": bridge.Channel, "timestamp": remote, "name": name}, nil)
	}
}

// bridgeJob is a change here to go to a joined channel on Slack: a message
// changed or deleted, a reaction added or taken away — written down as it
// comes (outbox.go), done in its order.
type bridgeJob struct {
	Bridge string `json:"bridge"`
	Kind   string `json:"kind"`
	TS     string `json:"ts"`
	Name   string `json:"name,omitempty"`
}

// target is where a line's changes wait in the outbox.
func (line *slackLine) target() string { return "slack:" + line.link.ID }

// do does a change there.
func (line *slackLine) do(ctx context.Context, bridge store.Bridge, job bridgeJob) error {
	switch job.Kind {
	case "change":
		return line.changeOut(ctx, bridge, job.TS)
	case "delete":
		return line.deleteOut(ctx, bridge, job.TS)
	case "react", "unreact":
		return line.reactionDo(ctx, bridge, job)
	}
	return nil
}

// sendKept does the changes written down for the line, in their order: one
// that went, or that Slack refused (said to the administrators), is let go;
// one whose way failed is tried again later, and those after it wait.
func (line *slackLine) sendKept(ctx context.Context) error {
	for {
		kept, err := line.data.OutgoingTo(ctx, line.target(), 100)
		if err != nil || len(kept) == 0 {
			return err
		}
		bridges := map[string]store.Bridge{}
		for _, bridge := range line.channels(ctx) {
			bridges[bridge.ID] = bridge
		}
		// A change of what is yet to be said waits for it to be.
		_ = line.sayAll(ctx)
		for _, one := range kept {
			job := bridgeJob{}
			_ = json.Unmarshal([]byte(one.Job), &job)
			bridge, joined := bridges[job.Bridge]
			err := error(nil)
			if joined {
				err = line.do(ctx, bridge, job)
			}
			if err != nil && !slackline.Refused(err) {
				_ = line.data.Write(ctx, func(writer *store.Writer) error { return writer.FailedOutgoing(one.Seq, whyOf(err)) })
				if one.Tries+1 >= tries {
					line.trouble(ctx, whyOf(err))
				}
				return err
			}
			if err != nil {
				line.trouble(ctx, whyOf(err))
			}
			if err := line.data.Write(ctx, func(writer *store.Writer) error { return writer.SentOutgoing(one.Seq) }); err != nil {
				return err
			}
		}
	}
}

// uploadWait is how long a file may take to go.
const uploadWait = 10 * time.Minute
