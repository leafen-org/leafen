package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appkv"
	"leafen.org/leafen/internal/outbound"
)

// What a worker names in a call that the function doesn't know: a misspelled
// field, one of a later Leafen's, or one that is another function's. Passed
// over without a word it does something else than was asked — a notice that
// named whom it is for in "to" told someone else. So such a call is refused,
// and says which field.
//
// Not so of an app from before, which would stop at an update of the server
// though nothing of it changed: its call goes on as it did, and the record of
// its calls has a line of it. An app from before is one whose manifest a Leafen
// before 0.10.3 installs too (fromBefore); the functions Leafen has had since
// 0.10.3 alone are asked by none.

// hostTakes are what each function's call may hold, read off the type it is
// read into: a field added there is known here. The functions beside the
// first ones read theirs the same way.
var hostTakes = map[string]reflect.Type{
	"leafen_sql": reflect.TypeFor[struct {
		sqlStatement
		Statements []sqlStatement `json:"statements"`
	}](),
	"leafen_call":   reflect.TypeFor[callRequest](),
	"leafen_notify": reflect.TypeFor[noticeRequest](),
	"leafen_people": reflect.TypeFor[peopleAsked](),
	"leafen_relay": reflect.TypeFor[struct {
		relayOne
		All []relayOne `json:"all"`
	}](),
	"leafen_kv": reflect.TypeFor[appkv.Request](),
	"leafen_wait": reflect.TypeFor[struct {
		MS int64 `json:"ms"`
	}](),
	"leafen_room_next": reflect.TypeFor[struct {
		WaitMS int64 `json:"waitMs"`
	}](),
	"leafen_room_send": reflect.TypeFor[struct {
		Message string `json:"message"`
	}](),
	"leafen_room_listing": reflect.TypeFor[struct {
		Public bool   `json:"public"`
		About  string `json:"about"`
	}](),
	"leafen_body_read": reflect.TypeFor[struct {
		Offset int64 `json:"offset"`
		Length int64 `json:"length"`
	}](),
	"leafen_socket_open":  outbound.SocketTakes,
	"leafen_socket_write": outbound.SocketTakes,
	"leafen_socket_read":  outbound.SocketTakes,
	"leafen_socket_close": outbound.SocketTakes,
	"leafen_pass":         reflect.TypeFor[passAsked](),
	"leafen_link":         reflect.TypeFor[addressAsked](),
	"leafen_guest_link":   reflect.TypeFor[guestLinkAsked](),
	"leafen_place_card":   reflect.TypeFor[placeCardAsked](),
	"leafen_room_tell":    reflect.TypeFor[tellAsked](),
	"leafen_room_remove":  reflect.TypeFor[removeAsked](),
	"leafen_room_doc":     reflect.TypeFor[roomDocAsked](),
	"leafen_units":        reflect.TypeFor[unitsAsked](),
	"leafen_later":        reflect.TypeFor[laterAsked](),
	"leafen_mail":         reflect.TypeFor[mailAsked](),
	"leafen_mail_text":    reflect.TypeFor[mailTextAsked](),
	"leafen_run":          reflect.TypeFor[runAsked](),
	"leafen_follow":       reflect.TypeFor[followAsked](),
	"leafen_addresses":    reflect.TypeFor[listAsked](),
	"leafen_hook":         reflect.TypeFor[hookAsked](),
	// The very date a mail takes.
	"leafen_calendar_file": reflect.TypeFor[mailDate](),
	// Its own (people_emails.go).
	"leafen_people_by_email": reflect.TypeFor[emailsAsked](),
}

// firstHosts are the functions Leafen had before 0.10.3, which alone an app
// from before calls.
var firstHosts = strings.Fields(`leafen_sql leafen_call leafen_notify leafen_people leafen_relay leafen_kv leafen_wait leafen_room_next leafen_room_send
	leafen_body_read leafen_socket_open leafen_socket_write leafen_socket_read leafen_socket_close`)

// fromBefore says a Leafen before 0.10.3 would install the app: nothing in its
// manifest came with 0.10.3.
func fromBefore(manifest Manifest) bool {
	network, realtime, guests := partOf(manifest.Network), partOf(manifest.Realtime), partOf(manifest.Guests)
	return manifest.MinLeafen == "" && manifest.Files == nil && manifest.Units == "" && manifest.People == nil && !manifest.Plugins && len(manifest.Jobs) == 0 &&
		len(manifest.ForApps) == 0 && len(manifest.Uses.Apps) == 0 && len(manifest.Optional) == 0 && manifest.MemoryMB == 0 &&
		network.Mail == nil && network.Outside.IsZero() && !network.Web && len(network.Hooks) == 0 && len(network.Emails) == 0 &&
		!slices.ContainsFunc(network.Sockets, func(entry socketEntry) bool { return entry.Login != "" }) &&
		!slices.ContainsFunc(manifest.Credentials, func(each credentialPart) bool { return each.Owner != "" }) &&
		!slices.ContainsFunc(manifest.Settings, func(each settingPart) bool { return each.Type == settingAddresses }) &&
		realtime.Keep == "" && len(realtime.Reaches) == 0 && len(guests.Actions) == 0 && !guests.ByAddress && len(guests.Places) == 0 && guests.Files == nil &&
		!slices.ContainsFunc(manifest.Endpoints, func(each endpointPart) bool { return len(each.Reaches) > 0 || each.Short != "" })
}

// toldUnknown are the fields an app from before was already put in its record
// for, each once by its version while the server runs: a loop that names one
// calls thousands of times.
type toldUnknown struct{ said sync.Map }

