package platform

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// What each line of the list of what an app asks (asked_rows.go) names or
// counts, read from its manifest.

func (from askedFrom) network() networkPart   { return partOf(from.Network) }
func (from askedFrom) pages() pagesPart       { return partOf(from.Pages) }
func (from askedFrom) realtime() realtimePart { return partOf(from.Realtime) }

// partOf is a part of the manifest, empty where it has none.
func partOf[T any](part *T) (read T) {
	if part != nil {
		read = *part
	}
	return read
}

// named is a thing of a manifest's by the name it has in the reader's language, else by its key.
func (from askedFrom) named(key string, names map[string]string, of any) askedItem {
	name := oneLine(nameIn(names, from.language))
	if name == "" {
		name = key
	}
	return askedItem{Key: key, Name: name, of: of, theirs: true}
}

// itemsOf are the items of a list in a manifest.
func itemsOf[T any](things []T, item func(T) askedItem) []askedItem {
	items := make([]askedItem, 0, len(things))
	for _, thing := range things {
		items = append(items, item(thing))
	}
	return items
}

// only is the one item of a line that says it all itself, where it holds.
func only(holds bool, item askedItem) []askedItem {
	if !holds {
		return nil
	}
	if item.of == nil {
		item.of = true
	}
	item.Key = "it"
	return []askedItem{item}
}

// services are what it uses of the server's services as the person at it.
func (from askedFrom) services() []askedItem {
	return itemsOf(from.uses, func(each use) askedItem {
		return askedItem{Key: each.Service, Name: each.Title, Does: string(each.May), of: each.May}
	})
}

// others are the actions of other apps it runs, named as an install names a link.
func (from askedFrom) others() []askedItem {
	items := []askedItem{}
	for _, callee := range sortedKeys(from.Uses.Apps) {
		for _, action := range from.Uses.Apps[callee] {
			key, name := link{Caller: from.ID, Callee: callee, Action: action}.ticked(), callee+" · "+action
			for _, each := range from.links {
				if key == (link{Caller: each.Caller.ID, Callee: each.Callee.ID, Action: each.Action}).ticked() {
					name = oneLine(each.Callee.Name) + " · " + oneLine(each.Name)
				}
			}
			items = append(items, askedItem{Key: key, Name: name, of: true})
		}
	}
	return items
}

// through are the installed apps it works with that could send on, to anyone, what it tells them.
func (from askedFrom) through() []askedItem {
	return itemsOf(from.service.wideApps(from.Manifest), func(app *installed) askedItem {
		return askedItem{Key: app.manifest.ID, Name: oneLine(app.manifest.NameIn(from.language)), of: true, theirs: true}
	})
}

// callers are the actions of its own that installed apps run: their own install let them.
func (from askedFrom) callers() []askedItem {
	items := []askedItem{}
	for _, each := range from.links {
		if each.Callee.ID == from.ID {
			items = append(items, askedItem{Key: link{Caller: each.Caller.ID, Callee: from.ID, Action: each.Action}.ticked(), Name: oneLine(each.Caller.Name) + " · " + oneLine(each.Name)})
		}
	}
	return items
}

// guestReaches are the addresses what people with no account do may reach: by
// what they may run, in a room, and at an endpoint that answers anyone.
func (from askedFrom) guestReaches() []askedItem {
	by := map[string][]string{}
	reach := func(what string, addresses []string) {
		for _, address := range addresses {
			by[address] = append(by[address], what)
		}
	}
	for _, each := range partOf(from.Guests).Actions {
		reach("guests "+each.Action, each.Reaches)
	}
	reach("realtime", from.realtime().Reaches)
	for _, each := range from.Endpoints {
		reach("endpoints "+each.Key, each.Reaches)
	}
	items := []askedItem{}
	for _, each := range from.relays() {
		if by[each.Key] != nil {
			each.Secrets, each.Carries, each.of = nil, nil, by[each.Key]
			items = append(items, each)
		}
	}
	if hooks := by[reachesHooks]; hooks != nil && len(from.network().Hooks) > 0 {
		items = append(items, askedItem{Key: reachesHooks, Name: worded{"the webhooks people add", "사람들이 추가한 웹훅"}.in(from.language), of: hooks})
	}
	return items
}

