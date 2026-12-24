package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/slackline"
	"leafen.org/leafen/internal/messenger/store"
)

// Bridges join channels here to channels of a workspace on Slack while its
// people move: what is said, changed, taken back and reacted to in one is so
// in the other, under its writer's name. Slack's side is an app the company
// makes in its own workspace (its administrators approve it there), which
// this server connects to, so nothing here needs to be reached from outside.

// bridges keeps each joined workspace's line to Slack.
type bridges struct {
	web *web
	// base is Slack's API address, another server's in a test.
	base string
	mu   sync.Mutex
	// lines are by workspace, joined by a channel's ID here.
	lines  map[string]*slackLine
	joined map[string]bridged
	again  chan struct{}
	// wrote counts reactions the bridges just put here themselves, so they
	// don't go back where they came from.
	wrote map[string]int
}

type bridged struct {
	line   *slackLine
	bridge store.Bridge
}

// slackLine is one workspace joined to one on Slack.
type slackLine struct {
	bridges   *bridges
	data      *store.Store
	link      store.SlackLink
	workspace store.Workspace
	slack     *slackline.Client
	app       *slackline.Client
	// in are what happened there, each done in turn (what happened here
	// waits in the outbox); wake says there are messages to send.
	in   chan func(context.Context) error
	wake chan struct{}
	// behind are the channels of which something said there may not have come
	// (fill), among how many of those that came late took their places before
	// what was said here since, and missedLooks how often in a row Slack
	// didn't answer (look): the receiver's alone.
	behind      map[string]bool
	among       map[string]int
	missedLooks int
	// first is how far those channels had been heard that were joined before
	// that was kept, read before anything more goes there.
	first map[string]int64
	// turning is held as a channel stops or goes on, said once.
	turning sync.Mutex
	// faces are people's pictures on Slack, asked are people here already
	// looked for there.
	mu    sync.Mutex
	faces map[string]string
	asked map[string]bool
	// deaf is why nothing is heard of Slack, and mute why it doesn't take
	// calls, "" for either that is well.
	deaf, mute string
	// saying is held from a message's going there until its pair is
	// written: what Slack tells of it meanwhile — an answer in its thread,
	// a reaction, its deletion — can come before its answer to us does.
	saying sync.Mutex
}

func newBridges(w *web) *bridges {
	return &bridges{web: w, base: slackline.Slack, lines: map[string]*slackLine{}, joined: map[string]bridged{}, again: make(chan struct{}, 1), wrote: map[string]int{}}
}

// anew has the lines opened again: a workspace was joined or left, or a
// channel was.
func (bridges *bridges) anew() {
	select {
	case bridges.again <- struct{}{}:
	default:
	}
}

// run keeps the lines open on the messenger's file as it is.
func (bridges *bridges) run() {
	var data *store.Store
	stop := func() {}
	look := time.NewTicker(3 * time.Second)
	defer look.Stop()
	for {
		changed := bridges.web.service.Data() != data
		if !changed {
			select {
			case <-look.C:
				continue
			case <-bridges.again:
			case <-bridges.web.loops.over():
				// What its lines are at ends as the file closes.
				return
			}
		}
		stop()
		ctx, cancel := context.WithCancel(bridges.web.loops.ctx())
		stop = cancel
		data = bridges.web.service.Data()
		bridges.open(ctx, data)
	}
}

// open opens a line for each workspace joined to Slack.
func (bridges *bridges) open(ctx context.Context, data *store.Store) {
	lines, joined := map[string]*slackLine{}, map[string]bridged{}
	if data != nil {
		links, err := data.SlackLinks(ctx)
		if err == nil && len(links) > 0 {
			workspaces, err := data.Workspaces(ctx)
			for _, link := range links {
				for _, workspace := range workspaces {
					if err != nil || workspace.ID != link.Workspace {
						continue
					}
					bot, unread := data.Unseal(link.BotToken)
					app, also := data.Unseal(link.AppToken)
					if unread = errors.Join(unread, also); unread != nil {
						guard.Failed("a Slack bridge's tokens", unread)
						if link.Trouble != unreadable {
							_ = data.Write(ctx, func(writer *store.Writer) error { return writer.SlackTrouble(link.ID, unreadable) })
						}
						continue
					}
					line := &slackLine{bridges: bridges, data: data, link: link, workspace: workspace, slack: bridges.client(bot), app: bridges.client(app),
						in: make(chan func(context.Context) error, 4096), wake: make(chan struct{}, 1), faces: map[string]string{}, asked: map[string]bool{},
						behind: map[string]bool{}, among: map[string]int{}, first: map[string]int64{}}
					lines[workspace.ID] = line
					for _, bridge := range line.channels(ctx) {
						if channel, err := data.ChannelByPK(ctx, 0, bridge.Conversation); err == nil {
							joined[channel.ID] = bridged{line: line, bridge: bridge}
						}
						if bridge.Heard == 0 {
							line.first[bridge.ID], _ = heardOnce(ctx, data, bridge)
						}
					}
				}
			}
		}
	}
	bridges.mu.Lock()
	bridges.lines, bridges.joined = lines, joined
	bridges.mu.Unlock()
	for _, line := range lines {
		guard.Go("bridge listening", func() { line.listen(ctx) })
		guard.Go("bridge receiving", func() { line.receive(ctx) })
		guard.Go("bridge sending", func() { line.send(ctx) })
		guard.Go("bridge looking", func() { line.looking(ctx) })
	}
}

