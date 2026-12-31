package platform

import (
	"context"
	"net/url"
	"slices"
	"sync"
)

// Where what each app sees could go (out_told.go), worked out from one look at
// what decides it: the installed apps, the links let between them, whom they
// take in, and the server's switches over all of them. A look can be had as it
// would be after a press of the administrator's, to say what that press would
// open before it does (asks_again.go).
type outLook struct {
	apps func() []*installed
	// links are those the administrator let, and error a read that failed.
	links func() ([]link, error)
	// guests says an app was let take people with no account, and blocked that
	// the server keeps them out of every app all the same.
	guests  func(appID string) bool
	blocked func() bool
	// closed says every app's ways out of the server are shut by its switch.
	closed bool
}

// looksOut is a look at what stands now, each thing read once and only where it is asked for.
func (service *Service) looksOut(ctx context.Context) outLook {
	let := map[string]bool{}
	return outLook{
		apps: sync.OnceValue(service.installedApps),
		links: sync.OnceValues(func() ([]link, error) {
			return readLinks(ctx, service.records(), `let = 1`)
		}),
		guests: func(appID string) bool {
			if _, read := let[appID]; !read {
				let[appID] = service.guestsLet(ctx, appID).Links
			}
			return let[appID]
		},
		blocked: sync.OnceValue(func() bool { return service.guestsBlocked(ctx) }),
		closed:  service.outsideClosed(ctx),
	}
}

// having is a look with an app as it would be, in place of the one installed or beside the others.
func (look outLook) having(app *installed) outLook {
	apps := slices.DeleteFunc(slices.Clone(look.apps()), func(each *installed) bool { return each.manifest.ID == app.manifest.ID })
	apps = append(apps, app)
	look.apps = func() []*installed { return apps }
	return look
}

// taking is a look with an app let take people with no account, or not.
func (look outLook) taking(appID string, let bool) outLook {
	guests := look.guests
	look.guests = func(id string) bool { return id == appID && let || id != appID && guests(id) }
	return look
}

// linked is a look with these links let beside those that are, or in place of them all.
func (look outLook) linked(beside bool, more []link) outLook {
	links := look.links
	look.links = func() ([]link, error) {
		if !beside {
			return more, nil
		}
		held, err := links()
		return append(slices.Clone(held), more...), err
	}
	return look
}

func (look outLook) byID(id string) *installed {
	if at := slices.IndexFunc(look.apps(), func(each *installed) bool { return each.manifest.ID == id }); at >= 0 {
		return look.apps()[at]
	}
	return nil
}

// of is where what an app sees could go: by its own ways out, and by those of
// the apps it tells it.
func (look outLook) of(app *installed) outTo {
	return look.own(app).and(look.others(app))
}

// and is where either could go; the email addresses are the first's alone.
func (now outTo) and(more outTo) outTo {
	all := outTo{Anyone: now.Anyone || more.Anyone, Unnamed: now.Unnamed || more.Unnamed, Places: slices.Clone(now.Places), Emails: now.Emails, Others: true}
	for _, place := range more.Places {
		if !slices.Contains(all.Places, place) {
			all.Places = append(all.Places, place)
		}
	}
	if all.Anyone {
		// The line says no more than that.
		all.Unnamed, all.Places = false, nil
	}
	return all
}

// own is where an app could send what it sees by its own ways out.
func (look outLook) own(app *installed) outTo {
	manifest := app.manifest
	if look.closed {
		// Every way out is shut by the server's switch, but those outside reaches in by.
		manifest.Network = nil
		if manifest.Realtime != nil {
			rooms := *manifest.Realtime
			rooms.WebRTC, manifest.Realtime = false, &rooms
		}
	}
	network := partOf(manifest.Network)
	emails := manifest.emailsGoTo()
	if len(manifest.anywhere()) > 0 {
		return outTo{Anyone: true, Emails: emails}
	}
	// Guests are people the app tells itself, whom the administrator lets in.
	guests := manifest.Guests != nil && look.guests(manifest.ID) && !look.blocked()
	now := outTo{Unnamed: network.Mail != nil || len(manifest.Endpoints) > 0 || guests, Emails: emails}
	add := func(address string, private bool) {
		at, err := url.Parse(address)
		switch {
		case err != nil || at.Host == "" || private:
			// One the administrator sets, or on the private network, isn't told to everyone.
			now.Unnamed = true
		case !slices.Contains(now.Places, at.Host):
			now.Places = append(now.Places, at.Host)
		}
	}
	for _, entry := range network.Relay {
		add(entry.URL, entry.PrivateNetwork || atSetting(entry.URL))
	}
	for _, socket := range manifest.socketReach("en") {
		if socket.Setting != "" {
			now.Unnamed = true
			continue
		}
		add(socket.URL, socket.PrivateNetwork)
	}
	for _, entry := range network.Direct {
		add(entry.URL, false)
	}
	for _, address := range network.Outside.Under {
		add(address, false)
	}
	return now
}

// others is where the apps an app is let work with could send what it tells
// them, by their ways out and by those of the apps they are let run actions
// of: an app that runs another's action tells it something, and is answered.
func (look outLook) others(app *installed) outTo {
	all := outTo{}
	if !slices.ContainsFunc(look.apps(), func(other *installed) bool { return app.manifest.works(other.manifest) }) {
		return all
	}
	links, err := look.links()
	if err != nil {
		// Unread, they could send it to anyone.
		return outTo{Anyone: true}
	}
	runs := func(caller, callee *installed) bool {
		return slices.ContainsFunc(links, func(each link) bool {
			return each.Caller == caller.manifest.ID && each.Callee == callee.manifest.ID && caller.manifest.Uses.runs(each.Callee, each.Action)
		})
	}
	seen := map[string]bool{app.manifest.ID: true}
	var through func(other *installed)
	through = func(other *installed) {
		if seen[other.manifest.ID] {
			return
		}
		seen[other.manifest.ID] = true
		all = all.and(look.own(other))
		for _, next := range look.apps() {
			if runs(other, next) {
				through(next)
			}
		}
	}
	for _, other := range look.apps() {
		if runs(app, other) || runs(other, app) {
			through(other)
		}
	}
	return all
}
