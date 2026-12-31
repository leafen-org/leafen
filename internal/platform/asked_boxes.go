package platform

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// The boxes of an install's review: the parts of a manifest the
// administrator opens, or leaves closed, one by one, where every other opens
// with the install itself. An app Leafen's list didn't review has one for each
// access it asks (accessDoors): reading pages, changing them, the messenger,
// the drive, an address outside. Where it has no way out (sendsOut) they start
// ticked, and one yes installs it; where it has one they start empty, as by it
// what people keep here could leave the server. A way out that reaches anyone
// — any internet address, any mail address, one the administrator is to give —
// says so in a box of its own. And a part the app says it goes without (optional) has one that is ticked. A
// box left empty closes its part alone, and the app is installed all the same;
// the administrator opens it whenever they like, in Server admin › Apps.
//
// Ticking a box that starts empty is the administrator's own press. An
// install that says nothing of one — their agent's, a window made before the
// boxes — leaves its part closed, and it waits for them there.

// The kinds of boxes.
const (
	// boxAccess is an access of an app Leafen's list didn't review, boxWide a way
	// out that reaches anyone, and boxSpare a part the app goes without.
	boxAccess = "access"
	boxWide   = "wide"
	boxSpare  = "spare"
	// boxLinks is the name of the box of other apps, one of the two reading what is in Leafen and
	// the other with such a way out: not a part of the manifest's, but its links with them.
	boxLinks = "links"
)

// askedBox is a box of the review.
type askedBox struct {
	// Door is the part it opens by its name (doors.go), or boxLinks.
	Door string `json:"door"`
	Kind string `json:"kind"`
	// Ticked says how it stands as the review opens.
	Ticked bool `json:"ticked"`
	// Lines tell what it opens, as the list does.
	Lines []askedLine `json:"lines"`
	// Apps are the other apps boxLinks is about, by name, and with whom the links go.
	Apps []string `json:"apps,omitempty"`
	with []string
	// Sends says, of the actions it runs of other apps, that one of those could send what it is told out of the server.
	Sends bool `json:"sends,omitempty"`
}

// atSetting says an address is one the administrator gives (settings), whom the app names no one of.
func atSetting(address string) bool {
	_, named := outbound.SettingName(address)
	return named
}

// wideDoors are the parts of a manifest that let what an app knows reach
// anyone, or an address the manifest doesn't name.
func (manifest Manifest) wideDoors() []string {
	network, wide := partOf(manifest.Network), manifest.anywhere()
	if slices.ContainsFunc(network.Relay, func(entry relayEntry) bool { return atSetting(entry.URL) }) {
		wide = append(wide, "network.relay")
	}
	if !slices.Contains(wide, "network.sockets") && slices.ContainsFunc(network.Sockets, func(socket socketEntry) bool { return atSetting(socket.Host) }) {
		wide = append(wide, "network.sockets")
	}
	return wide
}

// anywhere are those of them by which the app, or its people, choose who is
// reached; an address the administrator gives is theirs to choose.
func (manifest Manifest) anywhere() []string {
	network, wide := partOf(manifest.Network), []string{}
	for _, each := range []struct {
		door string
		has  bool
	}{
		{"realtime.webrtc", manifest.keepsWebRTC()},
		{"network.web", network.Web},
		{"network.mail", partOf(network.Mail).To == mailAnyone},
		{"network.outside", network.Outside.Anywhere},
		{hooksDoor, len(network.Hooks) > 0},
		{"network.sockets", slices.ContainsFunc(network.Sockets, manifest.mails)},
	} {
		if each.has {
			wide = append(wide, each.door)
		}
	}
	return wide
}

// works says two apps work together: one runs actions of the other's.
func (manifest Manifest) works(other Manifest) bool {
	return manifest.ID != other.ID && len(manifest.Uses.Apps[other.ID])+len(other.Uses.Apps[manifest.ID]) > 0
}

// wideApps are the installed apps a manifest's app works with that could send
// on what it tells them: each with a way out that reaches anyone, or that runs
// actions of one that has.
func (service *Service) wideApps(manifest Manifest) []*installed {
	return slices.DeleteFunc(service.installedApps(), func(app *installed) bool {
		return !manifest.works(app.manifest) || !service.sendsOn(app.manifest, map[string]bool{manifest.ID: true})
	})
}

