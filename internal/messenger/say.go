package messenger

import (
	"context"
	"errors"
	"regexp"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What anyone says in a conversation goes one way, whatever brings it — a
// message written now, one whose time has come, one forwarded, a file's
// words, an app's, a workflow's, one of another server's people in a
// channel shared with them —: the same rules look it over (maySay), and in
// a channel another server keeps it goes to that server and stands here as
// it stands there (sayElsewhere), never in this server's copy alone.

// saying is something about to be said in a conversation.
type saying struct {
	text, blocks, attachments, metadata string
	// thread is the one it answers, 0 for none; broadcast sends the answer
	// to the conversation's view too.
	thread    int64
	broadcast bool
	subtype   string
	// client is the ID its sender's screen gave it.
	client string
	// once has it said once however often its sender's screen sends it under
	// that ID (store.ErrSentAlready).
	once  bool
	marks int
	// author and bot are who says it where that is not the caller: a
	// workflow's bot.
	author store.User
	bot    string
	// files are those kept here already that go with it; brought says its
	// cards name files that come with it, its sender's own (takePost).
	files   []store.File
	brought bool
	// written runs once it is kept, before its people hear of it.
	written func()
	// plain says its links unfold into no cards: an installed app's, or one
	// sent with unfurl_links false — told to the host of a channel another
	// server keeps, which unfolds them.
	plain bool
}

// maySay refuses what may not be said in a conversation by its writer — too
// long, kept from them by the channel's rules —, leaves a call on everyone
// they may not make there as words (mayCall, uncalled), and looks the rest
// over by the rules on what must not leak.
func (w *web) maySay(ctx context.Context, me caller, channel store.Channel, said *saying) (caught, error) {
	if tooLong(said.text) {
		return caught{}, slackapi.Refuse("msg_too_long")
	}
	if err := w.mayPost(ctx, me, channel, said.thread != 0, said.broadcast); err != nil {
		return caught{}, err
	}
	// What it says as it is kept: its blocks' words where it gave none; a
	// call its writer may not make there stays as its words (calls_plain.go).
	if err := w.uncalled(ctx, me, channel, said); err != nil {
		return caught{}, err
	}
	return w.looked(ctx, me, channel, *said)
}

// mayCall refuses @channel, @here and @everyone in a message's words where
// they may not be called — by the channel's rules, the writer's kind of
// account, the workspace's rule of who calls everyone, a frontline member's
// limits (with a user group they aren't in) —, one rule for a
// message said, one being written and a message changed to call them.
func (w *web) mayCall(ctx context.Context, me caller, channel store.Channel, text string) error {
	if err := w.channelCalls(ctx, me, channel, text); err != nil {
		return err
	}
	if err := w.mayCallHere(ctx, me, text); err != nil {
		return err
	}
	if me.app == "" && !me.itself && callsEveryone.MatchString(text) {
		if err := w.mayCallEveryone(ctx, me, text); err != nil {
			return err
		}
	}
	return w.frontlineCalls(ctx, me, text)
}

// callsEveryone finds a call on everyone in a message's text.
var callsEveryone = regexp.MustCompile(`<!(?:here|channel|everyone)(?:\|[^>]*)?>`)

// callsAll finds @everyone in a message's text.
var callsAll = regexp.MustCompile(`<!everyone(?:\|[^>]*)?>`)

// mayCallEveryone refuses @channel, @here and @everyone from whoever the
// workspace doesn't have call them, and @everyone from a guest, by the
// permissions by role.
func (w *web) mayCallEveryone(ctx context.Context, me caller, text string) error {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return err
	}
	if isGuest(person.Role) && callsAll.MatchString(text) {
		return slackapi.Refuse("restricted_action")
	}
	return w.allowed(ctx, me, isAdmin(person.Role), func(set rules) string { return set.Everyone })
}

// tooLong says a message's text is longer than one may hold.
func tooLong(text string) bool { return utf8.RuneCountInString(text) > maxText }

// over puts what stands for a message a rule hides in its place, the rule's
// alerts keeping what it was.
func (found caught) over(said *saying) {
	if !found.hidden {
		return
	}
	found.keeping(said.attachments, said.metadata)
	said.text, said.blocks, said.attachments, said.metadata = "", "", "", hiddenSaid
}

// refuseCaught refuses what a rule hides where it can't stand hidden — on
// its way to another server, or kept to be said later —, leaving the rule's
// alerts as of something that wasn't said.
func (w *web) refuseCaught(ctx context.Context, me caller, found caught) error {
	for at := range found.alerts {
		alert := &found.alerts[at]
		alert.Action, alert.Text, alert.Blocks = "alert", "", ""
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return found.note(writer, 0) }); err != nil {
		return err
	}
	w.tellCaught(ctx, me, found)
	return slackapi.Refuse("message_caught")
}