// guestAlso are the lines of what comes of what people with no account do in an
// app, as it stands open: mail, and outside addresses. The choice that lets
// them in says them, beside what they may run and put in (guestsMay).
func (service *Service) guestAlso(ctx context.Context, app *installed, language string) []askedLine {
	from, lines := service.askedOf(ctx, app.guestsAside(app.whole), language, func(string) []byte { return nil }), []askedLine{}
	for _, row := range askedRows {
		if !slices.Contains([]string{askedGuestMail, askedGuestReaches}, row.kind) {
			continue
		}
		if items := row.asks(from); len(items) > 0 {
			lines = append(lines, askedLine{Kind: row.kind, Head: row.head, Items: items, Said: row.says(from, items)})
		}
	}
	return lines
}

// givenLater is a thing the administrator is to give an app once it is
// installed, by name, and the parts of its manifest that go without it.
type givenLater struct {
	Name  string   `json:"name"`
	Doors []string `json:"doors"`
}

// toGive are those of an app: the addresses and the accounts it goes without
// till then, and the secrets it sends.
func (from askedFrom) toGive() []givenLater {
	given, network := []givenLater{}, from.network()
	add := func(name, door string) {
		name = oneLine(name)
		at := slices.IndexFunc(given, func(each givenLater) bool { return each.Name == name })
		switch {
		case name == "":
		case at < 0:
			given = append(given, givenLater{Name: name, Doors: []string{door}})
		case !slices.Contains(given[at].Doors, door):
			given[at].Doors = append(given[at].Doors, door)
		}
	}
	at := func(address, door string) {
		if key, named := outbound.SettingName(address); named {
			add(nameIn(from.setting(key).Name, from.language), door)
		}
	}
	accounts := from.accounts()
	theirs := func(keys []string, door string) {
		for _, account := range accounts {
			if slices.Contains(keys, account.Key) {
				add(nameIn(account.Name, from.language), door)
			}
		}
	}
	for _, entry := range network.Relay {
		at(entry.URL, "network.relay")
		theirs(entry.Credentials, "network.relay")
	}
	for _, socket := range network.Sockets {
		at(socket.Host, "network.sockets")
		theirs(socket.Credentials, "network.sockets")
	}
	for _, entry := range network.Relay {
		for _, secret := range entry.Secrets {
			add(secret, "network.relay")
		}
	}
	return given
}

// namesGiven are those by name.
func namesGiven(given []givenLater) []string {
	names := make([]string, 0, len(given))
	for _, each := range given {
		names = append(names, each.Name)
	}
	return names
}

// newToGive are those of a package that the version installed doesn't have, but
// for what only a part kept shut goes without.
func (service *Service) newToGive(next askedFrom) []givenLater {
	app, held := service.app(next.Slug)
	if !held {
		return next.toGive()
	}
	had := askedFrom{Manifest: app.manifest, language: next.language}.toGive()
	return slices.DeleteFunc(next.toGive(), func(each givenLater) bool {
		used := slices.ContainsFunc(each.Doors, func(door string) bool { return !app.opened.keptShut(door) })
		return !used || slices.ContainsFunc(had, func(before givenLater) bool { return before.Name == each.Name })
	})
}

// The things of Leafen's an app reads, beside the services by their names.
const (
	readsUnits  = "units"
	readsTables = "tables"
	readsApps   = "apps"
)

// readsWords name what an app reads of Leafen's.
var readsWords = map[string]worded{"pages": {"pages", "페이지"}, "messenger": {"the messenger", "메신저"}, "drive": {"the drive", "드라이브"},
	"office": {"office documents", "오피스"}, readsUnits: {"departments and names", "부서와 직원 이름"}, readsTables: {"its tables in the pages", "페이지에 둔 표"},
	readsApps: {"other apps", "다른 앱"}}

// reads are the things of Leafen's an app reads, which it could send on.
func (manifest Manifest) readsOf() []string {
	reads := []string{}
	for _, service := range sortedKeys(manifest.Uses.Services) {
		// An invitation goes in the person's name, and reads nothing.
		if service != account.AppInvitations {
			reads = append(reads, string(service))
		}
	}
	for name, holds := range map[string]bool{readsUnits: manifest.Units != "", readsTables: manifest.keepsPlaces(), readsApps: len(manifest.Uses.Apps) > 0} {
		if holds {
			reads = append(reads, name)
		}
	}
	slices.SortFunc(reads, func(one, other string) int {
		order := []string{"pages", "messenger", "drive", "office", readsTables, readsUnits, readsApps}
		return slices.Index(order, one) - slices.Index(order, other)
	})
	return reads
}

