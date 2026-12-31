package platform

import (
	"slices"

	"leafen.org/leafen/internal/account"
)

// Whether an app has a way out: what it reads here could leave the server by
// something it asks for. It is told in this one place, for the review of an
// install, an agent's, a new version's and one from a repository alike
// (asked_boxes.go): an app Leafen's list didn't review that has one starts
// with every access of its closed, and one that has none with each open. So a
// part that isn't said here, or can't be told, is a way out.

// wayOut is what a part of a manifest is said to be.
type wayOut struct {
	goes bool
	// why is why it does or doesn't, for whoever adds a part to read.
	why string
}

// waysOut says it of each part in doors, by its name.
var waysOut = map[string]wayOut{
	"uses.pages": {false, "the app reads pages as its person"},
	"uses.pages.change": {false, "nothing it writes has an address outside read (internal/app/app_pictures_outside.go), " +
		"and publishing is asked of its person; that a page published already shows what it writes there is said beside it (standsOpen)"},
	"uses.messenger": {false, "its links have nothing read and its pictures go where it may; " +
		"inviting is asked of its person, and that guests, another organization or a joined Slack may read a channel it writes in is said beside it (standsOpen)"},
	"uses.drive":     {false, "opening a file to others is asked of its person; that a folder open by its link shows what it puts there is said beside it (standsOpen)"},
	"uses.apps":      {false, "as the app it runs actions of does: sendsOut follows it"},
	"forApps":        {false, "as the app that runs its actions does: sendsOut follows it"},
	"agent":          {false, "its person's own agent runs it"},
	"pages":          {false, "its blocks are drawn on the server's pages, by the screen's own rules"},
	"drive":          {false, "it opens files its person opens with it, as uses.drive lets it"},
	"files":          {false, "a place of its own, whose files go to people here alone"},
	"units":          {false, "it reads the departments and names here"},
	"people.byEmail": {false, "it is told whose an address it has already is, and never an address"},
	"plugins":        {false, "code others wrote runs here, with nothing it could reach"},
	"notices":        {false, "they go to people with an account here"},
	"schedules":      {false, "when it runs"},
	"jobs":           {false, "when it runs"},
	"longRunning":    {false, "how long it runs"},
	"kv":             {false, "its own data"},
	"share":          {false, "a person makes the link and what is given goes by it alone: the run that makes it has the app's own data and no other way (sealed_runs.go)"},
	"tables":         {false, "databases of its own on the server's pages"},
	"events":         {false, "it hears of what changes here"},

	"network.relay":   {true, "an address outside"},
	"network.emails":  {true, "people's email addresses, in what its relay sends"},
	"network.sockets": {true, "a server outside"},
	"network.oauth":   {true, "a login outside"},
	"network.direct":  {true, "an address its screen reaches itself"},
	"network.web":     {true, "any address on the internet"},
	"network.webHttp": {true, "any address on the internet"},
	"network.outside": {true, "a page outside opened in a new tab, its address carrying what the app wrote in it"},
	"network.mail":    {true, "mail"},
	"network.hooks":   {true, "addresses its people give"},
	"webhooks":        {false, "a call is answered the same before the app hears of it (hooks.go)"},
	"endpoints":       {true, "they answer those outside"},
	"credentials":     {false, "its people's accounts, sent only by the network's parts"},

	"realtime":               {false, "rooms of people here; those without an account come by guests"},
	"realtime.webrtc":        {true, "its people's screens reach each other, and servers outside, straight"},
	"realtime.keep":          {false, "how long a room is kept"},
	"guests":                 {true, "people without an account"},
	"guests.byAddress":       {true, "anyone with the app's address"},
	"guests.actions":         {true, "what people without an account may do"},
	"guests.files":           {true, "files of people without an account"},
	"device.camera":          {false, "what its person's device has"},
	"device.microphone":      {false, "what its person's device has"},
	"device.geolocation":     {false, "what its person's device has"},
	"device.fullscreen":      {false, "how its screen is drawn"},
	"device.clipboard-write": {false, "its person pastes it themself"},

	deviceKind + deviceWakeLock: {false, "how its screen is drawn"},
	deviceKind + deviceCompute:  {false, "its screen computes on its person's device"},
}

// goesOut says a part is a way out: so is one waysOut doesn't name.
func goesOut(door string) bool {
	said, known := waysOut[door]
	return !known || said.goes
}

// sendsOut says an app that asks what a manifest does could send what it reads
// here out of the server, itself or by another app it works with, in either's
// favour: one that runs an action of the other's tells it what it knows, and is
// told what the other does. An app it names that isn't here can't be told.
func (service *Service) sendsOut(manifest Manifest) bool {
	return service.sendsOutBeside(manifest, map[string]bool{})
}

