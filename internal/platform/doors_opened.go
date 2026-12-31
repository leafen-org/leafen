package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// What the administrator opened to an app, kept apart from what its manifest
// asks (app_doors). Installing a version they reviewed opens what it asks, but
// for what they close there; and a version that comes by itself, or a part they
// closed, opens nothing: an app runs by its manifest narrowed to what is opened
// (installed.manifest, against installed.whole), so every place that reads a
// part of it finds it as wide as it was let, and a version is held against
// what was opened, never against the version before it. What is asked past
// that waits: closed stays closed in every version after, and a part grown
// wider goes on as it was until the administrator opens the rest.

// opened is what the administrator opened of an app: the parts of a manifest
// that count (asksOf), as JSON reads them, and by name the parts they said not
// to open, which aren't asked again.
type opened struct {
	parts  map[string]any
	closed []string
}

// openedWhole is all a version asks, but for the parts closed.
func openedWhole(manifest Manifest, closed []string) opened {
	asks, left := asksOf(manifest), opened{parts: asksOf(manifest)}
	for _, name := range closed {
		left.shut(asks, name)
	}
	return left
}

// carried is what is opened to a version that comes by itself, no wider than
// it was: what the version before was let of the parts this one has too.
func (was opened) carried(manifest Manifest) opened {
	next, tree := opened{parts: map[string]any{}}, asksOf(manifest)
	for part, asks := range tree {
		if narrowed, left := narrow(part, asks, was.parts[part], runsStill(manifest.Actions)); left {
			next.parts[part] = narrowed
		}
	}
	next.closed = slices.DeleteFunc(slices.Clone(was.closed), func(name string) bool { return !hasPart(tree, name) })
	return next
}

// lets is a manifest as an app runs by it: each part that opens something as
// wide as it was opened, and the rest as it is.
func (was opened) lets(manifest Manifest) Manifest {
	return was.letsAs(manifest, runsStill(manifest.Actions))
}

// letsAs is lets, with which things opened otherwise than the manifest asks them stay (narrow).
func (was opened) letsAs(manifest Manifest, stays func(kept, asked any) bool) Manifest {
	if asksWithin(asksOf(manifest), was.parts) {
		return manifest
	}
	raw, _ := json.Marshal(manifest)
	tree := map[string]any{}
	_ = json.Unmarshal(raw, &tree)
	for part, asks := range tree {
		if freeParts[part] {
			continue
		}
		narrowed, left := narrow(part, asks, was.parts[part], stays)
		if !left {
			delete(tree, part)
			continue
		}
		tree[part] = narrowed
	}
	raw, _ = json.Marshal(tree)
	read := Manifest{}
	if json.Unmarshal(raw, &read) != nil {
		// What can't be read narrowed isn't run wide: nothing it opens is.
		return Manifest{Schema: manifest.Schema, ID: manifest.ID, Slug: manifest.Slug, Version: manifest.Version, Name: manifest.Name, Developer: manifest.Developer,
			Icon: manifest.Icon, Screen: manifest.Screen, Worker: manifest.Worker, Actions: manifest.Actions, Reads: manifest.Reads, Storage: manifest.Storage}
	}
	return read
}

// narrow is what a part of a manifest asks held to what was opened of it,
// false for nothing: what asks no more as it is, a thing in a list that asks
// more as it was opened, by its key, and an object by each of its parts. at is
// the part's name; stays says whether a thing kept as it was opened stays, for
// one asked so.
func narrow(at string, next, was any, stays func(kept, asked any) bool) (any, bool) {
	if asksWithin(next, was) {
		return next, true
	}
	switch next := next.(type) {
	case map[string]any:
		before, had := was.(map[string]any)
		if !had {
			return nil, false
		}
		left := map[string]any{}
		for field, asks := range next {
			if name := at + "." + field; wordParts[field] || freeParts[name] {
				left[field] = asks
			} else if narrowed, some := narrow(name, asks, before[field], stays); some {
				left[field] = narrowed
			}
		}
		return left, true
	case []any:
		before, _ := was.([]any)
		left := []any{}
		for _, each := range next {
			if at := slices.IndexFunc(before, func(other any) bool { return sameThing(each, other) }); at >= 0 {
				kept := each
				if !asksWithin(wordless(each), wordless(before[at])) {
					kept = before[at]
				}
				if stays(kept, each) {
					left = append(left, kept)
				}
			}
		}
		return left, len(left) > 0
	case float64:
		before, number := was.(float64)
		return before, number && before > 0
	case string:
		before, text := was.(string)
		return before, text && before != ""
	}
	return nil, false
}

// thingKeys are what tells one thing in a manifest's list from another, the first it has.
var thingKeys = []string{"key", "url", "host", "action"}

// sameThing says two things of a manifest's lists are one, in two versions.
func sameThing(one, other any) bool {
	first, ones := one.(map[string]any)
	second, others := other.(map[string]any)
	if !ones || !others {
		return reflect.DeepEqual(one, other)
	}
	for _, key := range thingKeys {
		if name, has := first[key]; has {
			return name == second[key] && first["port"] == second["port"]
		}
	}
	return false
}

