package messenger

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/slackline"
	"leafen.org/leafen/internal/messenger/store"
)

// What is said and done in a joined channel on Slack, here.

// ours says whether a message is one the bridge itself posted there.
func (line *slackLine) ours(message slackexport.Message) bool {
	return message.BotID != "" && message.BotID == line.link.BotID || message.User != "" && message.User == line.link.BotUser
}

// slackPerson finds the people a message names by their IDs, in its words
// and its blocks.
var slackPerson = regexp.MustCompile(`<@([UW][A-Z0-9]+)|"user_id":\s*"([UW][A-Z0-9]+)"`)

// carrying is a carrier for a message of Slack's: whoever it is from and
// names is here, made when they weren't.
func (line *slackLine) carrying(ctx context.Context, message slackexport.Message) (*carrier, error) {
	w := line.bridges.web
	carry := &carrier{org: line.workspace.Org, users: map[string]store.User{}, channels: map[string]store.Made{}, origin: w.origin(), place: line.workspace}
	names := []string{message.User}
	for _, found := range slackPerson.FindAllStringSubmatch(message.Text+" "+string(message.Blocks), -1) {
		names = append(names, found[1]+found[2])
	}
	for _, reaction := range message.Reactions {
		names = append(names, reaction.Users...)
	}
	for _, id := range names {
		if _, ok := carry.users[id]; ok || id == "" {
			continue
		}
		user, err := line.person(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		carry.users[id] = user
	}
	if strings.Contains(message.Text, "<#") || strings.Contains(message.Text, "/archives/") {
		channels, err := line.data.BroughtAs(ctx, line.link.Team, "conversation")
		if err != nil {
			return nil, err
		}
		for source, id := range channels {
			carry.channels[source] = store.Made{ID: id}
		}
	}
	if _, ok := carry.writer(message); !ok {
		if err := w.imports.writers(ctx, line.data, store.Import{Org: line.workspace.Org, SourceTeam: line.link.Team}, []slackexport.Message{message}, carry); err != nil {
			return nil, err
		}
		w.sendToWorkspace(ctx, line.me(store.User{}), realtime.Event{"type": "workspace_changed"})
	}
	return carry, nil
}

// person is who someone on Slack is here: who they were found to be before,
// whoever here has their address, or a name for them, made now.
func (line *slackLine) person(ctx context.Context, id string) (store.User, error) {
	user, err := line.data.BroughtUser(ctx, line.link.Team, id)
	if err == nil || !errors.Is(err, store.ErrNotFound) {
		return user, err
	}
	answer := struct {
		User slackexport.User `json:"user"`
	}{}
	if err := line.slack.Call(ctx, "users.info", map[string]any{"user": id}, &answer); slackline.Refused(err) {
		return user, store.ErrNotFound
	} else if err != nil {
		return user, err
	}
	who := answer.User
	if mail := strings.ToLower(who.Profile.Email); mail != "" {
		people, err := line.data.People(ctx, line.workspace)
		if err != nil {
			return user, err
		}
		for _, person := range people {
			if !person.Deactivated && strings.ToLower(person.Profile.Email) == mail {
				user = store.User{PK: person.PK, ID: person.ID}
			}
		}
	}
	err = line.data.Write(ctx, func(writer *store.Writer) error {
		if user.PK == 0 {
			var err error
			if user, err = writer.ImportedUser(line.workspace.Org, id, who.Called(), who.Profile.Email, who.Profile.Title, who.Bot || id == "USLACKBOT", line.bridges.web.now()); err != nil {
				return err
			}
		}
		return writer.Bring(line.link.Team, id, "user", user.ID, "")
	})
	if err == nil {
		line.bridges.web.sendToWorkspace(ctx, line.me(store.User{}), realtime.Event{"type": "workspace_changed"})
	}
	return user, err
}

// messageIn says here what was said there.
func (line *slackLine) messageIn(ctx context.Context, bridge store.Bridge, message slackexport.Message) error {
	if line.ours(message) {
		return nil
	}
	if known, _, err := line.data.LocalOf(ctx, bridge.ID, message.TS); err != nil || known != 0 {
		return err
	}
	carry, err := line.carrying(ctx, message)
	if err != nil {
		return err
	}
	old, ok := carry.message(bridge.Conversation, message)
	// Who comes and goes there is nobody's news here.
	if !ok || old.Subtype != "" && old.Subtype != "thread_broadcast" && old.Subtype != "me_message" {
		return nil
	}
	channel, err := line.data.ChannelByPK(ctx, 0, bridge.Conversation)
	if err != nil || channel.Archived {
		return err
	}
	said := store.Message{Conversation: bridge.Conversation, User: old.User, Bot: old.Bot, Subtype: old.Subtype, Text: old.Text, Blocks: old.Blocks,
		Attachments: foreignCards(ctx, line.data, "", old.Attachments), Metadata: old.Metadata,
		Broadcast: old.Broadcast, At: time.UnixMicro(old.TS)}
	if old.ThreadTS != 0 {
		if said.ThreadTS, err = line.paired(ctx, bridge, message.ThreadTS, old.ThreadTS); err != nil {
			return err
		}
		if said.ThreadTS == 0 {
			if said.ThreadTS, err = line.parentIn(ctx, bridge, message.ThreadTS); err != nil {
				return err
			}
		}
	}
	var ts int64
	files := map[int64]slackexport.File{}
	if err := line.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if ts, err = writer.Post(said); err != nil {
			return err
		}
		if err := writer.PairMessage(bridge.ID, ts, message.TS, true); err != nil {
			return err
		}
		for _, reaction := range old.Reactions {
			for _, user := range reaction.Users {
				if err := writer.React(bridge.Conversation, ts, reaction.Name, user, line.bridges.web.now()); err != nil {
					return err
				}
			}
		}
		old.TS = ts
		for _, file := range message.Files {
			pk, fresh, err := shareOld(writer, line.workspace.Org, file, bridge.Conversation, old, carry)
			if err != nil {
				return err
			}
			if fresh {
				files[pk] = file
			}
		}
		return nil
	}); err != nil {
		return err
	}
	me := line.me(store.User{PK: old.User})
	object, err := line.messageNow(ctx, me, channel, ts)
	if err != nil {
		return err
	}
	line.bridges.web.sendMessage(ctx, me, channel, object)
	for pk, file := range files {
		guard.Go("bridge file fetched", func() { line.fetch(ctx, channel, ts, pk, file) })
	}
	return nil
}