func (service *Service) sendsOutBeside(manifest Manifest, seen map[string]bool) bool {
	if seen[manifest.ID] {
		return false
	}
	seen[manifest.ID] = true
	if slices.ContainsFunc(doors, func(each door) bool { return goesOut(each.name) && each.has(manifest) }) {
		return true
	}
	for name := range manifest.Uses.Services {
		// A service this Leafen knows no part for, and so can't close.
		if _, known := doorNamed("uses." + name); !known {
			return true
		}
	}
	return service.sendsByOthers(manifest, seen)
}

// sendsByOthers says an app it works with could, or one it names isn't here to be told; seen are those told of already, itself among them.
func (service *Service) sendsByOthers(manifest Manifest, seen map[string]bool) bool {
	for id := range manifest.Uses.Apps {
		if !seen[id] && service.appByID(id) == nil {
			return true
		}
	}
	return slices.ContainsFunc(service.installedApps(), func(app *installed) bool {
		// By all it asks: a way out closed to it now may be opened later.
		return manifest.works(app.whole) && service.sendsOutBeside(app.whole, seen)
	})
}

// sendingCallers are the installed apps that run actions of a manifest's app
// and have a way out: what it tells them could go by that.
func (service *Service) sendingCallers(manifest Manifest) []*installed {
	return slices.DeleteFunc(service.installedApps(), func(app *installed) bool {
		return app.manifest.ID == manifest.ID || len(app.manifest.Uses.Apps[manifest.ID]) == 0 ||
			!service.sendsOutBeside(app.whole, map[string]bool{manifest.ID: true})
	})
}

// tellingApps are the installed apps that read what is in Leafen and tell a
// manifest's app of it, by running its actions or by those it runs of theirs,
// where it has a way out; but for two apps Leafen's list reviewed both, and
// for what an unreviewed one runs, which has the box of uses.apps.
func (service *Service) tellingApps(manifest Manifest, from source) []*installed {
	if !service.sendsOut(manifest) {
		return nil
	}
	return slices.DeleteFunc(service.installedApps(), func(app *installed) bool {
		tells := len(app.manifest.Uses.Apps[manifest.ID]) > 0 || from.Reviewed && len(manifest.Uses.Apps[app.manifest.ID]) > 0
		return app.manifest.ID == manifest.ID || !tells || app.source.Reviewed && from.Reviewed || len(app.manifest.readsOf()) == 0
	})
}

// told says an installed app that reads what is in Leafen runs actions of a manifest's app, and so tells it.
func (service *Service) told(manifest Manifest) bool {
	return slices.ContainsFunc(service.installedApps(), func(app *installed) bool {
		return app.manifest.ID != manifest.ID && len(app.manifest.Uses.Apps[manifest.ID]) > 0 && len(app.manifest.readsOf()) > 0
	})
}

// standsOpenAt are the places people here open to those outside, by the service
// an app that changes things there could write in one of: what it writes is seen
// there, though it sends nothing out itself, and opening one is asked of its
// person each time.
var standsOpenAt = []struct {
	service string
	place   worded
}{
	{"pages", worded{"pages published to the web", "웹에 게시한 페이지"}},
	{driveService, worded{"files and folders open by their link", "링크로 열어 둔 파일과 폴더"}},
	{"messenger", worded{"channels guests or other organizations are in, or joined to Slack", "게스트나 다른 조직이 있거나 Slack과 이어진 채널"}},
}

// writesIn are the services of those that a manifest asks to change.
func writesIn(manifest Manifest) []string {
	services := []string{}
	for _, each := range standsOpenAt {
		if manifest.Uses.Services[each.service] == account.AppChanges {
			services = append(services, each.service)
		}
	}
	return services
}

func (from askedFrom) standsOpen() []askedItem {
	items := []askedItem{}
	for _, each := range standsOpenAt {
		if slices.Contains(writesIn(from.Manifest), each.service) {
			items = append(items, askedItem{Key: each.service, Name: each.place.in(from.language), of: each.service})
		}
	}
	return items
}

// accessDoors are the parts by which an app reaches what is in Leafen, or
// outside it: each of them a box of its own in the review of an app Leafen's
// list didn't review. Whom it lets in with no account, and what it answers
// outside, are the administrator's to let by a press of their own already.
var accessDoors = []string{"uses.pages", pagesChangeDoor, "uses.messenger", "uses.drive", "uses.apps", "tables", "events", "units", "people.byEmail",
	"network.relay", emailsDoor, "network.direct", "network.sockets", "network.oauth", "network.outside", "network.mail"}

// accessesShut are those an app asks for that the administrator keeps closed,
// and the ways out that reach anyone, but for one within another that is.
func (app *installed) accessesShut() []string {
	shut, wide := []string{}, app.whole.wideDoors()
	for _, each := range app.shutDoors() {
		if slices.Contains(accessDoors, each.Door) || slices.Contains(wide, each.Door) {
			shut = append(shut, each.Door)
		}
	}
	return shut
}

// pagesChangeDoor is changing pages, apart from reading them: a manifest that
// asks to change ("uses": {"pages": "change"}) has both, and the administrator
// may open the reading alone.
const pagesChangeDoor = "uses.pages.change"