// runsStill says a thing as it was opened names no action a version has no
// more: actions are the version's, without which nothing runs.
func runsStill(actions []string) func(thing, asked any) bool {
	return func(thing, _ any) bool {
		each, _ := thing.(map[string]any)
		action, named := each["action"].(string)
		return !named || slices.Contains(actions, action)
	}
}

// waits says a version asks more than was opened, but for the parts it goes
// without (optional) and those the administrator said not to open: one that
// comes by itself then waits for them.
func (was opened) waits(manifest Manifest) bool {
	asks := asksOf(manifest)
	for _, name := range slices.Concat(manifest.Optional, was.closed) {
		// Taken, it asks nothing here: what it does is held to what was opened of it (lets).
		_ = takePart(asks, name)
	}
	return !asksWithin(asks, was.parts)
}

// keepOpened writes what is opened to an app.
func keepOpened(ctx context.Context, db executor, appID string, is opened, by string) error {
	parts, _ := json.Marshal(is.parts)
	closed, _ := json.Marshal(append([]string{}, is.closed...))
	_, err := db.ExecContext(ctx, `INSERT INTO app_doors (app_id, opened, closed, set_by, set_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (app_id) DO UPDATE SET opened = excluded.opened, closed = excluded.closed, set_by = excluded.set_by, set_at = excluded.set_at`,
		appID, string(parts), string(closed), by, stamp(appNow()))
	return err
}

// noFrames takes the pages an app's screen frames (network.direct's kind
// "frame") out of what is opened of it, and an address opened for nothing else.
func (is opened) noFrames() {
	network, _ := is.parts["network"].(map[string]any)
	direct, _ := network["direct"].([]any)
	left := []any{}
	for _, each := range direct {
		entry, _ := each.(map[string]any)
		kinds, _ := entry["kinds"].([]any)
		if kinds = slices.DeleteFunc(slices.Clone(kinds), func(kind any) bool { return kind == "frame" }); len(kinds) > 0 {
			entry["kinds"] = kinds
			left = append(left, entry)
		}
	}
	if len(direct) > 0 {
		network["direct"] = left
	}
}

// readOpened is what is opened to an app as platform.db has it. One with no
// line is from before these were kept: what its version asks was let as it was
// installed, no more, and a line says so from now on. The pages it asks to
// frame were let by no Leafen before these were kept, whatever its review said,
// so they wait for the administrator rather than open as the server is updated.
func (service *Service) readOpened(ctx context.Context, whole Manifest) (opened, error) {
	parts, closed, is := "", "", opened{parts: map[string]any{}}
	err := service.db.QueryRowContext(ctx, `SELECT opened, closed FROM app_doors WHERE app_id = ?`, whole.ID).Scan(&parts, &closed)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		is = openedWhole(whole, nil)
		is.noFrames()
		return is, keepOpened(ctx, service.db, whole.ID, is, "")
	case err != nil:
		return is, err
	}
	return is, errors.Join(json.Unmarshal([]byte(parts), &is.parts), json.Unmarshal([]byte(closed), &is.closed))
}

// doorView is a part of an app's manifest that isn't open as it asks, for the
// administrator: closed where they said so, or waiting for them.
type doorView struct {
	Door   string `json:"door"`
	Closed bool   `json:"closed,omitempty"`
}

// shutDoors are those of an app, in the manifest's order. A part counts by
// itself, whatever stands shut within it; and one within a part that is shut
// goes with that one's line until it is open.
func (app *installed) shutDoors() []doorView {
	shut, asks, lets := []doorView{}, asksOf(app.whole), opened{parts: asksOf(app.manifest)}
	for _, each := range doors {
		around, within := doorAround(each.name)
		if !each.has(app.whole) || within && !around.has(app.manifest) || lets.opens(asks, each.name) {
			continue
		}
		shut = append(shut, doorView{Door: each.name, Closed: slices.Contains(app.opened.closed, each.name)})
	}
	return shut
}

// partNamed is a part of a manifest by its name, as JSON reads it: true for a
// name in a list that has it, and for the changing of a service asked to change.
func partNamed(tree map[string]any, name string) any {
	node := any(tree)
	for rest := name; rest != ""; {
		switch held := node.(type) {
		case map[string]any:
			field, inner, _ := strings.Cut(rest, ".")
			node, rest = held[field], inner
		case []any:
			return slices.Contains(held, any(rest))
		case string:
			if rest != string(account.AppChanges) || held != rest {
				return nil
			}
			return true
		default:
			return nil
		}
	}
	return node
}

