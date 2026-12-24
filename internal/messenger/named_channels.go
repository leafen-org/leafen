package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// A message may name a channel to those who don't read it: a card says which
// one its original was forwarded from (share.go) or which code channel an
// agent made of the message (agent_channel_origin.go), and a mention an app
// wrote or a Slack export brought may have the channel's name in it
// (<#C…|name>). Both are kept with the message, as the name was then, and
// whoever reads the message needn't read that channel — a private one they
// aren't in, another workspace's, for a guest or a frontline member any but
// their own. So a channel's name is told only to those who read it now, by the
// one rule of that (store.Reads); to anyone else it is empty, in messages kept
// before as in new ones, and the screens call it a private channel, as they do
// a mention with no name in it. It is decided as a message goes out, where all
// of them go out: an answer of the Web API (channelsNamed), an event of the
// live line (shownLive), what an app is told (apps.spread, interact), what a
// workflow begins with (varsNamed), what goes to another server
// (federation.named), and a workspace's export.

// channelNameKey is the field that holds the name of a card's channel; its ID
// is beside it (channel_id).
const channelNameKey = "channel_name"

var (
	channelNamed = []byte(`"` + channelNameKey + `"`)
	// mentionBegins is how JSON writes the start of a channel's mention.
	mentionBegins = []byte(`\u003c#`)
	// namedMention is a mention with the channel's name in it.
	namedMention = regexp.MustCompile(`<#([A-Z0-9]+)\|[^<>]+>`)
)

// mayName says whether a value, as its JSON, may name a channel in a card or
// a mention: most say so at once that they don't.
func mayName(said []byte) bool {
	if bytes.Contains(said, channelNamed) {
		return true
	}
	for {
		at := bytes.Index(said, mentionBegins)
		if at < 0 {
			return false
		}
		said = said[at+len(mentionBegins):]
		if end := bytes.IndexAny(said, `|\"`); end > 0 && said[end] == '|' {
			return true
		}
	}
}

// eachNamed goes through a plain value (slackapi.Plain) and asks of each
// channel a card or a mention in it names whether the name stays (keeps),
// taking out those that don't.
func eachNamed(node any, carded bool, keeps func(channel string) bool) any {
	switch node := node.(type) {
	case string:
		if !strings.Contains(node, "<#") {
			return node
		}
		return namedMention.ReplaceAllStringFunc(node, func(mention string) string {
			channel, _, _ := strings.Cut(strings.TrimPrefix(mention, "<#"), "|")
			if keeps(channel) {
				return mention
			}
			return "<#" + channel + "|>"
		})
	case []any:
		for at, one := range node {
			node[at] = eachNamed(one, carded, keeps)
		}
	case map[string]any:
		if name, _ := node[channelNameKey].(string); carded && name != "" {
			if channel, _ := node["channel_id"].(string); !keeps(channel) {
				node[channelNameKey] = ""
			}
		}
		for key, value := range node {
			node[key] = eachNamed(value, carded || key == "attachments", keeps)
		}
	}
	return node
}

// namedOn are the IDs of the channels a plain value names, each once.
func namedOn(plain any) []string {
	named := []string{}
	eachNamed(plain, false, func(channel string) bool {
		if !slices.Contains(named, channel) {
			named = append(named, channel)
		}
		return true
	})
	slices.Sort(named)
	return named
}

// plainNamed is a value as its JSON says it where it may name a channel, nil
// where nothing in it does.
func plainNamed(value map[string]any) (map[string]any, error) {
	said, err := json.Marshal(value)
	if err != nil || !mayName(said) {
		return nil, err
	}
	plain, err := slackapi.Plain(value)
	if err != nil {
		return nil, err
	}
	fields, _ := plain.(map[string]any)
	return fields, nil
}

// namedTo is what carries messages — an event, one message — as someone who
// may read it is told it: a person or a bot (their user) by what they read in
// the file as given.
func namedTo(ctx context.Context, data *store.Store, viewer int64, value map[string]any) (map[string]any, error) {
	plain, err := plainNamed(value)
	if err != nil || plain == nil {
		return value, err
	}
	reads, err := data.Reads(ctx, viewer, namedOn(plain))
	if err != nil {
		return nil, err
	}
	eachNamed(plain, false, func(channel string) bool { return reads[channel] })
	return plain, nil
}

