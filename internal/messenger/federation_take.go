package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a channel's host tells of it is taken into the copy here once, however
// often it is told: what is done already, or is of a message this copy
// hasn't got, is done as far as it goes. An error is for what could go
// another time, and has the host tell it again.

// hostLines are the kinds of message a host's may be here. A line its own
// screens draw of what is only there — a huddle, which of its own
// workspaces hold the channel — is none; one of what holds for everyone in
// it — who may post, whether it is private — is the channel's, as is one of
// its canvas tabs' updates (canvas_said_elsewhere.go).
var hostLines = map[string]bool{"": true, "thread_broadcast": true, "me_message": true, "bot_message": true, "channel_join": true, "channel_leave": true, "channel_topic": true,
	"channel_purpose": true, "channel_name": true, "channel_archive": true, "channel_unarchive": true, "reminder_add": true, canvasUpdateSubtype: true,
	"channel_posting_permissions": true, "channel_convert_to_private": true, "channel_convert_to_public": true}

// hostMessage is a message of a channel's host as the copy here keeps it.
type hostMessage struct {
	store.Message
	ts, edited int64
	files      []any
	reactions  []store.Reaction
	pinned     bool
	pinner     int64
}

// message reads a message as a channel's host tells it; false for none.
func (said hostSays) message(ctx context.Context, object map[string]any) (hostMessage, bool) {
	one := hostMessage{}
	ts, ok := store.ParseTS(mcpArg(object, "ts"))
	subtype := mcpArg(object, "subtype")
	if subtype == "file_share" || subtype == "slackbot_response" {
		subtype = ""
	}
	// A huddle's line is none even where it stands as a reply also sent.
	if !ok || !hostLines[subtype] || object["room"] != nil {
		return one, false
	}
	one.ts = ts
	one.Conversation, one.At, one.Exact, one.Come = said.channel.PK, time.UnixMicro(ts), true, true
	if one.ThreadTS, _ = store.ParseTS(mcpArg(object, "thread_ts")); one.ThreadTS == ts {
		one.ThreadTS = 0
	}
	one.Broadcast = object["reply_broadcast"] == true || subtype == "thread_broadcast"
	one.Subtype, one.Text = subtype, cutTo(mcpArg(object, "text"), maxText)
	one.files, _ = object["files"].([]any)
	// A line of who came, went or updated a canvas says nothing of its own:
	// the host's word that someone here did is taken as one.
	if joinLines[subtype] || subtype == canvasUpdateSubtype {
		one.User, one.Text = said.here(ctx, mcpArg(object, "user")), ""
	}
	if one.User == 0 {
		did := [][]string{{"said", mcpArg(object, "text")}}
		if len(one.files) > 0 {
			did = append(did, []string{"shared"})
		}
		one.User = said.who(ctx, mcpArg(object, "user"), did...)
	}
	one.Blocks, one.Attachments, one.Metadata = said.dress(ctx, object)
	one.Bot = said.workflowOf(ctx, object, one.User)
	if by := mcpArg(object, "inviter"); subtype == "channel_join" && by != "" {
		who := said.here(ctx, by)
		if who == 0 {
			who = said.who(ctx, by)
		}
		if people, err := said.data.PeopleByPK(ctx, store.Workspace{ID: firstWorkspace(said.channel), Org: said.channel.Org}, []int64{who}); err == nil {
			raw, _ := json.Marshal(map[string]string{"inviter": people[who].ID})
			one.Metadata = string(raw)
		}
	}
	if edited, ok := object["edited"].(map[string]any); ok {
		one.edited, _ = store.ParseTS(mcpArg(edited, "ts"))
	}
	for _, reaction := range objects(object["reactions"]) {
		kept := store.Reaction{Name: mcpArg(reaction, "name")}
		if !emojiRule.MatchString(kept.Name) {
			continue
		}
		users, _ := reaction["users"].([]any)
		for _, user := range users {
			if id, _ := user.(string); id != "" {
				kept.Users = append(kept.Users, said.who(ctx, id, []string{"reacted", store.TS(ts), kept.Name}))
			}
		}
		one.reactions = append(one.reactions, kept)
	}
	if places, _ := object["pinned_to"].([]any); len(places) > 0 {
		one.pinned = true
		// Slack's pinned_info, or as a server before it said it: by the
		// conversation's ID.
		if about, ok := object["pinned_info"].(map[string]any); ok {
			if _, flat := about["channel"]; !flat {
				about, _ = about[said.channel.ID].(map[string]any)
			}
			one.pinner = said.who(ctx, mcpArg(about, "pinned_by"))
		}
	}
	return one, true
}