// heard are the changes the app hears of: those of its own places, or with
// follows those of the databases its people chose (perPerson).
func (from askedFrom) heard(follows bool) []askedItem {
	events := slices.DeleteFunc(slices.Clone(from.Events), func(each eventPart) bool { return each.PerPerson != follows })
	return itemsOf(events, func(each eventPart) askedItem { return askedItem{Key: each.Key, Name: each.Key, of: each} })
}

// carried is what an app reads of Leafen's, where it has a way out to send it by.
func (from askedFrom) carried() []askedItem {
	network := from.network()
	if !from.keepsWebRTC() && !network.Web && network.Mail == nil && network.Outside.IsZero() && len(network.Hooks) == 0 &&
		len(network.Relay)+len(network.Sockets)+len(network.Direct)+len(from.Endpoints)+len(from.through()) == 0 {
		return nil
	}
	return itemsOf(from.readsOf(), func(each string) askedItem {
		name := each
		if words, known := readsWords[each]; known {
			name = words.in(from.language)
		}
		return askedItem{Key: each, Name: name}
	})
}

// files are the kinds of file it opens in the drive, to read them or to save them too.
func (from askedFrom) files() []askedItem {
	items, drive, may := []askedItem{}, partOf(from.Drive), string(from.Uses.Services["drive"])
	for _, extension := range slices.Concat(drive.PrimaryFileExtensions, drive.SecondaryFileExtensions) {
		items = append(items, askedItem{Key: "." + extension, Name: "." + extension, Does: may, of: may})
	}
	for _, kind := range slices.Concat(drive.PrimaryMimeTypes, drive.SecondaryMimeTypes) {
		name := kind
		if words, known := fileWords[kind]; known {
			name = words.in(from.language)
		}
		items = append(items, askedItem{Key: kind, Name: name, Does: may, of: may})
	}
	return items
}

// agents are the actions it gives a person's agent that fit.
func (from askedFrom) agents(fits func(agentAction) bool) []askedItem {
	items := []askedItem{}
	for _, each := range partOf(from.Agent).Actions {
		if !fits(each) {
			continue
		}
		item := from.named(each.Action, each.Name, each)
		if from.finalForAgents(each) {
			item.Does = doesFinal
		}
		items = append(items, item)
	}
	return items
}

// sockets are the TCP and TLS addresses it opens, or the settings the administrator gives them in.
func (from askedFrom) sockets() []askedItem {
	items := []askedItem{}
	for index, view := range from.socketReach(from.language) {
		socket := from.Network.Sockets[index]
		over, address, _ := strings.Cut(view.URL, "://")
		item := askedItem{Key: view.URL, Name: address, Over: over, Private: view.PrivateNetwork, Carries: from.credentials(socket.Credentials), Mails: from.mails(socket), of: socket}
		if view.Setting != "" {
			key, _ := outbound.SettingName(socket.Host)
			item.Setting, item.of = oneLine(view.Setting), []any{socket, from.setting(key)}
		}
		items = append(items, item)
	}
	return items
}

// credentials are what people give it, by name: an account of the app's own is
// told by itself (givenBy).
func (from askedFrom) credentials(keys []string) []string {
	names := []string{}
	for _, credential := range from.Credentials {
		if slices.Contains(keys, credential.Key) && credential.Owner != ownerApp {
			names = append(names, oneLine(nameIn(credential.Name, from.language)))
		}
	}
	return names
}

// relays are the addresses its worker reaches through Leafen.
func (from askedFrom) relays() []askedItem {
	named := slices.DeleteFunc(slices.Clone(from.network().Relay), from.isList) // told by a line of their own (lists)
	return itemsOf(named, func(entry relayEntry) askedItem {
		item := askedItem{Key: entry.URL, Name: entry.URL, Private: entry.PrivateNetwork, Secrets: entry.Secrets,
			Carries: append(from.credentials(entry.Credentials), entry.OAuth...), of: entry}
		if key, named := outbound.SettingName(entry.URL); named {
			item.Over, item.Setting, item.of = "https", oneLine(nameIn(from.setting(key).Name, from.language)), []any{entry, from.setting(key)}
		}
		return item
	})
}