func (bridges *bridges) client(token string) *slackline.Client {
	client := slackline.New(token)
	client.Base = bridges.base
	return client
}

func (line *slackLine) channels(ctx context.Context) []store.Bridge {
	found, err := line.data.Bridges(ctx, line.link.Team)
	if err != nil {
		return nil
	}
	return found
}

// me is whoever wrote or did something on Slack, as a caller here.
func (line *slackLine) me(who store.User) caller {
	return caller{data: line.data, user: who, workspace: line.workspace}
}

// hear takes what happened here for the channels that are joined; it
// doesn't wait.
func (bridges *bridges) hear(event realtime.Event) {
	kind, _ := event["type"].(string)
	if kind != "message" && kind != "reaction_added" && kind != "reaction_removed" {
		return
	}
	bridges.mu.Lock()
	to, ok := bridges.joined[channelOfEvent(event)]
	bridges.mu.Unlock()
	if !ok {
		return
	}
	var job bridgeJob
	switch subtype, _ := event["subtype"].(string); {
	case kind != "message":
		var ok bool
		if job, ok = to.line.reactionOut(event); !ok {
			return
		}
	case subtype == "message_changed":
		message, _ := event["message"].(map[string]any)
		ts, _ := message["ts"].(string)
		if message["edited"] == nil {
			return
		}
		job = bridgeJob{Kind: "change", TS: ts}
	case subtype == "message_deleted":
		ts, _ := event["deleted_ts"].(string)
		job = bridgeJob{Kind: "delete", TS: ts}
	default:
		to.line.waken()
		return
	}
	// Written down, never let go: done in its order by the line's sender.
	job.Bridge = to.bridge.ID
	bridges.web.outbox.put(bridgeTarget(to.bridge.ID), job)
	to.line.waken()
}

// listen hears what happens on Slack for as long as the line is open.
func (line *slackLine) listen(ctx context.Context) {
	give := func(job func(context.Context) error) {
		select {
		case line.in <- job:
		case <-ctx.Done():
		}
	}
	// lost counts the connections in a row that couldn't be made.
	lost := 0
	line.app.Lost = func(error) {
		if lost++; lost >= tries {
			line.trouble(ctx, func(deaf, _ *string) { *deaf = unreachable })
		}
	}
	err := slackline.Listen(ctx, line.app, func() {
		lost = 0
		line.trouble(ctx, func(deaf, _ *string) { *deaf = "" })
		// What was said before the line stood comes before what it hears.
		give(func(ctx context.Context) error {
			for _, bridge := range line.channels(ctx) {
				line.behind[bridge.ID] = true
			}
			return line.look(ctx)
		})
	}, func(raw json.RawMessage) {
		event := slackEvent{}
		if json.Unmarshal(raw, &event) != nil {
			return
		}
		if job := line.heard(event); job != nil {
			give(job)
		}
	})
	if ctx.Err() == nil && err != nil {
		line.trouble(ctx, func(deaf, _ *string) { *deaf = whyOf(err) })
	}
}

// afterSaying waits for a message going there now to be paired: what Slack
// tells of one of ours can come before its answer to us does.
func (line *slackLine) afterSaying() {
	line.saying.Lock()
	line.saying.Unlock()
}

// paired is where a message on Slack is here (BridgedTime), once a message
// going there now is paired when it is found nowhere.
func (line *slackLine) paired(ctx context.Context, bridge store.Bridge, remote string, at int64) (int64, error) {
	if local, err := line.data.BridgedTime(ctx, bridge, remote, at); err != nil || local != 0 {
		return local, err
	}
	line.afterSaying()
	return line.data.BridgedTime(ctx, bridge, remote, at)
}

// tries is how often something that failed on the way is tried again.
const tries = 4

// receive does what came from Slack, in its order.
func (line *slackLine) receive(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-line.in:
			line.attempt(ctx, job)
		}
	}
}