func (told *toldUnknown) first(digest, function, field string) bool {
	_, before := told.said.LoadOrStore(digest+" "+function+" "+field, true)
	return !before
}

// knows has each of a run's functions refuse a call that names what it doesn't take.
func (service *Service) knows(run performance, person account.Identity, hosts map[string]appengine.HostFunc) map[string]appengine.HostFunc {
	old := fromBefore(run.app.whole)
	for name, host := range hosts {
		takes := hostTakes[name]
		if takes == nil {
			continue
		}
		hosts[name] = func(ctx context.Context, payload []byte) ([]byte, error) {
			field := unknownField(payload, takes)
			switch {
			case field == "":
			case !old || !slices.Contains(firstHosts, name):
				return nil, saysNo(reasonRequest, "%s takes no %q: nothing was done.", name, field)
			case service.unknown.first(run.app.digest, name, field):
				service.record(context.WithoutCancel(ctx), actor(run.app, "en"), person, name, "takes no "+field+": passed over", 0)
			}
			return host(ctx, payload)
		}
	}
	return hosts
}

// unknownField is the first field a call names that a type doesn't take, by
// its path in the call ("saveTo.folder"), "" for none and for what doesn't read
// as JSON, which the function says itself. The call is gone through once, what
// is said in it skipped over rather than read: it may be megabytes.
func unknownField(payload []byte, takes reflect.Type) string {
	at := fieldWalk{left: payload}
	return at.value(takes)
}

var readsItself = reflect.TypeFor[json.Unmarshaler]()

// takenFields are the fields a type's JSON has, by their names in small
// letters, as encoding/json reads them whatever their letters' case.
var takenFields sync.Map

func fieldsOf(object reflect.Type) map[string]reflect.Type {
	if held, done := takenFields.Load(object); done {
		return held.(map[string]reflect.Type)
	}
	fields := map[string]reflect.Type{}
	for _, field := range reflect.VisibleFields(object) {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name != "" && name != "-" {
			fields[strings.ToLower(name)] = field.Type
		}
	}
	takenFields.Store(object, fields)
	return fields
}

// fieldWalk is what is left of a call to go through, and how deep in it that is.
type fieldWalk struct {
	left []byte
	deep int
}

// deepestCall is as deep as encoding/json reads, which refuses a call deeper
// than that for the function: gone into to its end, millions of brackets would
// take the whole server's stack.
const deepestCall = 10_000

// value goes over one value, and into the objects a type tells the fields of.
func (at *fieldWalk) value(takes reflect.Type) string {
	at.space()
	if len(at.left) == 0 {
		return ""
	}
	inside := takes
	for inside != nil && inside.Kind() == reflect.Pointer {
		inside = inside.Elem()
	}
	// One that reads itself, or as anything, says no fields.
	if inside != nil && reflect.PointerTo(inside).Implements(readsItself) {
		inside = nil
	}
	switch at.left[0] {
	case '"':
		at.text()
	case '[':
		each := reflect.Type(nil)
		if inside != nil && inside.Kind() == reflect.Slice {
			each = inside.Elem()
		}
		return at.within(']', func() string { return at.value(each) })
	case '{':
		fields, known := map[string]reflect.Type(nil), inside != nil && inside.Kind() == reflect.Struct
		if known {
			fields = fieldsOf(inside)
		}
		return at.within('}', func() string {
			name := at.text()
			at.space()
			if len(at.left) == 0 || at.left[0] != ':' {
				at.left = nil
				return ""
			}
			at.left = at.left[1:]
			field, taken := fields[strings.ToLower(name)]
			if known && !taken {
				return name
			}
			deeper := at.value(field)
			if deeper != "" {
				deeper = name + "." + deeper
			}
			return deeper
		})
	default:
		// A number, true, false or null.
		if end := bytes.IndexAny(at.left, ",]} \t\r\n"); end >= 0 {
			at.left = at.left[end:]
		} else {
			at.left = nil
		}
	}
	return ""
}

// within goes over what is between brackets, each as next does, to the first it finds.
func (at *fieldWalk) within(end byte, next func() string) string {
	if at.deep == deepestCall {
		at.left = nil
		return ""
	}
	at.deep++
	defer func() { at.deep-- }()
	at.left = at.left[1:]
	for {
		at.space()
		switch {
		case len(at.left) == 0:
			return ""
		case at.left[0] == end:
			at.left = at.left[1:]
			return ""
		case at.left[0] == ',':
			at.left = at.left[1:]
			at.space()
		}
		before := len(at.left)
		if found := next(); found != "" {
			return found
		}
		if len(at.left) == before {
			// Not JSON: nothing was gone over.
			at.left = nil
		}
	}
}

func (at *fieldWalk) space() { at.left = bytes.TrimLeft(at.left, " \t\r\n") }

// text goes over a text, and gives what it says where it is a field's name.
func (at *fieldWalk) text() string {
	if len(at.left) == 0 || at.left[0] != '"' {
		at.left = nil
		return ""
	}
	for index := 1; ; {
		quote := bytes.IndexByte(at.left[index:], '"')
		if quote < 0 {
			at.left = nil
			return ""
		}
		index += quote
		slashes := 0
		for at.left[index-1-slashes] == '\\' {
			slashes++
		}
		index++
		if slashes%2 == 1 {
			continue
		}
		raw := at.left[:index]
		at.left = at.left[index:]
		if len(raw) > 256 {
			return string(raw[1:60]) + "…"
		}
		if bytes.IndexByte(raw, '\\') < 0 {
			return string(raw[1 : len(raw)-1])
		}
		said := ""
		_ = json.Unmarshal(raw, &said)
		return said
	}
}