// dress is what a host's message carries beside its words: its blocks and
// cards, as any server's are read, and what it says of itself.
func (said hostSays) dress(ctx context.Context, object map[string]any) (blocks, attachments, metadata string) {
	if mcpArg(object, "hidden_by") != "" {
		return "", "", hiddenSaid
	}
	blocks, _, _ = blocksOf(object["blocks"])
	// A file kept here is never a host's to name but as one of its own.
	attachments = foreignCards(ctx, said.data, hostFilePrefix+said.server.ID+"/", sharedCards(objects(object["attachments"]), func(string) bool { return true }, said.cardAuthor(ctx)))
	kept := map[string]string{}
	if mcpArg(object, "bot_id") != "" {
		icons, _ := object["icons"].(map[string]any)
		_ = json.Unmarshal([]byte(remoteBot(map[string]string{"username": mcpArg(object, "username"), "icon_emoji": mcpArg(icons, "emoji"), "icon_url": mcpArg(icons, "image_48")})), &kept)
	}
	for _, field := range []string{"topic", "purpose", "name", "old_name", "via"} {
		if word := mcpArg(object, field); word != "" {
			kept[field] = cutTo(word, maxTopic)
		}
	}
	said.canvasLineWords(ctx, object, kept)
	if len(kept) > 0 {
		raw, _ := json.Marshal(kept)
		metadata = string(raw)
	}
	return blocks, attachments, metadata
}

// cutTo is the first letters of words, at most so many.
func cutTo(words string, most int) string {
	if utf8.RuneCountInString(words) <= most {
		return words
	}
	return string([]rune(words)[:most])
}

