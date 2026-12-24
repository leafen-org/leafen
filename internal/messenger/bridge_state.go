package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/slackline"
	"leafen.org/leafen/internal/messenger/store"
)

// How each joined channel stands, and how the line to Slack does. Slack tells
// an app nothing of a channel it was taken out of, so the line looks every
// little while which channels it is still in. One it is out of has stopped:
// both sides' words wait, its people here and the administrators are told why,
// and once the app is back what was missed comes first.

// outOfIt are refusals that say the app isn't in a channel there, or that
// nobody writes in it: nothing goes either way until that changes.
var outOfIt = []string{"not_in_channel", "channel_not_found", "is_archived"}

// appRefused are refusals of the app itself, whatever it asks.
var appRefused = []string{"invalid_auth", "not_authed", "account_inactive", "token_revoked", "token_expired", "missing_scope", "not_allowed_token_type"}

// tokenRefused are those of a token Slack no longer takes.
var tokenRefused = appRefused[:5]

const (
	// turnedAway is a channel there that doesn't take what is said here (who
	// may post in it was narrowed, say); what is said there still comes.
	turnedAway = "turned_away"
	// awaitsWord is a channel that had stopped before how far it had been
	// heard was kept, whose app is back: an administrator says whether what
	// was missed is brought.
	awaitsWord = "awaits_word"
	// unreachable is Slack not answering at all.
	unreachable = "unreachable"
)

// stopped says whether nothing goes either way for a channel's trouble.
func stopped(trouble string) bool { return trouble != "" && trouble != turnedAway }

// lookEvery is how often a line looks which channels its app is in.
const lookEvery = time.Minute

// whyOf is a refusal of Slack's by its name, for the administrators.
func whyOf(err error) string {
	for _, code := range slices.Concat(appRefused, outOfIt) {
		if slackline.Refused(err, code) {
			return code
		}
	}
	if slackline.Refused(err) {
		return turnedAway
	}
	return unreachable
}

// trouble notes why the line isn't working: why it hears nothing of Slack
// (deaf), or why Slack doesn't take its calls (mute), "" for either that is
// well; and has the administrators' screens say so.
func (line *slackLine) trouble(ctx context.Context, change func(deaf, mute *string)) {
	line.mu.Lock()
	change(&line.deaf, &line.mute)
	why := line.deaf
	if why == "" || why == unreachable && line.mute != "" {
		why = line.mute
	}
	same := line.link.Trouble == why
	line.link.Trouble = why
	line.mu.Unlock()
	if same {
		return
	}
	_ = line.data.Write(ctx, func(writer *store.Writer) error { return writer.SlackTrouble(line.link.ID, why) })
	line.changed(ctx)
	// An app Slack refuses is in none of its channels.
	if slices.Contains(appRefused, why) {
		for _, bridge := range line.channels(ctx) {
			line.stop(ctx, bridge.ID, why)
		}
	}
}

// changed has the administrators' screens read how the connection stands.
func (line *slackLine) changed(ctx context.Context) {
	line.bridges.web.sendToWorkspace(ctx, line.me(store.User{}), realtime.Event{"type": "bridge_changed"})
}

// bridge is one of the line's channels as it stands now, false for one that
// is joined no more.
func (line *slackLine) bridge(ctx context.Context, id string) (store.Bridge, bool) {
	for _, one := range line.channels(ctx) {
		if one.ID == id {
			return one, true
		}
	}
	return store.Bridge{}, false
}

// stop notes why a channel doesn't go on, and says so in it: whoever writes
// there reads that it doesn't reach Slack.
func (line *slackLine) stop(ctx context.Context, id, why string) {
	line.turning.Lock()
	defer line.turning.Unlock()
	bridge, joined := line.bridge(ctx, id)
	if !joined || bridge.Trouble == why || bridge.Trouble == awaitsWord && why != awaitsWord {
		return
	}
	if line.data.Write(ctx, func(writer *store.Writer) error { return writer.BridgeTrouble(id, why) }) != nil {
		return
	}
	line.changed(ctx)
	// Said once: what it stopped for may change while it stands still.
	if bridge.Trouble == "" {
		line.bridges.web.sayBridge(ctx, line.me(store.User{}), bridge, bridgeSaid{State: "stopped", Why: why})
	}
}

