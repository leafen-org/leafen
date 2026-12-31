package platform

import (
	"context"
	"encoding/json"
	"slices"
)

// What a package asks of the administrator who installs it, in one list:
// their review's window draws it line by line (packageAbout; the page web's
// PlatformAppAsks.tsx), and the question their agent's install puts to them
// says the same lines in the same order (installQuestion). A line is a kind
// of thing the package asks, and an update marks in it what isn't open to the
// app yet, by the same comparison that has a version wait for the
// administrator (update_asks.go). Each line is Leafen's own, made of the
// manifest alone; what the app says of itself is never among them.
//
// Every part of the manifest that counts is told by a row (asked_rows.go).
// The web build holds that (scripts/generate-app-asks.mjs): a part of the
// manifest that is neither there nor among the free ones (freeParts) stops
// it, and so does a kind the window has no line for.

// The kinds of things a package asks, in the order they are read.
const (
	askedDetails         = "details"
	askedNoData          = "noData"
	askedUses            = "uses"
	askedLinks           = "links"
	askedUnits           = "units"
	askedPeopleByEmail   = "peopleByEmail"
	askedTables          = "tables"
	askedEvents          = "events"
	askedFollows         = "follows"
	askedDriveFiles      = "driveFiles"
	askedDriveMakes      = "driveMakes"
	askedSharedDrives    = "sharedDrives"
	askedNoOutside       = "noOutside"
	askedStandsOpen      = "standsOpen"
	askedWebRTC          = "webrtc"
	askedWeb             = "web"
	askedWebHTTP         = "webHttp"
	askedMail            = "mail"
	askedOutsidePages    = "outsidePages"
	askedPrivateNetwork  = "privateNetwork"
	askedRelay           = "relay"
	askedAddresses       = "addresses"
	askedSockets         = "sockets"
	askedDirect          = "direct"
	askedLogins          = "logins"
	askedCarriedLogins   = "carriedLogins"
	askedAccounts        = "accounts"
	askedCredentials     = "credentials"
	askedHooks           = "hooks"
	askedEmails          = "emails"
	askedWebhooks        = "webhooks"
	askedEndpoints       = "endpoints"
	askedThrough         = "through"
	askedCarries         = "carries"
	askedNoGuests        = "noGuests"
	askedGuestActions    = "guestActions"
	askedGuestFiles      = "guestFiles"
	askedGuestMail       = "guestMail"
	askedGuestReaches    = "guestReaches"
	askedGuests          = "guests"
	askedPublicEndpoints = "publicEndpoints"
	askedImagesAnywhere  = "imagesAnywhere"
	askedFrames          = "frames"
	askedFiles           = "files"
	askedPlugins         = "plugins"
	askedDevice          = "device"
	askedAgentDoes       = "agentDoes"
	askedAgentAsks       = "agentAsks"
	askedAgentReads      = "agentReads"
	askedNotices         = "notices"
	askedOpens           = "opens"
	askedCalled          = "called"
	askedBlocks          = "blocks"
	askedSidePanel       = "sidePanel"
	askedSlashItems      = "slashItems"
	askedMenuActions     = "menuActions"
	askedPropertyEditors = "propertyEditors"
	askedSchedules       = "schedules"
	askedJobs            = "jobs"
	askedLongRunning     = "longRunning"
	askedRoomLoop        = "roomLoop"
	askedRooms           = "rooms"
	askedKept            = "kept"
	askedMemory          = "memory"
	askedTimeout         = "timeout"
	askedStorage         = "storage"
)

// The heads of the review a line is told under. The first three are always
// there, saying so where there is nothing of theirs.
const (
	// headData is what of Leafen's the app reads, headOut what goes out of the
	// server, headGuests who comes in with no account, headFiles its own files,
	// and headMore what else stands before the details.
	headData   = "data"
	headOut    = "out"
	headGuests = "guests"
	headFiles  = "files"
	headMore   = "more"
	// inDetail is a line of the details alone.
	inDetail = ""
)

// headless are the lines of the heads that have none.
var headless = map[string]string{headData: askedNoData, headOut: askedNoOutside, headGuests: askedNoGuests}

// askedLine is a line of the list, with what it names or counts.
type askedLine struct {
	Kind  string      `json:"kind"`
	Head  string      `json:"head,omitempty"`
	Items []askedItem `json:"items"`
	// Said is the line in the server's own words, for a window made before
	// its kind was: a desktop app draws the screens it carries.
	Said []string `json:"said"`
	// plain is Said without what an update makes of it, which such a window says itself (asked_before.go).
	plain []string
}