// messageNow is a message as it stands, its files with it.
func (line *slackLine) messageNow(ctx context.Context, me caller, channel store.Channel, ts int64) (map[string]any, error) {
	posted, err := line.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return nil, err
	}
	people, err := line.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{posted}))
	if err != nil {
		return nil, err
	}
	return line.bridges.web.messageWithFiles(ctx, posted, people, me.workspace.ID), nil
}

// parentIn brings a thread's first message from before the channels were
// joined, with its own time and no news of it, and returns its time here.
func (line *slackLine) parentIn(ctx context.Context, bridge store.Bridge, thread string) (int64, error) {
	answer := struct {
		Messages []slackexport.Message `json:"messages"`
	}{}
	if err := line.slack.Call(ctx, "conversations.replies", map[string]any{"channel": bridge.Channel, "ts": thread, "limit": 1}, &answer); err != nil && !slackline.Refused(err) {
		return 0, err
	}
	ts, ok := slackexport.Time(thread)
	if !ok {
		return 0, nil
	}
	var old *store.Old
	if len(answer.Messages) > 0 && answer.Messages[0].TS == thread {
		carry, err := line.carrying(ctx, answer.Messages[0])
		if err != nil {
			return 0, err
		}
		if told, ok := carry.message(bridge.Conversation, answer.Messages[0]); ok {
			told.ThreadTS = 0
			old = &told
		}
	}
	return ts, line.data.Write(ctx, func(writer *store.Writer) error {
		if old != nil {
			if _, err := writer.Old(*old); err != nil {
				return err
			}
		} else if err := writer.SettleOldThreads(bridge.Conversation, []int64{ts}); err != nil {
			return err
		}
		return writer.PairMessage(bridge.ID, ts, thread, true)
	})
}