// goOn notes that a channel goes on, and says so in it, with how many
// messages from there took their places among what was said here meanwhile;
// unread is that Slack didn't let the app read what was missed.
func (line *slackLine) goOn(ctx context.Context, id string, late int, unread bool) {
	line.turning.Lock()
	defer line.turning.Unlock()
	bridge, joined := line.bridge(ctx, id)
	if !joined || bridge.Trouble == "" {
		if joined && late > 0 {
			line.bridges.web.sayBridge(ctx, line.me(store.User{}), bridge, bridgeSaid{State: "filled", Count: late})
		}
		return
	}
	if line.data.Write(ctx, func(writer *store.Writer) error { return writer.BridgeTrouble(id, "") }) != nil {
		return
	}
	line.changed(ctx)
	line.bridges.web.sayBridge(ctx, line.me(store.User{}), bridge, bridgeSaid{State: "back", Count: late, Unread: unread})
	line.waken()
}

// waken has the sender look for what is to go.
func (line *slackLine) waken() {
	select {
	case line.wake <- struct{}{}:
	default:
	}
}

// lookNow has the line look at once, once what came before is done.
func (line *slackLine) lookNow() {
	select {
	case line.in <- line.look:
	default:
	}
}

// looking has the line look every little while for as long as it is open.
func (line *slackLine) looking(ctx context.Context) {
	every := time.NewTicker(lookEvery)
	defer every.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-every.C:
			line.lookNow()
			line.waken()
		}
	}
}

// look sees which channels the app is in on Slack: one it is out of stops,
// one it is back in has what was missed brought and goes on, and so has any
// the line isn't sure it has heard all of (behind).
func (line *slackLine) look(ctx context.Context) error {
	in, err := line.rooms(ctx)
	if err != nil {
		if why := whyOf(err); why != unreachable {
			line.trouble(ctx, func(_, mute *string) { *mute = why })
		} else if line.missedLooks++; line.missedLooks >= tries {
			line.trouble(ctx, func(_, mute *string) { *mute = why })
		}
		return err
	}
	line.missedLooks = 0
	line.trouble(ctx, func(_, mute *string) { *mute = "" })
	var failed error
	for _, bridge := range line.channels(ctx) {
		there, member := in[bridge.Channel]
		switch {
		case !member || there.Archived:
			why := "is_archived"
			if !there.Archived {
				if why, err = line.whyOut(ctx, bridge); err != nil {
					failed = err
					continue
				}
			}
			line.stop(ctx, bridge.ID, why)
		case bridge.Trouble == awaitsWord:
		case stopped(bridge.Trouble) && bridge.Heard == 0:
			line.stop(ctx, bridge.ID, awaitsWord)
		case stopped(bridge.Trouble) || line.behind[bridge.ID]:
			if err := line.fill(ctx, bridge); err != nil {
				failed = err
			}
		}
	}
	return failed
}

// rooms are the channels on Slack its app is in, by their IDs.
func (line *slackLine) rooms(ctx context.Context) (map[string]slackChannel, error) {
	in := map[string]slackChannel{}
	for cursor := ""; ; {
		page := struct {
			Channels []slackChannel `json:"channels"`
			More     struct {
				Cursor string `json:"next_cursor"`
			} `json:"response_metadata"`
		}{}
		if err := line.slack.Call(ctx, "users.conversations", map[string]any{"types": "public_channel,private_channel", "limit": 999, "cursor": cursor}, &page); err != nil {
			return nil, err
		}
		for _, one := range page.Channels {
			in[one.ID] = one
		}
		if cursor = page.More.Cursor; cursor == "" {
			return in, nil
		}
	}
}