// followSaid is what comes of what a message says once it stands, whichever
// way it was sent — written, with files, forwarding something, at its time —:
// a keyword the workspace answers is answered (automated.go), before the call
// is; then its links unfold, unless it was asked plain. A conversation another
// server keeps has both done there.
func (w *web) followSaid(ctx context.Context, me caller, channel store.Channel, posted store.Stored, plain bool) {
	if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		return
	}
	w.answerAutomatically(ctx, me, channel, posted)
	if !plain {
		w.unfurlLater(me, channel, posted.TS, posted.Text, posted.Blocks, false)
	}
}

// keepsLinks says whether a message's links stay as they are: asked so
// (unfurl_links false), or by an app — nothing an installed app does has the
// server go out to an address.
func keepsLinks(call *slackapi.Call) bool {
	return call.Person.App.ID != "" || call.Args["unfurl_links"] != nil && !flag(call, "unfurl_links")
}

// say has something said in a conversation: looked over, kept — with what
// also does in the same write, and the files of what it forwards that its
// sender reads — and told its people, or sent to the server keeping the
// conversation. It is the message as it stands then, and as it is told.
func (w *web) say(ctx context.Context, me caller, channel store.Channel, said saying, also func(*store.Writer, int64) error) (store.Stored, messageWire, error) {
	seen, err := w.maySay(ctx, me, channel, &said)
	if err != nil {
		return store.Stored{}, messageWire{}, err
	}
	if !said.brought {
		if said.attachments, err = readableCards(ctx, me, said.by(me), said.attachments); err != nil {
			return store.Stored{}, messageWire{}, err
		}
	}
	var ts int64
	if host, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		if ts, err = w.sayElsewhere(ctx, me, host, channel, said, seen, also); err != nil {
			return store.Stored{}, messageWire{}, err
		}
	} else {
		seen.over(&said)
		message := said.message(me, channel)
		message.At = w.now()
		err := me.data.Write(ctx, func(writer *store.Writer) error {
			if ts, err = writer.Post(message); err != nil {
				return err
			}
			if err := seen.note(writer, ts); err != nil {
				return err
			}
			if also != nil {
				if err := also(writer, ts); err != nil {
					return err
				}
			}
			return writer.ShareOriginals(said.attachments, channel.PK, ts, said.by(me), w.now())
		})
		if errors.Is(err, store.ErrNoThread) {
			return store.Stored{}, messageWire{}, slackapi.Refuse("thread_not_found")
		}
		if err != nil {
			return store.Stored{}, messageWire{}, err
		}
	}
	if said.written != nil {
		said.written()
	}
	stands, told, err := w.standing(ctx, me, channel, ts)
	if err != nil {
		return store.Stored{}, messageWire{}, err
	}
	w.sendMessage(ctx, me, channel, slackapi.Fields(told))
	w.tellCaught(ctx, me, seen)
	told.goesOut(me.app != "")
	return stands, told, nil
}

// standing is a message as it stands in its conversation, and as its people
// are told of it.
func (w *web) standing(ctx context.Context, me caller, channel store.Channel, ts int64) (store.Stored, messageWire, error) {
	stands, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return store.Stored{}, messageWire{}, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{stands}))
	if err != nil {
		return store.Stored{}, messageWire{}, err
	}
	record := messageRecord(stands, people, me.workspace.ID)
	w.filesOn(ctx, stands, &record, people)
	told := []messageWire{record}
	if err := w.rootsOn(ctx, me, channel, told); err != nil {
		return store.Stored{}, messageWire{}, err
	}
	return stands, told[0], nil
}

// by is who says it.
func (said saying) by(me caller) int64 {
	if said.author.PK != 0 {
		return said.author.PK
	}
	return me.user.PK
}

// message is what is said as the store keeps it.
func (said saying) message(me caller, channel store.Channel) store.Message {
	message := store.Message{Conversation: channel.PK, User: me.user.PK, Bot: me.bot, ThreadTS: said.thread, Broadcast: said.broadcast, Subtype: said.subtype,
		Text: said.text, Blocks: said.blocks, Attachments: said.attachments, Metadata: said.metadata, ClientMsgID: said.client, Once: said.once, Marks: said.marks}
	if said.author.PK != 0 {
		message.User, message.Bot = said.author.PK, said.bot
	}
	if said.thread != 0 && said.broadcast && said.subtype == "" {
		message.Subtype = "thread_broadcast"
	}
	return message
}

// saidAlready answers with the message the caller's screen sent here under
// an ID before, nil when there was none — or, only asked whether there was,
// that none was found. One deleted since isn't made to stand again.
func (w *web) saidAlready(ctx context.Context, me caller, channel store.Channel, client string, asked bool) (slackapi.Result, error) {
	ts, gone, err := me.data.SentAs(ctx, channel.PK, me.user.PK, client)
	if err == nil && gone {
		return nil, slackapi.Refuse("message_deleted")
	}
	if err == nil && ts == 0 && asked {
		return nil, slackapi.Refuse("message_not_found")
	}
	if err != nil || ts == 0 {
		return nil, err
	}
	stands, object, err := w.standing(ctx, me, channel, ts)
	if err != nil {
		return nil, err
	}
	object.goesOut(me.app != "")
	return slackapi.Answer(chatPostMessageAnswer{Channel: channel.ID, TS: store.TS(stands.TS), Message: object}), nil
}