// carryingApps are the installed apps, of those Leafen's list didn't review,
// that work with a manifest's app and read what is in Leafen, which it could send on.
func (service *Service) carryingApps(manifest Manifest) []*installed {
	if !service.sendsOn(manifest, map[string]bool{}) {
		return nil
	}
	return slices.DeleteFunc(service.installedApps(), func(app *installed) bool {
		return !manifest.works(app.manifest) || app.source.Reviewed || len(app.manifest.readsOf()) == 0
	})
}

// sendsOn says an app could send what it is told to anyone, itself or by an app it runs actions of.
func (service *Service) sendsOn(manifest Manifest, seen map[string]bool) bool {
	if seen[manifest.ID] {
		return false
	}
	seen[manifest.ID] = true
	return len(manifest.anywhere()) > 0 || slices.ContainsFunc(sortedKeys(manifest.Uses.Apps), func(id string) bool {
		app := service.appByID(id)
		return app != nil && service.sendsOn(app.manifest, seen)
	})
}

// boxesOf are the boxes of a package's review.
func (service *Service) boxesOf(ctx context.Context, pack Package, from source, next askedFrom) []askedBox {
	manifest, boxes := pack.Manifest, []askedBox{}
	app, held := service.app(manifest.Slug)
	// A way out that was open to an app no one reviewed is no news.
	known := held && !app.source.Reviewed
	if !from.Reviewed {
		for _, door := range manifest.wideDoors() {
			if known && door == "network.web" && partOf(manifest.Network).readsHTTP() && !partOf(app.whole.Network).readsHTTP() &&
				slices.Contains(app.manifest.wideDoors(), door) {
				// Reading addresses of http goes with the web's box, but where the web is open already.
				door = "network.webHttp"
			} else if held && app.opened.keptShut(door) || known && slices.Contains(app.manifest.wideDoors(), door) {
				continue
			}
			boxes = append(boxes, askedBox{Door: door, Kind: boxWide})
		}
	}
	boxes = append(service.accessBoxes(ctx, manifest, from, next, boxes), boxes...)
	for at, box := range boxes {
		if box.Kind == boxWide {
			// What a part within it opens is said by that one's own box, where it has one.
			asks := next
			for _, within := range doorsIn(box.Door) {
				if slices.ContainsFunc(boxes, func(each askedBox) bool { return each.Door == within }) {
					asks.Manifest = asks.without(within)
				}
			}
			boxes[at].Lines = service.linesOfDoor(ctx, asks, box.Door)
		}
	}
	if links := service.linksBox(manifest, from, next); links != nil {
		boxes = append(boxes, *links)
	}
	for _, name := range manifest.Optional {
		part, known := doorNamed(name)
		if !known || !part.has(manifest) || held && (app.opened.keptShut(name) || part.has(app.manifest)) ||
			slices.ContainsFunc(boxes, func(box askedBox) bool { return box.Door == name }) || partNamed(asksOf(manifest), name) == nil {
			continue
		}
		if lines := service.linesOfDoor(ctx, next, name); len(lines) > 0 {
			boxes = append(boxes, askedBox{Door: name, Kind: boxSpare, Ticked: true, Lines: lines})
		}
	}
	return boxes
}

// accessBoxes are those of the accesses an app Leafen's list didn't review
// asks, but for the ways out that have a box already. An update has one for
// each it asks anew, and none for what is open to it or was closed; but one
// that has a way out for the first time has them all again, empty: what was
// let to an app that sent nothing out is asked for one that does. One in place
// of a version Leafen's list reviewed has those of what that one had too.
func (service *Service) accessBoxes(ctx context.Context, manifest Manifest, from source, next askedFrom, wide []askedBox) []askedBox {
	boxes := []askedBox{}
	if from.Reviewed {
		return boxes
	}
	app, held := service.app(manifest.Slug)
	sends := service.sendsOut(manifest)
	// Held against all its version asked, not what was let of it: one that asked for a way out kept closed isn't asked about from the start by each version after.
	anew, reviewed := !held || sends && !service.sendsOut(app.whole), held && app.source.Reviewed
	for _, name := range accessDoors {
		part, _ := doorNamed(name)
		if !part.has(manifest) || !anew && (app.opened.keptShut(name) || part.has(app.manifest) && !reviewed) ||
			slices.ContainsFunc(wide, func(box askedBox) bool { return box.Door == name }) {
			continue
		}
		asks := next
		for _, within := range doorsIn(name) {
			// The reading alone, where the changing has a box of its own.
			asks.Manifest = asks.without(within)
		}
		asks.uses = service.uses(ctx, asks.Manifest, next.language)
		boxes = append(boxes, askedBox{Door: name, Kind: boxAccess, Ticked: !sends, Lines: service.linesOfDoor(ctx, asks, name),
			Sends: name == "uses.apps" && service.sendsByOthers(manifest, map[string]bool{manifest.ID: true})})
	}
	return boxes
}

