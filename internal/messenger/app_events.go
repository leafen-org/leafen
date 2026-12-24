package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What apps are told of, as Slack's Events API tells them: the events their
// manifests name, of what their bot — or a person they act for — may see,
// at their own address, signed and tried again as that API does, or over the
// connection they open (Socket Mode).

// apps knows the apps installed and tells them things.
type apps struct {
	web *web
	mu  sync.Mutex
	// known are the installations with what each hears, read once until
	// something of an app changes.
	known  []heardBy
	loaded *store.Store
	// changes count what was forgotten, so a list read before it isn't kept.
	changes int
	// wake says deliveries wait; the rest is how they are told (app_deliver.go):
	// the installations being told theirs, each with the signal that more came,
	// the places for requests to their addresses, and who left the last unanswered.
	wake              chan struct{}
	telling           map[string]chan struct{}
	places, fewPlaces chan struct{}
	unanswered        map[string]bool
	// sockets are the connections apps opened, by app.
	sockets map[string][]*appSocket
	tickets map[string]socketTicket
	// triggers, responses and alone are what people just did with apps: what
	// may open a window, where an app answers, and what it showed one person.
	triggers  map[string]trigger
	responses map[string]*responding
	alone     map[string]shownAlone
	// streams are messages apps are still writing, and statuses what apps
	// say they are at.
	streams  map[string]*streamed
	statuses map[string]assistStatus
}

// heardBy is an installation as its events are told it.
type heardBy struct {
	app          store.App
	manifest     appdoc.Manifest
	installation store.Installation
	workspace    store.Workspace
	bot          store.Person
	// started are its workflows events start (app_trigger_events.go).
	started []eventTrigger
}

func newApps(w *web) *apps {
	return &apps{web: w, wake: make(chan struct{}, 1), telling: map[string]chan struct{}{}, unanswered: map[string]bool{},
		places: make(chan struct{}, mostRequests), fewPlaces: make(chan struct{}, mostUnanswered), sockets: map[string][]*appSocket{}, tickets: map[string]socketTicket{},
		triggers: map[string]trigger{}, responses: map[string]*responding{}, alone: map[string]shownAlone{},
		streams: map[string]*streamed{}, statuses: map[string]assistStatus{}}
}

// forget has the apps read anew: one was made, changed, installed or gone.
func (apps *apps) forget() {
	apps.mu.Lock()
	apps.known, apps.loaded = nil, nil
	apps.changes++
	apps.mu.Unlock()
}