// takeChannelEvent is an event of a channel another server keeps and shares
// with this one: taken into the copy here and told to its people.
func (w *web) takeChannelEvent(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Channel string            `json:"channel"`
		Event   realtime.Event    `json:"event"`
		Names   map[string]string `json:"names"`
		Yours   []string          `json:"yours"`
		// Workflows is what whoever it names may run of other
		// organizations' workflows, as the host says.
		Workflows map[string]string `json:"workflows"`
	}
	if err := json.Unmarshal(body, &asked); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	pk, err := data.ConversationPK(ctx, asked.Channel)
	if err != nil {
		return nil, found(err, "channel_not_found")
	}
	defer w.federation.hold(pk)()
	host, err := w.hostOf(ctx, data, pk, "S"+strings.ToUpper(fingerprint(key)))
	if err != nil {
		return nil, err
	}
	// A copy put away — cut off, or no longer shared — stays as it was.
	if host.channel.Archived {
		return map[string]any{}, nil
	}
	host.names, host.yours, host.runs = asked.Names, asked.Yours, asked.Workflows
	me := caller{data: data, workspace: store.Workspace{ID: firstWorkspace(host.channel), Org: host.channel.Org}}
	event := asked.Event
	kind, _ := event["type"].(string)
	subtype, _ := event["subtype"].(string)
	switch {
	case kind == "message" && subtype == "message_changed":
		err = w.takeChanged(ctx, me, host, event)
	case kind == "message" && subtype == "message_deleted":
		err = w.takeDeleted(ctx, me, host, event)
	case kind == "message":
		err = w.takeMessage(ctx, me, host, event)
	case kind == conversationTabsChangedEvent:
		// Its tabs are the host's: their canvases are asked there.
		w.noteCanvases(ctx, data, host.server.ID, event)
		if accounts, err := data.MemberAccounts(ctx, pk); err == nil {
			w.live.Send(accounts, realtime.Event(slackapi.Fields(conversationTabsChangedEventWire{Type: conversationTabsChangedEvent, Channel: host.channel.ID})))
		}
	case kind == channelRulesChangedEvent:
		// Its rules are the host's: the copy's screens ask for them anew.
		if accounts, err := data.MemberAccounts(ctx, pk); err == nil {
			w.live.Send(accounts, realtime.Event(slackapi.Fields(channelRulesChangedEventWire{Type: channelRulesChangedEvent, Channel: host.channel.ID})))
		}
	case kind == "reaction_added" || kind == "reaction_removed":
		err = w.takeReacted(ctx, me, host, event, kind == "reaction_added")
	case kind == "group_converted_to_channel":
		err = w.takeGroupMadePrivate(ctx, data, host.channel, mcpArg(event, "name"))
	case kind == "pin_added" || kind == "pin_removed":
		err = w.takePinned(ctx, me, host, event, kind == "pin_added")
	case kind == "member_joined_channel":
		// Its host's people; someone here comes into the copy here.
		user := host.here(ctx, mcpArg(event, "user"))
		if user == 0 {
			user = host.who(ctx, mcpArg(event, "user"))
			if err = data.Write(ctx, func(writer *store.Writer) error { return writer.Join(pk, user, w.now()) }); err == nil {
				w.outsiderCame(ctx, me, host, mcpArg(event, "user"), user)
			}
		}
		// A copy kept to some of this server's groups keeps them out.
		if errors.Is(err, store.ErrRestricted) {
			err = nil
		} else if err == nil {
			w.tellCopyMembers(ctx, me, host.channel, kind, user)
		}
	case kind == "member_left_channel":
		user := host.here(ctx, mcpArg(event, "user"))
		if user == 0 {
			user = host.who(ctx, mcpArg(event, "user"))
		}
		_ = data.Write(ctx, func(writer *store.Writer) error {
			_, err := writer.Leave(pk, user)
			return err
		})
		w.canvases.recheckPerson(user)
		w.tellCopyMembers(ctx, me, host.channel, kind, user)
	}
	return map[string]any{}, err
}

// tellCopyMembers has the people of a copy here see someone come into it or
// go, as the host told — its open member lists read again, as a join or
// leave here has them.
func (w *web) tellCopyMembers(ctx context.Context, me caller, channel store.Channel, kind string, user int64) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{user})
	if err != nil || people[user].ID == "" {
		return
	}
	accounts, err := me.data.MemberAccounts(ctx, channel.PK)
	if err != nil {
		return
	}
	if account := people[user].AccountID; account != "" && !slices.Contains(accounts, account) {
		accounts = append(accounts, account)
	}
	w.live.Send(accounts, realtime.Event{"type": kind, "user": people[user].ID, "channel": channel.ID, "channel_type": memberChannelType(channel.Kind),
		"team": me.workspace.ID})
}

// hostOf is a server speaking of the copy here of a channel it keeps,
// not_host for one it doesn't.
func (w *web) hostOf(ctx context.Context, data *store.Store, conversation int64, server string) (hostSays, error) {
	said := hostSays{web: w, data: data}
	if host, err := data.HostOf(ctx, conversation); err != nil || host != server {
		return said, errors.Join(err, slackapi.Refuse("not_host"))
	}
	var err error
	if said.channel, err = data.ChannelByPK(ctx, 0, conversation); err != nil {
		return said, err
	}
	said.server, err = data.RemoteServerByID(ctx, server)
	return said, err
}