// lists are the lists of addresses the administrator keeps for it, with what
// they may let it do at each address there.
func (from askedFrom) lists() []askedItem {
	kept := slices.DeleteFunc(slices.Clone(from.network().Relay), func(entry relayEntry) bool { return !from.isList(entry) })
	return itemsOf(kept, func(entry relayEntry) askedItem {
		key, _ := outbound.SettingName(entry.URL)
		setting := from.setting(key)
		return askedItem{Key: key, Name: oneLine(nameIn(setting.Name, from.language)), theirs: true, of: setting,
			May: slices.DeleteFunc(slices.Clone(outbound.Mays), func(may string) bool { return !slices.Contains(setting.Allow, may) })}
	})
}

// logins are the outside logins it asks for, with where people log in.
func (from askedFrom) logins() []askedItem {
	return itemsOf(from.network().OAuth, func(provider outbound.Provider) askedItem {
		item := askedItem{Key: provider.Key, Name: provider.Key, ForApp: provider.ForApp(), Scopes: provider.Scopes, of: provider}
		if at, err := url.Parse(provider.AuthorizeURL); err == nil {
			item.Host = at.Host
		}
		if at, err := url.Parse(provider.TokenURL); err == nil && at.Host != item.Host {
			item.Trades = at.Host
		}
		return item
	})
}

// carriedLogins are those that go by a registration the app carries, which
// the administrator has nothing to give for.
func (from askedFrom) carriedLogins() []askedItem {
	items := []askedItem{}
	for _, provider := range from.network().OAuth {
		if provider.Client == nil {
			continue
		}
		item := askedItem{Key: provider.Key, Name: provider.Key, Client: provider.Client.ID, Same: from.sameClient(provider.Client.ID), of: provider.Client}
		if at, err := url.Parse(provider.AuthorizeURL); err == nil {
			item.Host = at.Host
		}
		if at, err := url.Parse(provider.TokenURL); err == nil {
			item.Trades = at.Host
		}
		items = append(items, item)
	}
	return items
}

// sameClient names the other apps installed whose logins carry a registration:
// its service says one name for them all, and nothing proves whose it is.
func (from askedFrom) sameClient(id string) []string {
	names := []string{}
	if from.service == nil {
		return names
	}
	for _, app := range from.service.installedApps() {
		if app.manifest.ID != from.ID && slices.ContainsFunc(partOf(app.whole.Network).OAuth, func(each outbound.Provider) bool { return each.Client != nil && each.Client.ID == id }) {
			names = append(names, oneLine(app.manifest.NameIn(from.language)))
		}
	}
	return names
}

// endpoints are where programs outside Leafen reach it, or those of them that answer anyone once opened.
func (from askedFrom) endpoints(public bool) []askedItem {
	items := []askedItem{}
	for _, endpoint := range from.Endpoints {
		if !public || endpoint.Public {
			items = append(items, from.named(endpoint.Key, endpoint.Name, endpoint))
		}
	}
	return items
}

// imagesAnywhere are those of them whose images other websites may show, once opened.
func (from askedFrom) imagesAnywhere() []askedItem {
	items := []askedItem{}
	for _, endpoint := range from.Endpoints {
		if endpoint.Images == imagesAnywhere {
			items = append(items, from.named(endpoint.Key, endpoint.Name, endpoint.Images))
		}
	}
	return items
}

// frames are those of them whose pages show other websites.
func (from askedFrom) frames() []askedItem {
	items := []askedItem{}
	for _, endpoint := range from.Endpoints {
		if endpoint.Frames {
			items = append(items, from.named(endpoint.Key, endpoint.Name, true))
		}
	}
	return items
}

// privately says it reaches the private network.
func (from askedFrom) privately() bool {
	return slices.ContainsFunc(slices.Concat(from.sockets(), from.relays()), func(each askedItem) bool { return each.Private })
}

// givenBy are the accounts it asks for that a person gives, or the administrator for the app.
func (from askedFrom) givenBy(owner string) []askedItem {
	items := []askedItem{}
	for _, each := range from.Credentials {
		if (each.Owner == ownerApp) == (owner == ownerApp) {
			items = append(items, from.named(each.Key, each.Name, each))
		}
	}
	return items
}
