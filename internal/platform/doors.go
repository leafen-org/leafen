package platform

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// The parts of a manifest that open something to an app, by the names they
// have in it ("network.mail"). One list says of each whether this Leafen does
// it (built), whether a version has it (has) and whether it works here now
// (ready, given): what a screen and a worker are told of (can), what a screen has
// Leafen explain (explain), and what a version may name in optional, to be
// installed without where it can't be had. A part of the manifest that opens
// something has its line here; one that isn't built yet is a manifest's to
// write, and its functions answer not_here.

// door is a part of a manifest that opens something.
type door struct {
	name string
	// has says a version declares it.
	has func(Manifest) bool
	// built says this Leafen does it.
	built bool
	// ready says why it doesn't work on this server now, "" where it does, by
	// a name of refusals.go: reasonNotSet with no mail server set, say. Nil
	// where nothing else has to stand.
	ready func(ctx context.Context, service *Service, app *installed) string
	// causes are who closed it by why ready says it doesn't, of those an app is
	// told (causeOutsideClosed and those beside it).
	causes map[string]string
	// given says what it waits for that the administrator gives the app itself
	// (doors_given.go), nil for a part that takes nothing.
	given func(ctx context.Context, service *Service, app *installed) (awaiting, error)
	// goesOn says none of that shuts the part, so whether it is open is told without asking for it.
	goesOn bool
}

// outsideShut are the causes of a way out (outOpen), and mailShut an app's mail's (mailReady).
var (
	outsideShut = map[string]string{reasonNotApproved: causeOutsideClosed}
	mailShut    = map[string]string{reasonNotApproved: causeOutsideClosed, reasonNotSet: causeMailOff}
)