// varsNamed is what a run of a workflow begins with as whoever its steps are
// done as reads it — an app's bot, or who published it: its steps carry the
// words out of here, to an app's function or a spreadsheet's row.
func (engine *workflowEngine) varsNamed(ctx context.Context, data *store.Store, workflow store.Workflow, vars workflowdoc.Vars) (workflowdoc.Vars, error) {
	said, err := json.Marshal(vars)
	if err != nil || !mayName(said) {
		return vars, err
	}
	as, err := engine.turn(ctx, data, workflow, nil, nil)
	if err != nil {
		// None of its steps is done: the run ends saying why.
		return workflowdoc.Vars{}, nil
	}
	named, err := namedTo(ctx, as.me.data, as.me.user.PK, map[string]any{"vars": vars})
	if err != nil {
		return nil, err
	}
	if said, err = json.Marshal(named["vars"]); err != nil {
		return nil, err
	}
	read := workflowdoc.Vars{}
	return read, json.Unmarshal(said, &read)
}

// namedAmong is what carries messages with the names of those channels alone
// that keep it.
func namedAmong(value map[string]any, keeps func(channel string) bool) (map[string]any, error) {
	plain, err := plainNamed(value)
	if err != nil || plain == nil {
		return value, err
	}
	eachNamed(plain, false, keeps)
	return plain, nil
}

// channelsNamed is a method's answer as its caller is given it, the last step
// of every one (slackapi.API.Shown): few answers name a channel so, and the
// others go as they were written. A caller not known reads nothing. What the
// administration's methods answer stays whole: administrators find every
// channel by them.
func (w *web) channelsNamed(ctx context.Context, call *slackapi.Call, said []byte) ([]byte, error) {
	if !mayName(said) || strings.HasPrefix(call.Method, "admin.") {
		return said, nil
	}
	var plain any
	decoder := json.NewDecoder(bytes.NewReader(said))
	decoder.UseNumber()
	if err := decoder.Decode(&plain); err != nil {
		return nil, err
	}
	named := namedOn(plain)
	if len(named) == 0 {
		return said, nil
	}
	reads := map[string]bool{}
	if call.Authed {
		me, err := w.people.member(ctx, call)
		if refusal := (*slackapi.Error)(nil); err != nil && !errors.As(err, &refusal) {
			return nil, err
		}
		if err == nil {
			if reads, err = me.data.Reads(ctx, me.user.PK, named); err != nil {
				return nil, err
			}
		}
	}
	return json.Marshal(eachNamed(plain, false, func(channel string) bool { return reads[channel] }))
}

// namedLive puts, in what some of an event's people hear in its place (own),
// the event without the names it has of channels they don't read: one event
// for all who miss the same names.
func namedLive(ctx context.Context, data *store.Store, accounts []string, event realtime.Event, own map[string]realtime.Event) error {
	plain, err := plainNamed(event)
	if err != nil || plain == nil {
		return err
	}
	named := namedOn(plain)
	if len(named) == 0 {
		return nil
	}
	readers, err := data.ReadersOf(ctx, named)
	if err != nil {
		return err
	}
	told := map[string]realtime.Event{}
	for _, account := range accounts {
		theirs, apart := own[account]
		if apart && theirs == nil {
			continue
		}
		missed := []string{}
		for _, channel := range named {
			if !readers[channel][account] {
				missed = append(missed, channel)
			}
		}
		if len(missed) == 0 {
			continue
		}
		alike := strings.Join(missed, " ")
		if fields, made := told[alike]; made && !apart {
			own[account] = fields
			continue
		}
		if !apart {
			theirs = event
		}
		fields, err := namedAmong(theirs, func(channel string) bool { return !slices.Contains(missed, channel) })
		if err != nil {
			return err
		}
		if own[account] = fields; !apart {
			told[alike] = fields
		}
	}
	return nil
}