// linksBox is the box of the other apps by which what one reads in Leafen
// could be sent outside by the other: whichever of the two is installed last
// asks, nil where none is new. One an unreviewed app runs actions of, and that
// sends to the places it names alone, goes by the box of uses.apps.
func (service *Service) linksBox(manifest Manifest, from source, next askedFrom) *askedBox {
	links, app := askedBox{Door: boxLinks, Kind: boxWide, Lines: []askedLine{}}, service.appByID(manifest.ID)
	add := func(others []*installed, known func(other Manifest) bool) {
		for _, other := range others {
			if slices.Contains(links.with, other.manifest.ID) || app != nil && app.manifest.works(other.manifest) && known(other.manifest) {
				continue
			}
			links.Apps, links.with = append(links.Apps, oneLine(other.manifest.NameIn(next.language))), append(links.with, other.manifest.ID)
		}
	}
	if !from.Reviewed && len(manifest.readsOf()) > 0 {
		read := func(Manifest) bool { return !app.source.Reviewed && len(app.manifest.readsOf()) > 0 }
		add(service.wideApps(manifest), read)
		add(service.sendingCallers(manifest), read)
	}
	add(service.carryingApps(manifest), func(Manifest) bool { return service.sendsOn(app.manifest, map[string]bool{}) })
	add(service.tellingApps(manifest, from), func(Manifest) bool { return service.sendsOut(app.whole) })
	if len(links.with) == 0 {
		return nil
	}
	for _, line := range []askedLine{{Kind: askedLinks, Head: headData, Items: next.others()}, {Kind: askedCalled, Items: next.callers()}} {
		line.Items = slices.DeleteFunc(line.Items, func(item askedItem) bool {
			ends := strings.Split(item.Key, "~")
			return !slices.Contains(links.with, ends[0]) && !slices.Contains(links.with, ends[1])
		})
		if len(line.Items) > 0 {
			links.Lines = append(links.Lines, line)
		}
	}
	return &links
}

// linesOfDoor are the lines a part of a manifest adds to the list: those that
// aren't there, or say less, without it.
func (service *Service) linesOfDoor(ctx context.Context, from askedFrom, door string) []askedLine {
	without := from
	without.Manifest = from.without(door)
	if without.uses = service.uses(ctx, without.Manifest, from.language); from.installs {
		without.uses = service.usesOnceIn(from.Manifest, without.uses, from.language)
	}
	lines := []askedLine{}
	for _, row := range askedRows {
		if row.kind == askedCarries {
			continue
		}
		left := row.asks(without)
		items := slices.DeleteFunc(row.asks(from), func(item askedItem) bool { return item.of == nil || item.changedFrom(left) == "" })
		if len(items) > 0 {
			lines = append(lines, askedLine{Kind: row.kind, Head: row.head, Items: items})
		}
	}
	return lines
}

// without is a manifest with a part taken out of it.
func (manifest Manifest) without(door string) Manifest {
	raw, _ := json.Marshal(manifest)
	tree, read := map[string]any{}, Manifest{}
	_ = json.Unmarshal(raw, &tree)
	_ = takePart(tree, door)
	raw, _ = json.Marshal(tree)
	if json.Unmarshal(raw, &read) != nil {
		return manifest
	}
	return read
}