// adminDoors opens a part of an app's manifest as its version asks it, or
// closes it: {"app": "app:<slug>", "door": "network.mail", "open": true}. It
// is the administrator's own press, never a key's: a part opened may let the
// app out of Leafen, or strangers in.
func (service *Service) adminDoors(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorPresses(response, request)
	if !ok {
		return
	}
	asked := struct {
		App  string `json:"app"`
		Door string `json:"door"`
		Open *bool  `json:"open"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Open == nil {
		refuse(response, http.StatusBadRequest, "door_invalid", `This takes {"app": "app:<slug>", "door": "network.mail", "open": true}.`)
		return
	}
	slug, _ := appSlug(asked.App)
	app, held := service.app(slug)
	part, known := doorNamed(asked.Door)
	if !held || !known || !part.has(app.whole) {
		refuse(response, http.StatusNotFound, "door_not_found", "No such installed app that asks for that.")
		return
	}
	if !*asked.Open && freeParts[asked.Door] {
		said := alwaysOpen(asked.Door)
		refuse(response, http.StatusBadRequest, said["error"].(string), said["message"].(string))
		return
	}
	service.pressDoor(response, request, app, asked.Door, *asked.Open, identity)
}

// pressDoor opens or closes a part, and answers with those that aren't open.
func (service *Service) pressDoor(response http.ResponseWriter, request *http.Request, app *installed, door string, open bool, identity account.Identity) {
	next, err := service.setDoor(request.Context(), app, door, open, identity.UserID)
	switch {
	case errors.Is(err, errAroundShut):
		around, _ := doorAround(door)
		refuse(response, http.StatusConflict, "door_around_shut", "Open the part it is in first: "+around.name+".")
		return
	case errors.Is(err, errOtherwise):
		refuse(response, http.StatusConflict, "app_changed", "The app was changed meanwhile: look again.")
		return
	case err != nil:
		refuse(response, http.StatusInternalServerError, "door_unsaved", "It wasn't saved.")
		return
	}
	answer(response, map[string]any{"ok": true, "doors": next.shutDoors()})
}

// withDoors is an app as it stands once the administrator opened these parts
// of it as its version asks them, or closed them.
func (app *installed) withDoors(open bool, names ...string) (*installed, error) {
	asks, is := asksOf(app.whole), opened{parts: copyParts(app.opened.parts), closed: app.opened.closed}
	for _, name := range names {
		if !open {
			is.shut(asks, name)
		} else if err := is.open(asks, name); err != nil {
			return nil, err
		}
	}
	changed := *app
	changed.opened, changed.manifest = is, is.lets(app.whole)
	return &changed, nil
}

// setDoor opens a part of an app's manifest as its version asks it, or closes it, as the administrator says.
func (service *Service) setDoor(ctx context.Context, app *installed, door string, open bool, by string) (*installed, error) {
	service.installing.Lock()
	defer service.installing.Unlock()
	gives := service.watchPeopleGive(ctx, app.manifest.ID)
	next, err := service.change(app.manifest.Slug, func(now *installed) (*installed, error) {
		if now == nil || now.digest != app.digest {
			return nil, errOtherwise
		}
		changed, err := now.withDoors(open, door)
		if err != nil {
			return nil, err
		}
		if err := keepOpened(ctx, service.db, now.whole.ID, changed.opened, by); err != nil || !asksPeopleAnew(now, changed) {
			return changed, err
		}
		// Opening the part it asks people by lets them answer, as its review does.
		return changed, letPeopleGive(ctx, service.db, now.whole.ID, nil, by)
	})
	if err != nil {
		return nil, err
	}
	service.notedDoor(ctx, by, door, app, next)
	gives(next, by)
	service.doorsChanged(ctx, next)
	service.doorsAnswered(context.WithoutCancel(ctx), next, by)
	return next, nil
}

// doorsChanged ends what an app has under way by a part closed to it, and has
// what it keeps running hear what it may do now.
func (service *Service) doorsChanged(ctx context.Context, app *installed) {
	cutShut(app.manifest.ID)
	defer service.tellAnew(context.WithoutCancel(ctx), app)
	if app.manifest.Realtime == nil {
		service.closeRooms(app.manifest.ID)
	}
	if app.manifest.Guests == nil {
		// dropped write: a session left is refused where the app takes no guests (guestsOn)
		_ = service.endGuestSessions(context.WithoutCancel(ctx), app.manifest.ID, "")
	}
	service.keepToLinks(ctx, app)
	service.watchTables(app.manifest.Slug)
	// What people let the app do as them of a service closed to it is taken back; they are asked anew once it is open.
	if keep := service.checks.Apps.Keep; keep != nil {
		// dropped write: the app asks for no service closed to it, and is given none (asked)
		_ = keep(context.WithoutCancel(ctx), actorID(app.manifest.ID), app.manifest.Uses.most())
	}
}

// putPart gives a part to a tree as another has it, making what it is in. It
// opens nothing by itself: a press goes by opened.open.
func putPart(tree, from map[string]any, name string) {
	held := partNamed(from, name)
	if held == nil {
		return
	}
	at := tree
	for {
		field, rest, nested := strings.Cut(name, ".")
		if !nested {
			at[field] = held
			return
		}
		if asks, changing := from[field].(string); changing {
			at[field] = asks
			return
		}
		if _, list := from[field].([]any); list {
			names, _ := at[field].([]any)
			if !slices.Contains(names, any(rest)) {
				at[field] = append(slices.Clone(names), rest)
			}
			return
		}
		within, has := at[field].(map[string]any)
		if !has {
			within = map[string]any{}
			at[field] = within
		}
		inner, _ := from[field].(map[string]any)
		at, from, name = within, inner, rest
	}
}