// whyOut is why the app isn't in a channel there, as its own record says.
func (line *slackLine) whyOut(ctx context.Context, bridge store.Bridge) (string, error) {
	if stopped(bridge.Trouble) && slices.Contains(outOfIt, bridge.Trouble) {
		return bridge.Trouble, nil
	}
	answer := struct {
		Channel slackChannel `json:"channel"`
	}{}
	err := line.slack.Call(ctx, "conversations.info", map[string]any{"channel": bridge.Channel}, &answer)
	switch {
	case slackline.Refused(err, outOfIt...):
		return whyOf(err), nil
	case err != nil && !slackline.Refused(err):
		return "", err
	case answer.Channel.Archived:
		return "is_archived", nil
	}
	return "not_in_channel", nil
}

// within does something a channel's event on Slack asks for, as the channel
// stands: nothing where it waits for an administrator's word; and an event of
// one that had stopped says its app is back, so what was missed comes first.
func (line *slackLine) within(ctx context.Context, id string, do func(context.Context, store.Bridge) error) error {
	bridge, joined := line.bridge(ctx, id)
	if joined && stopped(bridge.Trouble) && bridge.Trouble != awaitsWord {
		if err := line.look(ctx); err != nil {
			return err
		}
		bridge, joined = line.bridge(ctx, id)
	}
	if !joined || stopped(bridge.Trouble) {
		return nil
	}
	return do(ctx, bridge)
}

// bridgeSubtype is a line the messenger writes in a channel joined to Slack:
// that it was joined, that it stopped, went on again or was left, or that
// messages from there came late. Its words are in English, for apps; what
// happened is in its metadata, for the screens to say in their reader's
// language.
const bridgeSubtype = "slack_bridge"

// bridgeSaid is what such a line tells.
type bridgeSaid struct {
	// State is joined, stopped, back, filled or left.
	State string `json:"state"`
	// Channel is the channel's name on Slack.
	Channel string `json:"channel"`
	// Why is what it stopped for (Bridge.Trouble), and Count how many
	// messages from there took their places here.
	Why   string `json:"why,omitempty"`
	Count int    `json:"count,omitempty"`
	// Unread is that Slack didn't let the app read what was said meanwhile.
	Unread bool `json:"unread,omitempty"`
	// User is who joined or left it.
	User string `json:"user,omitempty"`
}

// words are the line's, for readers with no screen of the messenger's.
func (said bridgeSaid) words() string {
	there := "#" + said.Channel + " on Slack"
	count := strconv.Itoa(said.Count) + " messages"
	if said.Count == 1 {
		count = "1 message"
	}
	switch said.State {
	case "joined":
		return "This channel is now joined to " + there + ". What is said in one shows in the other."
	case "stopped":
		return "This channel no longer reaches " + there + ". What is said here goes there once it does again."
	case "back":
		if said.Unread {
			return "This channel reaches " + there + " again. What was said there meanwhile couldn't be read."
		}
		if said.Count > 0 {
			return "This channel reaches " + there + " again. " + count + " from there were put in at the time they were said."
		}
		return "This channel reaches " + there + " again."
	case "filled":
		return count + " from " + there + " came late, and were put in at the time they were said."
	}
	return "This channel is no longer joined to " + there + "."
}

// sayBridge writes a line of how a channel's joining stands in it.
func (w *web) sayBridge(ctx context.Context, me caller, bridge store.Bridge, said bridgeSaid) {
	channel, err := me.data.ChannelByPK(ctx, 0, bridge.Conversation)
	if err != nil || channel.Archived {
		return
	}
	said.Channel = bridge.Name
	event, _ := json.Marshal(map[string]any{"event_type": bridgeSubtype, "event_payload": said})
	metadata, _ := json.Marshal(map[string]string{"slackbot": "1", "event": string(event)})
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) (err error) {
		ts, err = writer.Post(store.Message{Conversation: channel.PK, Subtype: bridgeSubtype, Text: said.words(), Metadata: string(metadata), At: w.now()})
		if err == nil && me.user.PK != 0 {
			err = writer.ReadOwn(channel.PK, me.user.PK, 0, ts)
		}
		return err
	}); err != nil {
		return
	}
	if posted, err := me.data.Message(ctx, channel.PK, ts); err == nil {
		w.sendMessage(ctx, me, channel, messageObject(posted, nil, me.workspace.ID))
	}
}