// opensAlone is the manifest an install would have the app run by, were every
// box that starts empty left so: but for whom it lets in with no account,
// whose lines say themselves that the administrator lets them.
func (service *Service) opensAlone(manifest Manifest, app *installed, boxes []askedBox) Manifest {
	return installAnswers{guests: &guestsAllowed{Links: true, Address: true}, withheld: shutBoxes(boxes, nil)}.opens(manifest, app).lets(manifest)
}

// stand marks what of each line the install alone doesn't open: what a box
// that starts empty does, and what the administrator closed before.
func stand(lines []askedLine, next askedFrom, opens Manifest, boxes []askedBox) {
	alone, boxed := next, map[string]bool{}
	alone.Manifest = opens
	alone.uses = slices.DeleteFunc(slices.Clone(next.uses), func(each use) bool { return opens.Uses.Services[each.Service] == "" })
	for _, box := range boxes {
		for _, line := range box.Lines {
			for _, item := range line.Items {
				boxed[line.Kind+" "+item.Key] = !box.Ticked
			}
		}
		for _, id := range box.with {
			boxed[askedThrough+" "+id] = true
		}
	}
	for at, line := range lines {
		left := askedRows[slices.IndexFunc(askedRows, func(row askedRow) bool { return row.kind == line.Kind })].asks(alone)
		for index, item := range line.Items {
			switch {
			case boxed[line.Kind+" "+item.Key]:
				lines[at].Items[index].Stands = askedBoxed
			case item.of != nil && item.changedFrom(left) == askedAnew, next.cutFrom(line.Kind, item.Key):
				// Kept off by the administrator, it isn't news of an update's.
				lines[at].Items[index].Stands, lines[at].Items[index].Change = askedShut, ""
			}
		}
	}
}

// cutFrom says the administrator cut a line's link before, or every link with
// its app, and that the install leaves it so.
func (from askedFrom) cutFrom(kind, key string) bool {
	cut := false
	for _, each := range from.links {
		named := link{Caller: each.Caller.ID, Callee: each.Callee.ID, Action: each.Action}.ticked()
		if kind == askedThrough && (each.Caller.ID == key || each.Callee.ID == key) || (kind == askedLinks || kind == askedCalled) && named == key {
			if each.On || each.Asks {
				return false
			}
			cut = true
		}
	}
	return cut
}

// shutBoxes are the parts of the manifest whose boxes start empty and that an
// install didn't say to open.
func shutBoxes(boxes []askedBox, let []string) []string {
	shut := []string{}
	for _, box := range boxes {
		if box.Kind != boxSpare && !box.Ticked && box.Door != boxLinks && !slices.Contains(let, box.Door) {
			shut = append(shut, box.Door)
		}
	}
	return shut
}

// linkedApps are the other apps of a review's box, whose links with the app
// an install lets where it is ticked, or leaves off where it is empty.
func linkedApps(boxes []askedBox, let []string) (joined, cut []string) {
	for _, box := range boxes {
		if box.Door == boxLinks {
			if slices.Contains(let, boxLinks) {
				return box.with, nil
			}
			return nil, box.with
		}
	}
	return nil, nil
}

// unreadyPart is a part a package asks for that wouldn't work on this server now.
type unreadyPart struct {
	Door string `json:"door"`
	// Why is why, by a name of refusals.go: not_here for one this Leafen doesn't do yet, not_set for one the administrator hasn't set the server up for.
	Why   string      `json:"why"`
	Lines []askedLine `json:"lines"`
}

// unready are the parts of a package that wouldn't work here now, and those
// it goes without as this Leafen doesn't read them.
func (service *Service) unready(ctx context.Context, pack Package, next askedFrom) []unreadyPart {
	app, parts := &installed{manifest: pack.Manifest, whole: pack.Manifest, opened: openedWhole(pack.Manifest, nil), places: newAppPlaces()}, []unreadyPart{}
	now, held := service.app(pack.Manifest.Slug)
	for _, each := range doors {
		// Whom it lets in with no account is the administrator's to say, in the review itself.
		if !each.has(pack.Manifest) || each.name == "guests" || strings.HasPrefix(each.name, "guests.") || held && now.opened.keptShut(each.name) {
			continue
		}
		why := ""
		switch {
		case !each.built:
			why = reasonNotHere
		case each.ready != nil:
			why = each.ready(ctx, service, app)
		}
		// The drive comes on as the app is installed, and its files have their place then.
		if why == reasonNotSet && each.name == "files" && service.driveFor(pack.Manifest) == account.ServiceTurnsOn {
			why = ""
		}
		// An app whose own work waits here for the administrator's word is updated as any: the new version changes nothing of that.
		if why == "" || why == whyOtherServer {
			continue
		}
		lines := service.linesOfDoor(ctx, next, each.name)
		for index, line := range lines {
			lines[index].Said = line.words(next)
		}
		parts = append(parts, unreadyPart{Door: each.name, Why: why, Lines: lines})
	}
	return parts
}