// takeMessage keeps a message its host told, once, and tells its people.
func (w *web) takeMessage(ctx context.Context, me caller, host hostSays, event realtime.Event) error {
	one, ok := host.message(ctx, event)
	if !ok {
		return nil
	}
	here := false
	post := func() error {
		return me.data.Write(ctx, func(writer *store.Writer) error {
			// One taken already (its own, sent here first) stays as it is.
			if here = writer.HasMessage(one.Conversation, one.ts); here {
				return nil
			}
			if _, err := writer.Post(one.Message); err != nil {
				return err
			}
			switch one.Subtype {
			case "channel_topic":
				return writer.SetTopic(one.Conversation, cutTo(mcpArg(event, "topic"), maxTopic), one.User, w.now())
			case "channel_purpose":
				return writer.SetPurpose(one.Conversation, cutTo(mcpArg(event, "purpose"), maxTopic), one.User, w.now())
			}
			return nil
		})
	}
	err := post()
	if errors.Is(err, store.ErrNoThread) {
		// An answer to what was said before this copy has: that comes first.
		if err = w.bringParent(ctx, me, host, one.ThreadTS); err == nil {
			err = post()
		}
	}
	if err != nil || here {
		return err
	}
	if len(one.files) > 0 {
		w.keepHostFiles(ctx, me.data, one.Conversation, one.ts, one.User, host.channel.Org, host.server.ID, one.files)
	}
	stored, err := me.data.Message(ctx, one.Conversation, one.ts)
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.User})
	if err != nil {
		return err
	}
	records := []messageWire{messageRecord(stored, people, "")}
	if err := writersTeams(ctx, me.data, people, records); err != nil {
		return err
	}
	w.filesOn(ctx, stored, &records[0], people)
	w.sendMessage(ctx, me, host.channel, slackapi.Fields(records[0]))
	return nil
}

// takeChanged has a message say what its host says it says now.
func (w *web) takeChanged(ctx context.Context, me caller, host hostSays, event realtime.Event) error {
	message, _ := event["message"].(map[string]any)
	ts, ok := store.ParseTS(mcpArg(message, "ts"))
	if !ok {
		return nil
	}
	pk := host.channel.PK
	before, err := me.data.Message(ctx, pk, ts)
	if errors.Is(err, store.ErrNotFound) || err == nil && before.Deleted {
		return nil
	} else if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{before.User})
	if err != nil {
		return err
	}
	text := cutTo(mcpArg(message, "text"), maxText)
	blocks, attachments, metadata := host.dress(ctx, message)
	// What someone here said is changed only by them.
	theirs := people[before.User].Kind != "remote"
	said := theirs && w.sentWords.was(wordOf(pk, before.User, "changed", store.TS(ts), mcpArg(message, "text")), w.now())
	if theirs && text != before.Text && !said {
		return nil
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		// Blocks alone changed and nobody edited it — a workflow's message
		// whose button was pressed, an app's drawn anew — isn't edited here.
		if text == before.Text && !theirs && blocks != before.Blocks && message["edited"] == nil {
			if err := writer.SetBlocks(pk, ts, blocks); err != nil {
				return err
			}
		} else if text != before.Text || !theirs && blocks != before.Blocks {
			if _, err := writer.EditBlocks(pk, ts, text, &blocks, before.User, w.now()); err != nil {
				return err
			}
		}
		if metadata == hiddenSaid {
			if err := writer.SetSaid(pk, ts, "", "", hiddenSaid); err != nil {
				return err
			}
		}
		// A canvas's line takes in those who updated it since.
		if before.Subtype == canvasUpdateSubtype && metadata != "" {
			if err := writer.SetMetadata(pk, ts, metadata); err != nil {
				return err
			}
		}
		return writer.SetAttachments(pk, ts, attachments)
	}); err != nil {
		return err
	}
	if !theirs || said {
		w.takeHostFiles(ctx, me, host, before, message)
	}
	after, err := me.data.Message(ctx, pk, ts)
	if err != nil {
		return err
	}
	w.announceChanged(ctx, me, host.channel, before, after)
	return nil
}