// changeIn has a message say here what it says there now.
func (line *slackLine) changeIn(ctx context.Context, bridge store.Bridge, message slackexport.Message) error {
	// A link's preview isn't a change of its words.
	if line.ours(message) || message.Edited == nil {
		return nil
	}
	local, fromSlack, err := line.data.LocalOf(ctx, bridge.ID, message.TS)
	if err != nil || local == 0 || !fromSlack {
		return err
	}
	before, err := line.data.Message(ctx, bridge.Conversation, local)
	if err != nil || before.Deleted {
		return err
	}
	carry, err := line.carrying(ctx, message)
	if err != nil {
		return err
	}
	old, ok := carry.message(bridge.Conversation, message)
	if !ok || old.Text == before.Text && old.Blocks == before.Blocks {
		return nil
	}
	channel, err := line.data.ChannelByPK(ctx, 0, bridge.Conversation)
	if err != nil {
		return err
	}
	if err := line.data.Write(ctx, func(writer *store.Writer) error {
		_, err := writer.EditBlocks(bridge.Conversation, local, old.Text, &old.Blocks, before.User, line.bridges.web.now())
		return err
	}); err != nil {
		return err
	}
	_, _, err = line.bridges.web.messageEdited(ctx, line.me(store.User{PK: before.User}), channel, before)
	return err
}

// deleteIn takes away here what was taken away there.
func (line *slackLine) deleteIn(ctx context.Context, bridge store.Bridge, remote string) error {
	local, _, err := line.data.LocalOf(ctx, bridge.ID, remote)
	if err == nil && local == 0 {
		line.afterSaying()
		local, _, err = line.data.LocalOf(ctx, bridge.ID, remote)
	}
	if err != nil || local == 0 {
		return err
	}
	message, err := line.data.Message(ctx, bridge.Conversation, local)
	if err != nil || message.Deleted {
		return err
	}
	channel, err := line.data.ChannelByPK(ctx, 0, bridge.Conversation)
	if err != nil {
		return err
	}
	return line.bridges.web.deleteMessage(ctx, line.me(store.User{PK: message.User}), channel, message)
}

// reactionKey names a reaction in the bridges' count of their own.
func reactionKey(channel, ts, name, user string, add bool) string {
	if add {
		return channel + " " + ts + " " + name + " " + user + " +"
	}
	return channel + " " + ts + " " + name + " " + user + " -"
}

func (line *slackLine) reactionIn(ctx context.Context, bridge store.Bridge, remote, name, user string, add bool) error {
	at, _ := slackexport.Time(remote)
	local, err := line.paired(ctx, bridge, remote, at)
	if err != nil || local == 0 {
		return err
	}
	who, err := line.person(ctx, user)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	message, err := line.data.Message(ctx, bridge.Conversation, local)
	if err != nil || message.Deleted {
		return err
	}
	channel, err := line.data.ChannelByPK(ctx, 0, bridge.Conversation)
	if err != nil {
		return err
	}
	key := reactionKey(channel.ID, store.TS(local), name, who.ID, add)
	line.bridges.count(key, 1)
	// What they did here already, or a name no emoji has, is nothing to do.
	if line.bridges.web.putReaction(ctx, line.me(who), who, channel, message, name, add) != nil {
		line.bridges.count(key, -1)
	}
	return nil
}

// count notes a reaction the bridges are putting here (1), or takes one
// noted away (-1) and says whether there was one.
func (bridges *bridges) count(key string, by int) bool {
	bridges.mu.Lock()
	defer bridges.mu.Unlock()
	was := bridges.wrote[key]
	if was+by <= 0 {
		delete(bridges.wrote, key)
	} else {
		bridges.wrote[key] = was + by
	}
	return was > 0
}