// doorAsked is a part of an installed app the administrator opens by itself,
// told by the lines its review had of it: off, and closed where they said to
// keep it so, or Open, to close again: a way out that reaches anyone, or a
// part the app goes without.
type doorAsked struct {
	doorView
	Open  bool        `json:"open,omitempty"`
	Lines []askedLine `json:"lines"`
	// AsksAgain is how many people opening it asks again (asks_again.go).
	AsksAgain int `json:"asksAgain,omitempty"`
}

// doorsAsked are those of an installed app: what isn't open to it as it asks,
// each part it goes without (optional), and, in one Leafen's list didn't
// review, each access it has (accessDoors) and the ways out that reach anyone. What a
// press here opens stays here to be closed.
func (service *Service) doorsAsked(ctx context.Context, app *installed, language string) []doorAsked {
	parts := []doorAsked{}
	for _, each := range app.shutDoors() {
		parts = append(parts, doorAsked{doorView: each})
	}
	if !app.source.Reviewed {
		for _, door := range app.manifest.wideDoors() {
			parts = append(parts, doorAsked{doorView: doorView{Door: door}, Open: true})
		}
	}
	if !app.source.Reviewed {
		for _, door := range accessDoors {
			part, _ := doorNamed(door)
			if part.has(app.manifest) && !slices.ContainsFunc(parts, func(each doorAsked) bool { return each.Door == door }) {
				parts = append(parts, doorAsked{doorView: doorView{Door: door}, Open: true})
			}
		}
	}
	for _, name := range app.whole.Optional {
		// One within a part that is shut goes with that one's line until it is open (shutDoors).
		if around, within := doorAround(name); within && !around.has(app.manifest) {
			continue
		}
		// One that counts for nothing (freeParts) is never shut.
		if part, known := doorNamed(name); known && !freeParts[name] && part.has(app.whole) && !slices.ContainsFunc(parts, func(each doorAsked) bool { return each.Door == name }) {
			parts = append(parts, doorAsked{doorView: doorView{Door: name}, Open: true})
		}
	}
	if len(parts) == 0 {
		return nil
	}
	// In one order whichever are open: a press on one never moves another under the pointer.
	place := func(part doorAsked) int {
		return slices.IndexFunc(doors, func(each door) bool { return each.name == part.Door })
	}
	slices.SortStableFunc(parts, func(one, other doorAsked) int { return place(one) - place(other) })
	for index, each := range parts {
		asks := app.whole
		for _, within := range doorsIn(each.Door) {
			// What a press opens is told, and not the parts within it, which it leaves shut; and of an open part none that is shut within it.
			if !each.Open || slices.ContainsFunc(parts, func(other doorAsked) bool { return other.Door == within && !other.Open }) {
				asks = asks.without(within)
			}
		}
		parts[index].Lines = service.toldOfDoor(ctx, asks, each.Door, language)
	}
	return parts
}

// openedBy is an app's manifest as a press that opens one part tells of it: not
// the parts within that one, which it leaves shut.
func (app *installed) openedBy(door string) Manifest {
	asks := app.whole
	for _, within := range doorsIn(door) {
		asks = asks.without(within)
	}
	return asks
}

// toldOfDoor are the lines a part of an installed app's manifest is told by.
func (service *Service) toldOfDoor(ctx context.Context, asks Manifest, door, language string) []askedLine {
	whole := service.askedOf(ctx, asks, language, func(string) []byte { return nil })
	lines := service.linesOfDoor(ctx, whole, door)
	for at, line := range lines {
		lines[at].Said = line.words(whole)
	}
	return lines
}
