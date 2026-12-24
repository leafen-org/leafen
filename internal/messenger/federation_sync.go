package messenger

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/messenger/realtime"
)

// What happens in a channel shared with other servers goes to them from its
// host, in order and never let go: each event of the live line in such a
// channel — a message, its change or deletion, a reaction, someone coming
// or going — is written down for each server it is shared with (outbox.go)
// and sent, signed, by that server's sender, which tries again until taken.
// A server keeping a copy takes them as they come (channel.event).

const serverTarget = "server:"

// federationKinds are the events that go to the servers a channel is shared with.
var federationKinds = map[string]bool{"message": true, "reaction_added": true, "reaction_removed": true, "member_joined_channel": true, "member_left_channel": true,
	conversationTabsChangedEvent: true, "pin_added": true, "pin_removed": true, "group_converted_to_channel": true, channelRulesChangedEvent: true}

type federation struct {
	web     *web
	mu      sync.Mutex
	shared  map[string][]string
	senders map[string]bool
	// filling are the copies whose messages of before are being asked for,
	// and copies what each is held by while something is put in it.
	filling map[int64]bool
	copies  map[int64]*sync.Mutex
}

func newFederation(w *web) *federation {
	return &federation{web: w, senders: map[string]bool{}, filling: map[int64]bool{}, copies: map[int64]*sync.Mutex{}}
}

// hold keeps a copy to one at a time — its host's events, a page of its
// messages of before —, so neither stands on what the other is changing; it
// answers what lets go.
func (f *federation) hold(conversation int64) func() {
	f.mu.Lock()
	one := f.copies[conversation]
	if one == nil {
		one = &sync.Mutex{}
		f.copies[conversation] = one
	}
	f.mu.Unlock()
	one.Lock()
	return one.Unlock
}

// forget has the channels shared read anew.
func (f *federation) forget() {
	f.mu.Lock()
	f.shared = nil
	f.mu.Unlock()
}

// serversOf are the servers a channel kept here is shared with.
func (f *federation) serversOf(ctx context.Context, channel string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.shared == nil {
		data := f.web.service.Data()
		if data == nil {
			return nil
		}
		shared, err := data.SharedChannels(ctx)
		if err != nil {
			return nil
		}
		f.shared = shared
	}
	return f.shared[channel]
}

// hear writes an event of a shared channel down for each server it goes to.
func (f *federation) hear(event realtime.Event) {
	kind, _ := event["type"].(string)
	if !federationKinds[kind] || event["is_ephemeral"] == true {
		return
	}
	channel := channelOfEvent(event)
	if channel == "" {
		return
	}
	servers := f.serversOf(context.Background(), channel)
	if len(servers) == 0 {
		return
	}
	// What a message said before it changed, and what began its thread, are
	// the copy's own to know, and would go twice.
	for _, known := range []string{"previous_message", "root"} {
		if event[known] != nil {
			event = maps.Clone(event)
			delete(event, known)
		}
	}
	// The names of those it names come along, for a copy that never met them.
	names := map[string]string{}
	if data := f.web.service.Data(); data != nil {
		ids := []string{}
		for _, key := range []string{"user", "item_user", "inviter"} {
			if id, _ := event[key].(string); id != "" {
				ids = append(ids, id)
			}
		}
		if message, ok := event["message"].(map[string]any); ok {
			if id, _ := message["user"].(string); id != "" {
				ids = append(ids, id)
			}
		}
		names, _ = data.NamesOf(context.Background(), ids)
	}
	job := map[string]any{"channel": channel, "event": event, "names": names}
	// What the one who reacted or came in may run of other organizations'
	// workflows, for a copy whose own start at it (connect_workflows.go).
	if id, _ := event["user"].(string); id != "" && (kind == "reaction_added" || kind == "member_joined_channel") {
		job["workflows"] = map[string]any{id: f.web.runsOfPerson(context.Background(), channel, id)}
	}
	for _, server := range servers {
		told, err := f.named(context.Background(), server, event)
		if err != nil {
			continue
		}
		theirs := maps.Clone(job)
		theirs["event"] = told
		f.web.outbox.put(serverTarget+server, theirs)
		f.send(server)
	}
}

// named is what carries messages as another server is sent it: it names none
// of this server's channels but those shared with that one.
func (f *federation) named(ctx context.Context, server string, value map[string]any) (map[string]any, error) {
	return namedAmong(value, func(channel string) bool { return slices.Contains(f.serversOf(ctx, channel), server) })
}

// asList is a list of IDs written with commas, as a value.
func asList(ids string) []any {
	list := []any{}
	for _, id := range strings.Split(ids, ",") {
		list = append(list, id)
	}
	return list
}

// renamed are the IDs another server's people in an event go by there, once
// theirIDs has renamed them.
func renamed(value any, theirs map[string]string) []string {
	found := []string{}
	var look func(value any)
	look = func(value any) {
		switch one := value.(type) {
		case map[string]any:
			for name, inner := range one {
				if words, ok := inner.(string); ok && name == "editors" {
					look(asList(words))
					continue
				}
				look(inner)
			}
		case []any:
			for _, inner := range one {
				look(inner)
			}
		case []map[string]any:
			for _, inner := range one {
				look(inner)
			}
		case string:
			if there, known := theirs[one]; known && !slices.Contains(found, there) {
				found = append(found, there)
			}
		}
	}
	look(value)
	return found
}

// theirIDs is an event as another server knows its people: each user named
// who is of that server goes by the ID they have there.
func theirIDs(value any, theirs map[string]string) any {
	switch one := value.(type) {
	case map[string]any:
		for name, inner := range one {
			if id, ok := inner.(string); ok && (name == "user" || name == "item_user" || name == "inviter") {
				if there, known := theirs[id]; known {
					one[name] = there
				}
				continue
			}
			// A canvas line's editors, by commas.
			if ids, ok := inner.(string); ok && name == "editors" {
				named := []string{}
				for _, id := range strings.Split(ids, ",") {
					named = append(named, cmpOr(theirs[id], id))
				}
				one[name] = strings.Join(named, ",")
				continue
			}
			one[name] = theirIDs(inner, theirs)
		}
		return one
	case []any:
		for at, inner := range one {
			if id, ok := inner.(string); ok {
				if there, known := theirs[id]; known {
					one[at] = there
				}
				continue
			}
			one[at] = theirIDs(inner, theirs)
		}
		return one
	}
	// A contract's record, or a list of them, is walked as the JSON it is
	// written as.
	if record(reflect.ValueOf(value)) {
		var plain any
		if encoded, err := json.Marshal(value); err == nil && json.Unmarshal(encoded, &plain) == nil {
			return theirIDs(plain, theirs)
		}
	}
	return value
}

// record says whether a value is a record (a struct), one pointed at or a
// list of them — not one that is nil, which an answer writes as it is.
func record(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Pointer:
		return !value.IsNil() && record(value.Elem())
	case reflect.Slice:
		return !value.IsNil() && (value.Type().Elem().Kind() == reflect.Struct || value.Type().Elem().Kind() == reflect.Pointer)
	}
	return value.Kind() == reflect.Struct
}