// doors are the parts, in the manifest's order.
var doors = []door{
	{name: "uses.pages", built: true, given: serviceGiven("pages"), has: func(manifest Manifest) bool { return manifest.Uses.Services["pages"] != "" }},
	{name: pagesChangeDoor, built: true, given: serviceGiven("pages"), has: func(manifest Manifest) bool { return manifest.Uses.Services["pages"] == account.AppChanges }},
	{name: "uses.messenger", built: true, given: serviceGiven("messenger"), has: func(manifest Manifest) bool { return manifest.Uses.Services["messenger"] != "" }},
	{name: "uses.drive", built: true, given: serviceGiven(driveService), has: func(manifest Manifest) bool { return manifest.Uses.Services["drive"] != "" }},
	{name: "uses.apps", built: true, has: func(manifest Manifest) bool { return len(manifest.Uses.Apps) > 0 }},
	{name: "forApps", built: true, has: func(manifest Manifest) bool { return len(manifest.ForApps) > 0 }},
	{name: "share", built: true, has: func(manifest Manifest) bool { return manifest.Share != nil }},
	{name: "agent", built: true, has: func(manifest Manifest) bool { return manifest.Agent != nil }},
	{name: "pages", built: true, has: func(manifest Manifest) bool { return manifest.Pages != nil }},
	{name: "drive", built: true, given: serviceGiven(driveService), has: func(manifest Manifest) bool { return manifest.Drive != nil }},
	{name: "files", built: true, given: serviceGiven(driveService), has: func(manifest Manifest) bool { return manifest.Files != nil },
		ready: func(ctx context.Context, service *Service, app *installed) string { return service.filesOff(ctx, app) }},
	{name: "units", built: true, given: serviceGiven(driveService), has: func(manifest Manifest) bool { return manifest.Units != "" },
		ready: func(ctx context.Context, service *Service, _ *installed) string { return service.unitsReady(ctx) }},
	{name: "people.byEmail", built: true, has: func(manifest Manifest) bool { return partOf(manifest.People).ByEmail }},
	{name: "plugins", built: true, has: func(manifest Manifest) bool { return manifest.Plugins }},
	{name: "notices", built: true, has: func(manifest Manifest) bool { return manifest.Notices }},
	{name: "schedules", built: true, ready: leftToOther, has: func(manifest Manifest) bool { return len(manifest.Schedules) > 0 }},
	{name: "jobs", built: true, has: func(manifest Manifest) bool { return len(manifest.Jobs) > 0 }},
	{name: "longRunning", built: true, ready: leftToOther, has: func(manifest Manifest) bool { return manifest.LongRunning != nil }},
	{name: "kv", built: true, has: func(manifest Manifest) bool { return manifest.KV != nil }},
	{name: "tables", built: true, has: func(manifest Manifest) bool { return len(manifest.Tables) > 0 }},
	{name: "events", built: true, has: func(manifest Manifest) bool { return len(manifest.Events) > 0 }},
	{name: "network.relay", built: true, ready: outOpen, causes: outsideShut, given: relayGiven, has: func(manifest Manifest) bool { return len(partOf(manifest.Network).Relay) > 0 }},
	{name: "network.emails", built: true, ready: outOpen, causes: outsideShut, has: func(manifest Manifest) bool { return len(partOf(manifest.Network).Emails) > 0 }},
	{name: "network.sockets", built: true, ready: outOpen, causes: outsideShut, given: socketsGiven, has: func(manifest Manifest) bool { return len(partOf(manifest.Network).Sockets) > 0 }},
	{name: "network.oauth", built: true, ready: outOpen, causes: outsideShut, given: oauthGiven, has: func(manifest Manifest) bool { return len(partOf(manifest.Network).OAuth) > 0 }},
	{name: "network.direct", built: true, ready: outDirect, has: func(manifest Manifest) bool { return len(partOf(manifest.Network).Direct) > 0 }},
	{name: "network.web", built: true, ready: outOpen, causes: outsideShut, has: func(manifest Manifest) bool { return partOf(manifest.Network).Web }},
	{name: "network.webHttp", built: true, ready: outOpen, causes: outsideShut, has: func(manifest Manifest) bool { return partOf(manifest.Network).readsHTTP() }},
	{name: "network.outside", built: true, ready: outOpen, causes: outsideShut, has: func(manifest Manifest) bool { return !partOf(manifest.Network).Outside.IsZero() }},
	{name: "network.mail", built: true, ready: mailReady, causes: mailShut, has: func(manifest Manifest) bool { return partOf(manifest.Network).Mail != nil }},
	{name: "network.hooks", built: true, ready: outOpen, causes: outsideShut, has: func(manifest Manifest) bool { return len(partOf(manifest.Network).Hooks) > 0 }},
	{name: "webhooks", built: true, has: func(manifest Manifest) bool { return len(manifest.Webhooks) > 0 }},
	{name: "endpoints", built: true, given: endpointsGiven, goesOn: true, has: func(manifest Manifest) bool { return len(manifest.Endpoints) > 0 }},
	{name: "credentials", built: true, given: credentialGiven, has: func(manifest Manifest) bool { return len(manifest.Credentials) > 0 }},
	{name: "realtime", built: true, has: func(manifest Manifest) bool { return manifest.Realtime != nil }},
	{name: "realtime.webrtc", built: true, ready: outOpen, causes: outsideShut, has: Manifest.keepsWebRTC},
	{name: "realtime.keep", built: true, has: func(manifest Manifest) bool { return partOf(manifest.Realtime).Keep != "" }},
	{name: "guests", built: true, ready: guestsIn, has: func(manifest Manifest) bool { return manifest.Guests != nil }},
	{name: "guests.byAddress", built: true, ready: guestsByAddress, has: func(manifest Manifest) bool { return partOf(manifest.Guests).ByAddress }},
	{name: "guests.actions", built: true, ready: guestsIn, has: func(manifest Manifest) bool { return len(partOf(manifest.Guests).Actions) > 0 }},
	{name: "guests.files", built: true, ready: guestFilesOpen, has: func(manifest Manifest) bool { return partOf(manifest.Guests).Files != nil }},
	{name: "device.camera", built: true, ready: takenByUpload, has: asksDevice("camera")},
	{name: "device.microphone", built: true, ready: takenByUpload, has: asksDevice("microphone")},
	{name: "device.geolocation", built: true, has: asksDevice("geolocation")},
	{name: "device.fullscreen", built: true, has: asksDevice("fullscreen")},
	{name: "device.clipboard-write", built: true, has: asksDevice("clipboard-write")},
	{name: deviceKind + deviceWakeLock, built: true, has: asksDevice(deviceWakeLock)},
	{name: deviceKind + deviceCompute, built: true, has: asksDevice(deviceCompute)},
}