// askedItem is one thing a line tells of: its name in the reader's language,
// or none where the line says it all.
type askedItem struct {
	// Key tells it from the line's others, and from what the version installed asked.
	Key  string `json:"key"`
	Name string `json:"name,omitempty"`
	// Change says what an update makes of it: askedAnew or askedMore, "" for what is open already.
	Change string `json:"change,omitempty"`
	// Stands says it isn't opened by the install alone: askedShut for what the
	// administrator closed before, askedBoxed for what a box of theirs opens (asked_boxes.go).
	Stands string `json:"stands,omitempty"`
	// Count is the number the line is about, and Given what this server gives of it.
	Count int `json:"count,omitzero"`
	Given int `json:"given,omitzero"`
	// Does is how far it goes: to read or to change, or what an action opened to other apps does
	// (openedAction), or that one of an agent's can't be undone (doesFinal).
	Does string `json:"does,omitempty"`
	// Private says an address is on the private network; Secrets are the
	// administrator's secrets that go there, and Carries the people's
	// credentials and outside logins that do.
	Private bool     `json:"private,omitempty"`
	Secrets []string `json:"secrets,omitempty"`
	Carries []string `json:"carries,omitempty"`
	// Setting names the address the administrator sets, for a socket that opens there.
	Setting string `json:"setting,omitempty"`
	// Host is where people log in to an outside account, and ForApp says the login is the app's own.
	Host   string `json:"host,omitempty"`
	ForApp bool   `json:"forApp,omitempty"`
	// Trades is the host that trades a login's codes for tokens, and so has them, where it is another
	// than Host or the login's registration is the app's own; Client is that registration's ID, and
	// Same the names of the apps installed whose logins carry it too.
	Trades string   `json:"trades,omitempty"`
	Client string   `json:"client,omitempty"`
	Same   []string `json:"same,omitempty"`
	// Kinds are what the screen loads from an address itself, and Scopes what
	// a login asks of the outside account.
	Kinds  []string `json:"kinds,omitempty"`
	Scopes []string `json:"scopes,omitempty"`
	// May is what the administrator may let it do at each address of a list they keep (outbound.Mays).
	May []string `json:"may,omitempty"`
	// Note says more of whom a table or a set time is for (askedHidden and the others).
	Note string `json:"note,omitempty"`
	// Over is how a connection goes: "tls" or "https", encrypted, or "tcp".
	Over string `json:"over,omitempty"`
	// Address says guests come by the app's own address too, or mail goes to any.
	Address bool `json:"address,omitempty"`
	// Mails says a connection is to a server that sends mail on, to anyone.
	Mails bool `json:"mails,omitempty"`
	// of is what the manifest says of it, which an update is held against; nil for a line that asks nothing.
	of any
	// theirs says the name is of the app's maker's own wording (quoted).
	theirs bool
}

const (
	askedAnew = "new"
	askedMore = "more"

	askedShut  = "shut"
	askedBoxed = "boxed"

	askedHidden    = "hidden"
	askedLocked    = "locked"
	askedPerPerson = "perPerson"
)

// askedFrom is a package as the list is read from it, or the version of it
// installed, in the language of who reads it.
type askedFrom struct {
	Manifest
	service  *Service
	language string
	// uses are what it uses of the server's services as the person at it.
	uses []use
	// links are what installing it does to the links between apps, none for the version installed.
	links []reviewedLink
	// file is one of its files.
	file func(name string) []byte
	// guestsByLink says people with no account come in by links alone, as the
	// review asks it or as it is let, though the version opens by its address too.
	guestsByLink bool
	// installs says it is a package's, as its install is reviewed (askedAsIn).
	installs bool
}

// askedRow is a kind of thing a package asks: the manifest's parts that say
// it, the head it is told under, what of it a package asks, and the lines
// that tell an administrator of it in the question their agent puts to them
// (asked_says.go).
type askedRow struct {
	kind  string
	parts []string
	head  string
	asks  func(from askedFrom) []askedItem
	says  func(from askedFrom, items []askedItem) []string
}

// askedBy is what a package asks, a line for each kind of it, and the boxes
// its review has.
func (service *Service) askedBy(ctx context.Context, pack Package, from source, language string) ([]askedLine, []askedBox) {
	lines, boxes, next := service.askedLines(ctx, pack, from, language, installAnswers{})
	for index, line := range lines {
		lines[index].Said = line.words(next)
		line.Items = slices.Clone(line.Items)
		for at := range line.Items {
			line.Items[at].Change = ""
		}
		lines[index].plain = line.words(next)
	}
	for _, box := range boxes {
		for index, line := range box.Lines {
			box.Lines[index].Said = line.words(next)
		}
	}
	return lines, boxes
}

// words are a line as the question an administrator's agent puts to them says it.
func (line askedLine) words(from askedFrom) []string {
	at := slices.IndexFunc(askedRows, func(row askedRow) bool { return row.kind == line.Kind })
	return askedRows[at].says(from, line.Items)
}

// askedOf is a manifest as the list is read from it.
func (service *Service) askedOf(ctx context.Context, manifest Manifest, language string, file func(name string) []byte) askedFrom {
	return askedFrom{Manifest: manifest, service: service, language: language, uses: service.uses(ctx, manifest, language), file: file}
}

