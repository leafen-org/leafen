package messenger

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// What apps hear, named: the events a manifest may name with the scope each
// asks for, the names a live event goes by there, where it happened and
// whose it is, and its words as an app reads them.

// The scope each event asks for, by its name in a manifest (appdoc, where a
// manifest that names one without it is refused).
var eventScopes = appdoc.EventScopes

// metadataOf is the app that put a metadata event's metadata and its type.
func metadataOf(event realtime.Event) (string, string) {
	app, _ := event["app_id"].(string)
	metadata, _ := event["metadata"].(map[string]any)
	if metadata == nil {
		metadata, _ = event["previous_metadata"].(map[string]any)
	}
	kind, _ := metadata["event_type"].(string)
	return app, kind
}

// placesKey names, in a live event of some workspaces of the organization,
// which: the apps installed in them hear it, and the key is not told.
const placesKey = "_places"

// eventPlaces are the workspaces an event is of, nil for no such.
func eventPlaces(event realtime.Event) []string { return namedIn(event, placesKey) }

// namedIn is the list of words an event keeps under a key of its own — as
// it was put, or as it reads again from the outbox —, nil for none.
func namedIn(event realtime.Event, key string) []string {
	switch given := event[key].(type) {
	case []string:
		return given
	case []any:
		words := []string{}
		for _, one := range given {
			if word, ok := one.(string); ok {
				words = append(words, word)
			}
		}
		return words
	}
	return nil
}

// selfKey names, in a live event told of one person alone, whose it is: an
// app hears it only by that person's token, or as its bot when it is the
// bot's own, and the key is not told.
const selfKey = "_self"

// alsoKey names, in a live event, the other names apps hear it by besides
// its own: a person's user_change is their profile's and their status's
// change too, when those changed. The key is not told.
const alsoKey = "_also"

// membersKey names, in the live event of a conversation deleted, who were in
// it: its members are gone with it, and the apps whose bots or people were
// among them hear of it. The key is not told.
const membersKey = "_members"

var messageEvents = map[string]string{"channel": "message.channels", "group": "message.groups", "im": "message.im", "mpim": "message.mpim"}

// kindsHeard are the names a live event goes by in a manifest; nil for what
// only the screens hear.
func kindsHeard(event realtime.Event) []string {
	kind, _ := event["type"].(string)
	if kind == "message" {
		if event["is_ephemeral"] == true {
			return nil
		}
		in, _ := event["channel_type"].(string)
		name, ok := messageEvents[in]
		if !ok {
			return nil
		}
		if subtype, _ := event["subtype"].(string); (subtype == "" || subtype == "file_share") && in != "im" {
			return []string{name, "app_mention"}
		}
		return []string{name}
	}
	if _, ok := eventScopes[kind]; !ok {
		return nil
	}
	// A person's change is also heard by what else of them changed.
	return append([]string{kind}, namedIn(event, alsoKey)...)
}

// channelOfEvent is the conversation an event is in, "" for none.
func channelOfEvent(event realtime.Event) string {
	switch channel := event["channel"].(type) {
	case string:
		return channel
	case map[string]any:
		id, _ := channel["id"].(string)
		return id
	case conversationWire:
		return channel.ID
	}
	if item, ok := event["item"].(map[string]any); ok {
		channel, _ := item["channel"].(string)
		return channel
	}
	// Those the Events API names it so in (file_shared, message metadata's).
	if channel, _ := event["channel_id"].(string); channel != "" {
		return channel
	}
	channel, _ := event[channelKey].(string)
	return channel
}

// channelKey names, in a live event the Events API tells without its
// conversation (file_unshared), where it happened: an app hears it only there,
// and the key is not told.
const channelKey = "_channel"

var namedInText = regexp.MustCompile(`<@([A-Z0-9]+)(?:\|[^>]*)?>`)

// worded is an event as an app reads it: under the name it asked for,
// without what is the screens' own; nil for one that isn't it after all.
func worded(name string, event realtime.Event, whose string) realtime.Event {
	told := maps.Clone(event)
	delete(told, selfKey)
	delete(told, placesKey)
	delete(told, channelKey)
	delete(told, membersKey)
	delete(told, alsoKey)
	delete(told, wholeOrgKey)
	if name == "app_mention" {
		text, _ := event["text"].(string)
		if !slices.ContainsFunc(namedInText.FindAllStringSubmatch(text, -1), func(found []string) bool { return found[1] == whose }) || event["user"] == whose {
			return nil
		}
		told["type"] = "app_mention"
		delete(told, "channel_type")
	} else if !strings.HasPrefix(name, "message.") {
		told["type"] = name
	}
	if told["event_ts"] == nil {
		told["event_ts"] = store.TS(time.Now().UnixMicro())
	}
	return told
}