// fetch brings a file's bytes from Slack and has the screens show it.
func (line *slackLine) fetch(ctx context.Context, channel store.Channel, ts, pk int64, file slackexport.File) {
	w := line.bridges.web
	address := file.Download
	if address == "" {
		address = file.Private
	}
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	parsed, err := url.Parse(address)
	if err != nil || area == nil || !slackHost(parsed) && !strings.HasPrefix(line.bridges.base, parsed.Scheme+"://"+parsed.Host+"/") {
		return
	}
	waited, cancel := context.WithTimeout(ctx, oldFileWait)
	defer cancel()
	kept, err := os.CreateTemp("", "leafen-bridge-*")
	if err != nil {
		return
	}
	defer os.Remove(kept.Name())
	defer kept.Close()
	size := int64(0)
	line.attempt(waited, func(ctx context.Context) error {
		if err := errors.Join(kept.Truncate(0), seekStart(kept)); err != nil {
			return err
		}
		return line.slack.Download(ctx, address, func(body io.Reader) error {
			size, err = io.Copy(kept, io.LimitReader(body, maxFileSize+1))
			return err
		})
	})
	if size == 0 && file.Size > 0 || size > maxFileSize || seekStart(kept) != nil {
		return
	}
	stored, err := area.Put(ctx, kept, size)
	if err != nil || line.data.Write(ctx, func(writer *store.Writer) error { return writer.StoreOld(pk, stored.Key, size) }) != nil {
		return
	}
	object, err := line.messageNow(ctx, line.me(store.User{}), channel, ts)
	if err != nil {
		return
	}
	if accounts, err := line.data.MemberAccounts(ctx, channel.PK); err == nil {
		at := store.TS(w.now().UnixMicro())
		w.live.Send(accounts, realtime.Event{"type": "message", "subtype": "message_changed", "hidden": true, "channel": channel.ID, "channel_type": channelType(channel.Kind),
			"message": object, "previous_message": object, "ts": at, "event_ts": at})
	}
}

func seekStart(file *os.File) error {
	_, err := file.Seek(0, io.SeekStart)
	return err
}

// threadsLookedOver is how old a thread's first message may be for its
// replies missed while the line was down to be looked for.
const threadsLookedOver = 7 * 24 * time.Hour

// catchUp says here what was said there while the line was down.
func (line *slackLine) catchUp(ctx context.Context) error {
	for _, bridge := range line.channels(ctx) {
		last, err := line.data.LastFromSlack(ctx, bridge.ID)
		if err != nil {
			return err
		}
		since := bridge.CreatedAt * 1_000_000
		if at, ok := slackexport.Time(last); ok {
			since = max(since, at)
		}
		if err := line.missed(ctx, bridge, since); err != nil && !slackline.Refused(err) {
			return err
		} else if err != nil {
			line.trouble(ctx, whyOf(err))
		}
	}
	return nil
}

func (line *slackLine) missed(ctx context.Context, bridge store.Bridge, since int64) error {
	type reply struct {
		slackexport.Message
		Latest string `json:"latest_reply"`
	}
	page := struct {
		Messages []reply `json:"messages"`
		More     struct {
			Cursor string `json:"next_cursor"`
		} `json:"response_metadata"`
	}{}
	found := []slackexport.Message{}
	read := func(method string, args map[string]any, each func(reply) error) error {
		for cursor := ""; ; cursor = page.More.Cursor {
			page.Messages, page.More.Cursor = nil, ""
			args["channel"], args["limit"], args["cursor"] = bridge.Channel, 200, cursor
			if err := line.slack.Call(ctx, method, args, &page); err != nil {
				return err
			}
			for _, one := range page.Messages {
				if err := each(one); err != nil {
					return err
				}
			}
			if page.More.Cursor == "" {
				return nil
			}
		}
	}
	threads := []string{}
	if err := read("conversations.history", map[string]any{"oldest": store.TS(since - threadsLookedOver.Microseconds())}, func(one reply) error {
		if at, ok := slackexport.Time(one.TS); ok && at > since {
			found = append(found, one.Message)
		}
		if at, ok := slackexport.Time(one.Latest); ok && at > since {
			threads = append(threads, one.TS)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, thread := range threads {
		if err := read("conversations.replies", map[string]any{"ts": thread, "oldest": store.TS(since)}, func(one reply) error {
			if at, ok := slackexport.Time(one.TS); ok && at > since && one.TS != thread {
				found = append(found, one.Message)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	// In the order they were said, a reply after what it answers.
	slices.SortFunc(found, func(a, b slackexport.Message) int { return strings.Compare(a.TS, b.TS) })
	for _, message := range found {
		if err := line.messageIn(ctx, bridge, message); err != nil {
			return err
		}
	}
	return nil
}