// takeDeleted takes away a message its host deleted, here or not.
func (w *web) takeDeleted(ctx context.Context, me caller, host hostSays, event realtime.Event) error {
	ts, ok := store.ParseTS(mcpArg(event, "deleted_ts"))
	if !ok {
		return nil
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.Delete(host.channel.PK, ts, w.now()) })
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err == nil {
		w.tellDeleted(ctx, me, host.channel, ts)
	}
	return err
}

func (w *web) takeReacted(ctx context.Context, me caller, host hostSays, event realtime.Event, add bool) error {
	item, _ := event["item"].(map[string]any)
	ts, ok := store.ParseTS(mcpArg(item, "ts"))
	name := mcpArg(event, "reaction")
	if !ok || name == "" {
		return nil
	}
	message, err := me.data.Message(ctx, host.channel.PK, ts)
	if errors.Is(err, store.ErrNotFound) || err == nil && message.Deleted {
		return nil
	} else if err != nil {
		return err
	}
	user := host.who(ctx, mcpArg(event, "user"), []string{"reacted", store.TS(ts), name})
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{user})
	if err != nil || user == 0 {
		return err
	}
	err = w.putReaction(ctx, me, store.User{PK: user, ID: people[user].ID}, host.channel, message, name, add)
	// One put or taken already stays as it is.
	if refusal := (*slackapi.Error)(nil); asRefusal(err, &refusal) {
		return nil
	}
	if err == nil && add && host.here(ctx, mcpArg(event, "user")) == 0 {
		w.outsiderReacted(ctx, me, host, mcpArg(event, "user"), store.User{PK: user, ID: people[user].ID}, message, name)
	}
	return err
}

// takePinned pins or lets go of a message as its host did.
func (w *web) takePinned(ctx context.Context, me caller, host hostSays, event realtime.Event, add bool) error {
	item, _ := event["item"].(map[string]any)
	message, _ := item["message"].(map[string]any)
	ts, ok := store.ParseTS(mcpArg(message, "ts"))
	if !ok {
		return nil
	}
	by := host.here(ctx, mcpArg(event, "user"))
	if by == 0 {
		by = host.who(ctx, mcpArg(event, "user"))
	}
	now := w.now()
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		if !writer.HasMessage(host.channel.PK, ts) {
			return store.ErrNotFound
		}
		if add {
			return writer.Pin(host.channel.PK, ts, by, now)
		}
		return writer.Unpin(host.channel.PK, ts)
	})
	if errors.Is(err, store.ErrExists) || errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err == nil {
		people, _ := me.data.PeopleByPK(ctx, me.workspace, []int64{by})
		w.tellPinned(ctx, me, host.channel, ts, people[by].ID, add, now)
	}
	return err
}

// keepHostFiles has a copy's message carry the host's files it came with.
func (w *web) keepHostFiles(ctx context.Context, data *store.Store, conversation, ts, user int64, org, server string, files []any) {
	for _, one := range files {
		file, _ := one.(map[string]any)
		id := mcpArg(file, "id")
		if !store.RemoteIDOK(id) || mcpArg(file, "mode") == "tombstone" {
			continue
		}
		url := hostFilePrefix + server + "/" + id
		// A file here already is the host's to share only as one of its own.
		if here, err := data.FileByID(ctx, id); err == nil && here.URL != url || err != nil && !errors.Is(err, store.ErrNotFound) {
			continue
		}
		size, _ := strconv.ParseInt(mcpArg(file, "size"), 10, 64)
		created, _ := strconv.ParseInt(mcpArg(file, "created"), 10, 64)
		_ = data.Write(ctx, func(writer *store.Writer) error {
			_, _, err := writer.ShareOld(store.OldFile{ID: id, Org: org, Name: mcpArg(file, "name"), Title: mcpArg(file, "title"), Mimetype: mcpArg(file, "mimetype"),
				Filetype: mcpArg(file, "filetype"), User: user, Size: size, CreatedAt: created, URL: url}, conversation, ts)
			return err
		})
	}
}