// joinedOn says on a channel's object which channel on Slack it is joined to,
// for whoever reads it: what is said here is read there too.
func joinedOn(ctx context.Context, me caller, channel store.Channel, object *conversationWire) error {
	bridge, err := me.data.BridgeOn(ctx, channel.PK)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	object.SlackChannel, object.SlackStopped = bridge.Name, stopped(bridge.Trouble)
	return err
}

// slackChannelIn is a channel on Slack its app is in, joined now where it
// may join it by itself: a public one.
func slackChannelIn(ctx context.Context, slack *slackline.Client, id string) (slackChannel, error) {
	answer := struct {
		Channel slackChannel `json:"channel"`
	}{}
	if err := slack.Call(ctx, "conversations.info", map[string]any{"channel": id}, &answer); err != nil {
		return slackChannel{}, slackSays(err, "slack_channel_not_found")
	}
	there := answer.Channel
	switch {
	case there.Archived:
		return there, slackapi.Refuse("slack_is_archived")
	case there.Member:
		return there, nil
	case there.Private:
		return there, slackapi.Refuse("slack_not_in_channel")
	}
	if err := slack.Call(ctx, "conversations.join", map[string]any{"channel": there.ID}, nil); err != nil {
		return there, slackSays(err, "slack_not_in_channel")
	}
	return there, nil
}

// bridgesResume has a channel that stopped go on, its app back in it — which
// joins a public channel by itself —, with what was said on either side
// meanwhile (missed), or from now on alone.
func (w *web) bridgesResume(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, link, err := w.linkedAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	bridge, err := bridgeAsked(ctx, me, link, call)
	if err != nil {
		return nil, err
	}
	bot, err := me.data.Unseal(link.BotToken)
	if err != nil {
		return nil, err
	}
	if _, err := slackChannelIn(ctx, w.bridges.client(bot), bridge.Channel); err != nil {
		return nil, err
	}
	if bridge.Trouble == "" {
		return w.bridgesInfo(ctx, call)
	}
	since := bridge.Heard
	if arg(call, "missed") != "true" {
		since = w.now().UnixMicro()
	} else if since == 0 {
		if since, err = heardOnce(ctx, me.data, bridge); err != nil {
			return nil, err
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if arg(call, "missed") != "true" {
			if err := errors.Join(writer.SentAll(bridge), writer.ForgetOutgoing(bridgeTarget(bridge.ID))); err != nil {
				return err
			}
		}
		// Heard so far, it goes on as the line looks.
		if err := errors.Join(writer.HeardUpTo(bridge.ID, since), writer.BridgeTrouble(bridge.ID, "not_in_channel")); err != nil {
			return err
		}
		return w.auditBridge(writer, me, "slack_channel_connected", link, map[string]any{"slack_channel": bridge.Channel})
	}); err != nil {
		return nil, err
	}
	w.bridges.mu.Lock()
	line := w.bridges.lines[me.workspace.ID]
	w.bridges.mu.Unlock()
	if line != nil {
		line.lookNow()
	}
	return w.bridgesInfo(ctx, call)
}

// bridgeAsked is the joined channel a call names (id).
func bridgeAsked(ctx context.Context, me caller, link store.SlackLink, call *slackapi.Call) (store.Bridge, error) {
	bridges, err := me.data.Bridges(ctx, link.Team)
	if err != nil {
		return store.Bridge{}, err
	}
	at := slices.IndexFunc(bridges, func(one store.Bridge) bool { return one.ID == arg(call, "id") })
	if at < 0 {
		return store.Bridge{}, slackapi.Refuse("bridge_not_found")
	}
	return bridges[at], nil
}