// installed are the installations that stand.
func (apps *apps) installed(ctx context.Context) ([]heardBy, error) {
	data := apps.web.service.Data()
	if data == nil {
		return nil, nil
	}
	apps.mu.Lock()
	known, loaded, changes := apps.known, apps.loaded, apps.changes
	apps.mu.Unlock()
	if loaded == data {
		return known, nil
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	known = []heardBy{}
	for _, org := range slices.Compact(slices.Sorted(func(yield func(string) bool) {
		for _, workspace := range workspaces {
			if !yield(workspace.Org) {
				return
			}
		}
	})) {
		installations, err := data.Installations(ctx, org, "")
		if err != nil {
			return nil, err
		}
		for _, installation := range installations {
			one := heardBy{installation: installation}
			if one.app, err = data.AppByID(ctx, installation.App); err != nil {
				return nil, err
			}
			if one.workspace, err = apps.web.workspaceOf(ctx, data, installation); err != nil {
				continue
			}
			if json.Unmarshal([]byte(one.app.Manifest), &one.manifest) != nil {
				continue
			}
			people, err := data.PeopleByPK(ctx, one.workspace, []int64{installation.BotUser})
			if err != nil {
				return nil, err
			}
			one.bot = people[installation.BotUser]
			if one.started, err = eventTriggersOf(ctx, data, one); err != nil {
				return nil, err
			}
			known = append(known, one)
		}
	}
	apps.mu.Lock()
	if apps.changes == changes {
		apps.known, apps.loaded = known, data
	}
	apps.mu.Unlock()
	return known, nil
}

// hear keeps an event of the live line for the apps that hear of such:
// written down (outbox.go), never let go, however many wait. One no app
// installed here subscribes to is written nowhere.
func (apps *apps) hear(event realtime.Event) {
	names := kindsHeard(event)
	if names == nil {
		return
	}
	if event["type"] == "message" {
		names = append(names, "message.session")
	}
	// Apps that can't be read now may hear of it: it is kept for them.
	installed, err := apps.installed(context.Background())
	begins := triggerNames(event)
	if err == nil && !slices.ContainsFunc(installed, func(one heardBy) bool {
		return one.triggers(begins) || slices.ContainsFunc(names, func(name string) bool {
			asBot, asUser := one.manifest.Hears(name)
			return asBot || asUser
		})
	}) {
		return
	}
	apps.web.outbox.put(appsHear, event)
}

// appsHear is where the apps' events wait in the outbox.
const appsHear = "apps"

// spreadKept tells the apps the events written down for them, in their
// order: what each app is to be sent is written as the events are let go, a
// batch in one write, so none is told twice or left out wherever the server
// stops.
func (apps *apps) spreadKept(ctx context.Context) {
	data := apps.web.service.Data()
	if data == nil {
		return
	}
	for {
		kept, err := data.OutgoingTo(ctx, appsHear, 200)
		if err != nil || len(kept) == 0 {
			return
		}
		deliveries := []store.Delivery{}
		for _, one := range kept {
			event := realtime.Event{}
			if json.Unmarshal([]byte(one.Job), &event) == nil {
				deliveries = append(deliveries, apps.spread(ctx, event)...)
			}
		}
		if data.Write(ctx, func(writer *store.Writer) error {
			for _, delivery := range deliveries {
				if err := writer.QueueDelivery(delivery); err != nil {
					return err
				}
			}
			return writer.SentOutgoingUpTo(appsHear, kept[len(kept)-1].Seq)
		}) != nil {
			return
		}
		for _, one := range kept {
			event := realtime.Event{}
			if json.Unmarshal([]byte(one.Job), &event) == nil {
				apps.start(ctx, event)
			}
		}
		if len(deliveries) > 0 {
			apps.wakeDelivery()
		}
	}
}

// run tells the apps for as long as the messenger's file is open.
func (apps *apps) run() {
	ctx, over := apps.web.loops.ctx(), apps.web.loops.over()
	apps.web.loops.run("messenger apps told", func() {
		// What was written down before the server started is told first.
		heard, again := apps.web.outbox.heard(appsHear), time.NewTicker(5*time.Second)
		defer again.Stop()
		for {
			apps.spreadKept(ctx)
			select {
			case <-heard:
			case <-again.C:
			case <-over:
				return
			}
		}
	})
	again := time.NewTicker(time.Second)
	defer again.Stop()
	for {
		select {
		case <-apps.wake:
		case <-again.C:
		case <-over:
			return
		}
		apps.deliver(ctx)
	}
}

// spread is an event as each app that hears of it is to be sent it.
func (apps *apps) spread(ctx context.Context, event realtime.Event) []store.Delivery {
	installed, err := apps.installed(ctx)
	if err != nil || len(installed) == 0 {
		return nil
	}
	deliveries := []store.Delivery{}
	// An app is told an event once, however many of its installations see it:
	// by the first that does (apps.event.authorizations.list names the rest). A
	// message is told once under one of its names.
	told := map[string]bool{}
	heardAs := func(one heardBy, name string) string {
		if strings.HasPrefix(name, "message.") {
			name = "message."
		}
		return one.app.ID + " " + name
	}
	put := func(one heardBy, event realtime.Event, name string, whose store.User, bot bool) {
		data := apps.web.service.Data()
		if data == nil {
			return
		}
		event, err := namedTo(ctx, data.Within(one.installation.Workspace), whose.PK, event)
		if err != nil {
			return
		}
		if delivery, ok := apps.delivery(ctx, one, event, whose.ID, bot); ok {
			deliveries = append(deliveries, delivery)
			told[heardAs(one, name)] = true
		}
	}
	names, channel := kindsHeard(event), channelOfEvent(event)
	self, _ := event[selfKey].(string)
	// Nothing reaches an app installed in another workspace than where it
	// happened; what happened nowhere known reaches none.
	place, known := apps.placeOf(ctx, event, channel)
	if !known {
		return nil
	}
	// A code channel's messages are also message.session, told an app once.
	if kind, _ := event["channel_type"].(string); event["type"] == "message" && (kind == "channel" || kind == "group") && channel != "" {
		if data := apps.web.service.Data(); data != nil && data.IsAgentChannel(ctx, channel) {
			names = append(names, "message.session")
		}
	}
	for _, one := range installed {
		if !place.holds(one.installation) {
			continue
		}
		one = place.toldAt(ctx, apps.web.service.Data(), one)
		for _, name := range names {
			if told[heardAs(one, name)] {
				continue
			}
			asBot, asUser := one.manifest.Hears(name)
			// A message's metadata is heard of by the kinds the app subscribes to.
			if app, kind := metadataOf(event); strings.HasPrefix(name, "message_metadata_") && !one.manifest.HearsMetadata(app, kind) {
				continue
			}
			// What is told of one person alone goes by their own token, never
			// a bot's — but for what is the bot's own (it left a channel).
			if self != "" && self != one.bot.ID {
				asBot = false
			}
			scope := eventScopes[name]
			if name == "message.session" && event["channel_type"] == "group" {
				scope = "groups:history"
			}
			botUser := store.User{PK: one.installation.BotUser, ID: one.bot.ID}
			if asBot && botUser.PK != 0 && (scope == "" || slices.Contains(one.installation.BotScopes, scope)) && apps.sees(ctx, one, botUser, channel, event) {
				if said := worded(name, event, one.bot.ID); said != nil {
					put(one, addressesTold(said, one.installation.BotScopes), name, botUser, true)
				}
				continue
			}
			if !asUser || !slices.Contains(one.installation.UserScopes, eventScopes[name]) {
				continue
			}
			// Of the people it acts for, one who sees it is enough.
			data := apps.web.service.Data()
			people, err := data.TokenPeople(ctx, one.installation.ID)
			if err != nil {
				continue
			}
			for _, person := range people {
				if self != "" && person.ID != self {
					continue
				}
				if apps.sees(ctx, one, person, channel, event) {
					if said := worded(name, event, person.ID); said != nil {
						put(one, addressesTold(said, one.installation.UserScopes), name, person, false)
					}
					break
				}
			}
		}
	}
	return deliveries
}

// sees says whether a bot or a person is told of something in a
// conversation: one they are in — a channel made or changed is seen by
// whoever reads it, what is their own (selfKey) by them wherever it was, and
// a conversation deleted by whoever was in it (membersKey), or by everyone
// where a public channel was; a file changed or made public by whoever may read
// it. It is asked only where the app is installed in the workspace the event is
// of (placeOf).
func (apps *apps) sees(ctx context.Context, one heardBy, user store.User, channel string, event realtime.Event) bool {
	if event[selfKey] == user.ID {
		return true
	}
	data := apps.web.service.Data()
	if channel == "" {
		id, _ := event["file_id"].(string)
		if kind := event["type"]; id == "" || kind != "file_change" && kind != "file_public" {
			return true
		}
		if data == nil {
			return false
		}
		file, err := data.FileByID(ctx, id)
		if err != nil {
			return false
		}
		may, err := data.MayReadFile(ctx, user.PK, file)
		return err == nil && may
	}
	switch event["type"] {
	case "channel_deleted":
		return true
	case "group_deleted":
		return slices.Contains(namedIn(event, membersKey), user.ID)
	}
	if data == nil {
		return false
	}
	found, err := data.ConversationByID(ctx, user.PK, one.workspace, channel)
	if err != nil {
		return false
	}
	kind, _ := event["type"].(string)
	return found.IsMember || strings.HasPrefix(kind, "channel_")
}

// tell has an app told an event: queued to go over its connection, else to
// its address.
func (apps *apps) tell(ctx context.Context, one heardBy, event realtime.Event, whose string, bot bool) {
	data := apps.web.service.Data()
	if data == nil {
		return
	}
	delivery, ok := apps.delivery(ctx, one, event, whose, bot)
	if !ok {
		return
	}
	// What gives the app a token waits for it sealed.
	if event["bot_access_token"] != nil {
		sealed, err := data.Seal(string(delivery.Payload))
		if err != nil {
			guard.Failed("app told with a token", err)
			return
		}
		delivery.Sealed = sealed
	}
	if data.Write(ctx, func(writer *store.Writer) error { return writer.QueueDelivery(delivery) }) != nil {
		return
	}
	apps.wakeDelivery()
}

// wakeDelivery has what is queued sent now.
func (apps *apps) wakeDelivery() {
	select {
	case apps.wake <- struct{}{}:
	default:
	}
}

// delivery is an event as it is queued for an app, false for an app that
// takes none or is held back this minute.
func (apps *apps) delivery(ctx context.Context, one heardBy, event realtime.Event, whose string, bot bool) (store.Delivery, bool) {
	id, err := ids.Named("Ev", 12)
	if err != nil {
		return store.Delivery{}, false
	}
	now := apps.web.now()
	payload, err := one.payload(event, id, whose, bot, now, apps.web.origin())
	if err != nil || one.manifest.Settings.Events.URL == "" && !one.app.Socket {
		return store.Delivery{}, false
	}
	if told, limited := appEventCounts.counted(one.installation.ID, now); !told {
		if limited {
			apps.tellLimited(ctx, one, now)
		}
		return store.Delivery{}, false
	}
	return store.Delivery{Installation: one.installation.ID, EventID: id, Payload: payload, NextAt: now.UnixMilli(), CreatedAt: now.UnixMilli()}, true
}

// payload is an event as an app is sent it.
func (one heardBy) payload(event realtime.Event, id, whose string, bot bool, now time.Time, origin string) ([]byte, error) {
	event = eventOut(event)
	// An organization's installation is authorized for it, not one of its
	// workspaces (team_id null); and of a channel made, it is told the
	// channel's own workspace alone (event.channel.context_team_id).
	org := one.installation.Workspace == ""
	var authorizedTeam any = one.workspace.ID
	if org {
		authorizedTeam = nil
	}
	body := map[string]any{"token": one.app.ClientID, "team_id": one.workspace.ID, "context_team_id": one.workspace.ID, "context_enterprise_id": one.workspace.Org,
		"api_app_id": one.app.ID, "event": event, "type": "event_callback", "event_id": id, "event_time": now.Unix(), "is_ext_shared_channel": false,
		"authorizations": []any{map[string]any{"enterprise_id": one.workspace.Org, "team_id": authorizedTeam, "user_id": whose, "is_bot": bot, "is_enterprise_install": org}}}
	if org && event["type"] == "channel_created" {
		delete(body, "context_team_id")
		delete(body, "context_enterprise_id")
	}
	if channel := channelOfEvent(event); channel != "" {
		body["event_context"] = "4-" + id + "-" + channel
	}
	whole, err := slackapi.Whole(body, origin, Prefix)
	if err != nil {
		return nil, err
	}
	return json.Marshal(whole)
}

// tellApp tells one app something of its own (that it was taken out) this
// once, beside what is going on: nothing of it waits in the file, which the
// app may leave at once.
func (w *web) tellApp(ctx context.Context, installation store.Installation, event realtime.Event) {
	w.appTeller(ctx, installation)(event)
}

// appTeller tells an app so later, by what it is now: it may be out by then.
func (w *web) appTeller(ctx context.Context, installation store.Installation) func(realtime.Event) {
	installed, err := w.apps.installed(ctx)
	at := slices.IndexFunc(installed, func(one heardBy) bool { return one.installation.ID == installation.ID })
	if err != nil || at < 0 {
		return func(realtime.Event) {}
	}
	one := installed[at]
	return func(event realtime.Event) {
		kind, _ := event["type"].(string)
		if asBot, _ := one.manifest.Hears(kind); !asBot {
			return
		}
		event["event_ts"] = store.TS(w.now().UnixMicro())
		payload, err := one.payload(event, newSecret("Ev", 6), one.bot.ID, true, w.now(), w.origin())
		if err == nil {
			guard.Go("app event pushed", func() { w.apps.push(context.WithoutCancel(ctx), one, store.Delivery{Payload: payload}) })
		}
	}
}

// retries are how long after each try that failed an app is told again, as the
// Events API waits: almost at once, a minute, five.
var retries = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute}