// attempt does something, again after a while when the way failed; what
// Slack refuses is let go. It returns the way's failure, given up.
func (line *slackLine) attempt(ctx context.Context, job func(context.Context) error) error {
	for try := 1; ; try++ {
		err := job(ctx)
		if err == nil || slackline.Refused(err) {
			return nil
		}
		if ctx.Err() != nil || try == tries {
			return err
		}
		select {
		case <-time.After(time.Duration(try*try) * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// send says there what is said here, in its order: what was said while the
// line was down first.
func (line *slackLine) send(ctx context.Context) {
	wait, failed := time.Second, 0
	line.wake <- struct{}{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-line.wake:
		}
		err := line.sayAll(ctx)
		if err == nil {
			wait, failed = time.Second, 0
			continue
		}
		switch {
		case slackline.Refused(err, tokenRefused...):
			line.trouble(ctx, func(_, mute *string) { *mute = whyOf(err) })
			wait = 5 * time.Minute
		case slackline.Refused(err):
			wait = 5 * time.Minute
		default:
			if failed++; failed >= tries {
				line.trouble(ctx, func(_, mute *string) { *mute = unreachable })
			}
		}
		guard.After(wait, "bridge woken", line.waken)
		wait = min(2*wait, 5*time.Minute)
	}
}

// sayAll says there what is new here, and does the changes written down, a
// channel at a time: one that has stopped waits, and holds back no other.
func (line *slackLine) sayAll(ctx context.Context) error {
	var failed error
	for _, bridge := range line.channels(ctx) {
		if stopped(bridge.Trouble) {
			continue
		}
		err := line.sayNew(ctx, bridge)
		if err == nil {
			// A change of what is yet to be said waited for it to be.
			err = line.sendKept(ctx, bridge)
		}
		switch {
		case err == nil:
			if bridge.Trouble == turnedAway {
				line.goOn(ctx, bridge.ID, 0, false)
			}
			continue
		case slackline.Refused(err, outOfIt...):
			// The line sees when its app is back in it (look).
			line.stop(ctx, bridge.ID, whyOf(err))
			continue
		case slackline.Refused(err) && !slackline.Refused(err, tokenRefused...):
			line.stop(ctx, bridge.ID, turnedAway)
		}
		failed = err
	}
	return failed
}

// slackEvent is what Slack says happened.
type slackEvent struct {
	Type      string              `json:"type"`
	Subtype   string              `json:"subtype"`
	Channel   string              `json:"channel"`
	DeletedTS string              `json:"deleted_ts"`
	Changed   slackexport.Message `json:"message"`
	User      string              `json:"user"`
	Reaction  string              `json:"reaction"`
	Item      struct {
		Type    string `json:"type"`
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	} `json:"item"`
	raw json.RawMessage
}

func (event *slackEvent) UnmarshalJSON(raw []byte) error {
	type plain slackEvent
	if err := json.Unmarshal(raw, (*plain)(event)); err != nil {
		return err
	}
	event.raw = append(json.RawMessage{}, raw...)
	return nil
}

// heard is what an event of Slack's asks for here, nil for nothing.
func (line *slackLine) heard(event slackEvent) func(context.Context) error {
	channel := event.Channel
	if event.Type != "message" {
		channel = event.Item.Channel
	}
	var bridge store.Bridge
	line.bridges.mu.Lock()
	for _, one := range line.bridges.joined {
		if one.line == line && one.bridge.Channel == channel {
			bridge = one.bridge
		}
	}
	line.bridges.mu.Unlock()
	if bridge.ID == "" {
		return nil
	}
	do := line.asks(event)
	if do == nil {
		return nil
	}
	return func(ctx context.Context) error { return line.within(ctx, bridge.ID, do) }
}

// asks is what an event of Slack's in a joined channel asks for here, nil
// for nothing.
func (line *slackLine) asks(event slackEvent) func(context.Context, store.Bridge) error {
	switch {
	case event.Type == "reaction_added" || event.Type == "reaction_removed":
		if event.User == line.link.BotUser || event.Item.Type != "message" {
			return nil
		}
		return func(ctx context.Context, bridge store.Bridge) error {
			return line.reactionIn(ctx, bridge, event.Item.TS, event.Reaction, event.User, event.Type == "reaction_added")
		}
	case event.Type != "message":
		return nil
	case event.Subtype == "message_changed":
		return func(ctx context.Context, bridge store.Bridge) error { return line.changeIn(ctx, bridge, event.Changed) }
	case event.Subtype == "message_deleted":
		return func(ctx context.Context, bridge store.Bridge) error {
			return line.deleteIn(ctx, bridge, event.DeletedTS)
		}
	}
	message := slackexport.Message{}
	if json.Unmarshal(event.raw, &message) != nil {
		return nil
	}
	return func(ctx context.Context, bridge store.Bridge) error { return line.messageIn(ctx, bridge, message) }
}