// askedAsIn is a package as the review of its install reads the list from it.
func (service *Service) askedAsIn(ctx context.Context, pack Package, language string) askedFrom {
	next := service.askedOf(ctx, pack.Manifest, language, func(name string) []byte { return pack.Files[name] })
	next.installs, next.uses = true, service.usesOnceIn(pack.Manifest, next.uses, language)
	return next
}

func (service *Service) askedLines(ctx context.Context, pack Package, from source, language string, answers installAnswers) ([]askedLine, []askedBox, askedFrom) {
	next := service.askedAsIn(ctx, pack, language)
	// dropped read: unread, nothing is said of other apps, and the install lets none that can't be undone
	next.links, _ = service.linksReviewed(ctx, pack, language)
	app, held := service.app(pack.Manifest.Slug)
	if line := service.guestsLineOf(ctx, pack, from, language); held && line != nil {
		next.guestsByLink = line.Yes == guestsSaidLinks
	} else if held {
		let := service.guestsLet(ctx, app.manifest.ID)
		next.guestsByLink = let.Links && !let.opensTo(app.audience)
	}
	was := askedFrom{}
	if held {
		was = service.askedOf(ctx, app.manifest, language, func(name string) []byte {
			// dropped read: unread, the file counts as changed
			kept, _, _ := service.file(ctx, app.manifest.Slug, name)
			return kept
		})
	}
	lines := []askedLine{}
	for _, row := range askedRows {
		items := row.asks(next)
		if len(items) == 0 {
			continue
		}
		if held {
			before := row.asks(was)
			for index := range items {
				items[index].Change = items[index].changedFrom(before)
			}
		}
		lines = append(lines, askedLine{Kind: row.kind, Head: row.head, Items: items})
	}
	boxes := answers.ticks(service.boxesOf(ctx, pack, from, next))
	stand(lines, next, service.opensAlone(pack.Manifest, app, boxes), boxes)
	lines = headed(lines)
	// An update that asks more in what no line names: a file kind's page, say.
	marked := slices.ContainsFunc(lines, func(line askedLine) bool {
		return slices.ContainsFunc(line.Items, func(item askedItem) bool { return item.Change != "" || item.Stands != "" })
	})
	if held && !marked && app.opened.waits(pack.Manifest) {
		lines = slices.Insert(lines, 0, askedLine{Kind: askedDetails, Items: []askedItem{{Key: askedDetails}}})
	}
	return lines, boxes, next
}

// headed puts the lines under their heads in order, in each the ones that
// reach anyone first, and says of each head that has none that it has none.
func headed(lines []askedLine) []askedLine {
	ordered := []askedLine{}
	for _, head := range []string{headData, headOut, headGuests, headFiles, headMore, inDetail} {
		of := slices.DeleteFunc(slices.Clone(lines), func(line askedLine) bool { return line.Head != head })
		slices.SortStableFunc(of, func(one, other askedLine) int { return other.width() - one.width() })
		// What it reads could go by the ways out: said right after the widest of them.
		if at := slices.IndexFunc(of, func(line askedLine) bool { return line.Kind == askedCarries }); at > 1 {
			carries, after := of[at], 1
			if of[1].Kind == askedWebHTTP {
				after = 2 // it says more of the line before
			}
			of = slices.Insert(slices.Delete(of, at, at+1), after, carries)
		}
		// What it writes where people opened a place already isn't what it sends itself: said beside that it sends nothing.
		if none := headless[head]; none != "" && !slices.ContainsFunc(of, func(line askedLine) bool { return line.Kind != askedStandsOpen }) {
			of = slices.Insert(of, 0, askedLine{Kind: none, Head: head, Items: []askedItem{{Key: none}}})
		}
		ordered = append(ordered, of...)
	}
	return ordered
}

// width says how far a line's way out reaches: to anyone it names no one of,
// or to those it names.
func (line askedLine) width() int {
	switch line.Kind {
	case askedWebRTC, askedWeb, askedWebHTTP, askedThrough, askedAddresses, askedHooks:
		return 1
	case askedMail:
		if line.Items[0].Address {
			return 1
		}
	case askedOutsidePages:
		if line.Items[0].Key == "*" {
			return 1
		}
	case askedSockets, askedRelay:
		if slices.ContainsFunc(line.Items, func(each askedItem) bool { return each.Mails || each.Setting != "" }) {
			return 1
		}
	}
	return 0
}

// changedFrom says what an update makes of a thing it asks, held against
// those of its kind open to the app now.
func (item askedItem) changedFrom(before []askedItem) string {
	if item.of == nil {
		return ""
	}
	at := slices.IndexFunc(before, func(was askedItem) bool { return was.Key == item.Key })
	switch {
	case at < 0:
		return askedAnew
	case !asksWithin(asJSON(item.of), asJSON(before[at].of)):
		return askedMore
	}
	return ""
}

// asJSON is a manifest's thing as JSON reads it, without its words.
func asJSON(thing any) any {
	raw, _ := json.Marshal(thing)
	read := any(nil)
	_ = json.Unmarshal(raw, &read)
	return wordless(read)
}