// takenByUpload is why no app has the camera or the microphone: browsers give
// neither to a frame with no origin, which an app's screen is. What a person
// takes with them goes to the app as a file they give it (file_sends.go).
func takenByUpload(context.Context, *Service, *installed) string { return whyByUpload }

func asksDevice(name string) func(Manifest) bool {
	return func(manifest Manifest) bool { return slices.Contains(manifest.Device, name) }
}

// doorNamed is a part by its name in the manifest, false for one this Leafen doesn't know.
func doorNamed(name string) (door, bool) {
	at := slices.IndexFunc(doors, func(each door) bool { return each.name == name })
	if at < 0 {
		return door{}, false
	}
	return doors[at], true
}

// doorOpen says why a part of the manifest doesn't open to an app now, nil where it does.
func (service *Service) doorOpen(ctx context.Context, app *installed, name string) error {
	part, known := partCalled(name)
	if !known {
		return saysNo(reasonNotHere, "This Leafen has no %s.", name)
	}
	return service.partOpen(ctx, app, part)
}

// partOpen is doorOpen of a part itself.
func (service *Service) partOpen(ctx context.Context, app *installed, part door) error {
	name := part.name
	switch {
	case !part.built:
		return saysNo(reasonNotHere, "This Leafen has no %s.", name)
	case !part.has(app.whole):
		return saysNo(reasonNotDeclared, "The manifest doesn't ask for it (%s).", name)
	case !part.has(app.manifest):
		return app.keptShut(name)
	case part.ready != nil:
		if why := part.ready(ctx, service, app); why != "" {
			return saysNo(why, "It doesn't work on this server now (%s).", name).by(part.causes[why])
		}
	}
	if part.goesOn {
		return nil
	}
	waits, err := service.awaits(ctx, app, part)
	if err == nil && waits.shut {
		why := waits.why()
		return saysNo(why, "The administrator hasn't given the app what it needs for it yet (%s).", name).by(map[string]string{reasonNotApproved: causePartClosed}[why])
	}
	return err
}

// keptShut is the no of a part the manifest asks for and the administrator
// keeps closed, nil for any other: what a function that goes by the parts let
// says of one that isn't there.
func (app *installed) keptShut(name string) error {
	if part, known := partCalled(name); known && part.has(app.whole) && !part.has(app.manifest) {
		if !app.runs() {
			return saysNo(reasonNotApproved, "The app was stopped (%s).", name)
		}
		return saysNo(reasonNotApproved, "The administrator hasn't opened it (%s).", name).by(causePartClosed)
	}
	return nil
}

// maxOptional is how many parts a manifest may name in optional.
const maxOptional = 50

// takePart takes a part out of a manifest as JSON reads it, by its name: a
// field of an object of its, in a list of names one of them, or of what it asks
// of a service the changing, leaving it to read. put gives it back, nil where
// the manifest has no such part.
func takePart(tree map[string]any, name string) (put func()) {
	field, rest, nested := strings.Cut(name, ".")
	held, had := tree[field]
	if !had {
		return nil
	}
	if !nested {
		delete(tree, field)
		return func() { tree[field] = held }
	}
	switch held := held.(type) {
	case map[string]any:
		return takePart(held, rest)
	case string:
		if held != string(account.AppChanges) || rest != held {
			return nil
		}
		tree[field] = string(account.AppReads)
		return func() { tree[field] = held }
	case []any:
		left := slices.DeleteFunc(slices.Clone(held), func(each any) bool { return each == rest })
		if len(left) == len(held) {
			return nil
		}
		tree[field] = left
		return func() {
			now, _ := tree[field].([]any)
			tree[field] = append(slices.Clone(now), rest)
		}
	}
	return nil
}
