package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/agenttools"
)

// The administrator's agent opens an app's accesses as they tell it to, and
// closes them: as it installs the app (open), or of an app installed. Each time
// the administrator is asked, by what the part lets the app do and, where what
// it reads could then go out, that it could. A way out that reaches anyone
// stays their own press alone, on a screen.

// accessRoute opens or closes one part of an installed app for an agent's key,
// at the administrator's yes: {"app": "app:<slug>", "part": "uses.pages", "open": true}.
const accessRoute = ownPrefix + "api/apps/access"

// boxPersonOnly refuses a key a way out that reaches anyone.
func boxPersonOnly() *account.AppRefusal {
	return &account.AppRefusal{Status: http.StatusForbidden, Body: refusalBody("box_person_only",
		"Only the server's administrator, ticking it in the app's review or in Server admin › Apps, opens a way out of the server that reaches anyone.")}
}

// opensAsTold says a part may be opened by an agent at the administrator's yes:
// an access whose places its version names.
func (manifest Manifest) opensAsTold(door string) bool {
	return slices.Contains(accessDoors, door) && !slices.Contains(manifest.wideDoors(), door)
}

// setAccess is the route: the box of an app's detail, for a key.
func (service *Service) setAccess(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	app, door, open, refusal := service.accessAsked(request, identity)
	if refusal != nil {
		refuseAs(response, refusal)
		return
	}
	service.pressDoor(response, request, app, door, open, identity)
}

// accessAsked reads what the route is asked, or why it wouldn't.
func (service *Service) accessAsked(request *http.Request, identity account.Identity) (*installed, string, bool, *account.AppRefusal) {
	asked := struct {
		App  string `json:"app"`
		Part string `json:"part"`
		Open *bool  `json:"open"`
	}{}
	no := func(status int, code, message string) (*installed, string, bool, *account.AppRefusal) {
		return nil, "", false, &account.AppRefusal{Status: status, Body: refusalBody(code, message)}
	}
	if err := readJSON(request, &asked); err != nil || asked.Open == nil {
		return no(http.StatusBadRequest, "door_invalid", `This takes {"app": "app:<slug>", "part": "uses.pages", "open": true}.`)
	}
	slug, _ := appSlug(asked.App)
	app, held := service.app(slug)
	part, known := doorNamed(asked.Part)
	if !held || !known || !part.has(app.whole) {
		return no(http.StatusNotFound, "door_not_found", "No such installed app that asks for that: platform-admin-list-apps names each app's parts (doors).")
	}
	if *asked.Open && !pressed(identity) && !app.whole.opensAsTold(asked.Part) {
		return nil, "", false, boxPersonOnly()
	}
	if around, within := doorAround(asked.Part); *asked.Open && within && !around.has(app.manifest) {
		return no(http.StatusConflict, "door_around_shut", "Open the part it is in first: "+around.name+".")
	}
	return app, asked.Part, *asked.Open, nil
}

// accessQuestion words it for the administrator: what the part lets the app do,
// that what it reads could go out, where it could once this is open, and how
// many people that asks again.
func (service *Service) accessQuestion(request *http.Request, identity account.Identity, language string, say func(string, ...any) string) (account.AppQuestion, error) {
	app, door, open, refusal := service.accessAsked(request, identity)
	if refusal != nil {
		return account.AppQuestion{}, *refusal
	}
	ctx, details := request.Context(), []string{}
	for _, line := range service.toldOfDoor(ctx, app.openedBy(door), door, language) {
		details = append(details, line.Said...)
	}
	if name, named := app.whole.accessName(door, language); named {
		details = []string{name}
	}
	if said := service.sendsOnceOpen(ctx, app, door, language); open && said != "" {
		details = append(details, said)
	}
	if open {
		again := service.countsAgain(ctx)
		if err := again.sayTo(&details, again.byDoor(app, door), language); err != nil {
			return account.AppQuestion{}, err
		}
	}
	return account.AppQuestion{Does: say(map[bool]string{true: "opens", false: "shuts"}[open]) + " · " + quoted(language, app.manifest.NameIn(language)), Details: details, Always: true}, nil
}

// sendsOnceOpen says what an app Leafen's list didn't review could send, and
// where to, once a part of its manifest is open too: in an agent's question, and
// wherever else an administrator opens one part alone. "" where nothing goes.
func (service *Service) sendsOnceOpen(ctx context.Context, app *installed, door, language string) string {
	is := opened{parts: copyParts(app.opened.parts), closed: app.opened.closed}
	if app.source.Reviewed || is.open(asksOf(app.whole), door) != nil {
		return ""
	}
	return service.askedOf(ctx, is.lets(app.whole), language, nil).couldSend(service.guestsOn(ctx, app))
}

// accessWords say an access in a question as its box is named on the screen:
// where the app asks to read, and where it asks to change too.
var accessWords = map[string][2]worded{
	"uses.pages":     {{"Read pages", "페이지 읽기"}, {"Read pages", "페이지 읽기"}},
	pagesChangeDoor:  {{}, {"Make, change and delete pages", "페이지 만들기, 편집, 지우기"}},
	"uses.messenger": {{"Read the messenger", "메신저 읽기"}, {"Read and write in the messenger", "메신저 읽고 쓰기"}},
	"uses.drive":     {{"Read files in the drive", "드라이브의 파일 읽기"}, {"Read and change files in the drive", "드라이브의 파일 읽고 편집하기"}},
}

// accessName is an access by that name, false for one its lines tell.
func (manifest Manifest) accessName(door, language string) (string, bool) {
	words, named := accessWords[door]
	service, _, _ := strings.Cut(strings.TrimPrefix(door, "uses."), ".")
	if manifest.Uses.Services[service] == account.AppChanges {
		return words[1].in(language), named
	}
	return words[0].in(language), named
}

// couldSend says that what an app reads in Leafen could go out of the server,
// and where to, by what it is let do as the manifest stands; "" where it reads
// nothing or has no way out. The review says it of what is ticked there
// (web PlatformAppSends.tsx).
func (from askedFrom) couldSend(guests bool) string {
	reads, places := []string{}, []string{}
	for _, each := range from.readsOf() {
		name := each
		if words, known := readsWords[each]; known {
			name = words.in(from.language)
		}
		reads = append(reads, name)
	}
	if other := readsWords[readsApps].in(from.language); !slices.Contains(reads, other) && from.service.told(from.Manifest) {
		reads = append(reads, other)
	}
	add := func(address string) {
		if at, err := url.Parse(address); err == nil && at.Host != "" && !slices.Contains(places, at.Host) {
			places = append(places, at.Host)
		}
	}
	network := from.network()
	for _, entry := range network.Relay {
		add(entry.URL)
	}
	for _, entry := range network.Direct {
		add(entry.URL)
	}
	for _, address := range network.Outside.Under {
		add(address)
	}
	for _, provider := range network.OAuth {
		add(provider.AuthorizeURL)
	}
	for _, socket := range from.socketReach(from.language) {
		add(socket.URL)
	}
	what := strings.Join(reads, ", ")
	elsewhere := guests || network.Mail != nil || len(from.Endpoints) > 0 || from.service.sendsByOthers(from.Manifest, map[string]bool{from.ID: true})
	switch {
	case len(reads) == 0:
		return ""
	case len(from.wideDoors()) > 0:
		return worded{"This app can send what is in %s anywhere outside", "이 앱은 %s 내용을 외부 어디로든 보낼 수 있습니다"}.with(from.language, what)
	case len(places) > 0:
		said := worded{"This app can send what is in %s to: %s", "이 앱은 %s 내용을 이 주소로 보낼 수 있습니다: %s"}.with(from.language, what, strings.Join(places, ", "))
		if elsewhere {
			said += worded{" — and elsewhere outside", " — 그 밖의 외부로도 보낼 수 있습니다"}.in(from.language)
		}
		return said
	case elsewhere:
		return worded{"This app can send what is in %s outside", "이 앱은 %s 내용을 외부로 보낼 수 있습니다"}.with(from.language, what)
	}
	return ""
}

// accessTool is the agent's tool for it.
func accessTool(app string, post func(route string) func(context.Context, json.RawMessage) (*http.Request, error)) agenttools.Tool {
	return agenttools.Tool{Name: Name + "-admin-set-access", Title: "Open or close what an app may reach", RouteAsks: true, Request: post(accessRoute[len(ownPrefix):]),
		Input: json.RawMessage(`{"type":"object","properties":{` + app + `,
			"part":{"type":"string","description":"The part, as the app's doors in platform-admin-list-apps name it: uses.pages (reading pages), uses.pages.change, uses.messenger, uses.drive, network.relay, …"},
			"open":{"type":"boolean","description":"true opens it, false closes it."}},"required":["app","part","open"],"additionalProperties":false}`),
		Description: "Opens or closes one thing an installed app asks to reach, as your person tells you to: reading pages, changing them, the messenger, the drive, an address outside it names. " +
			"An app Leafen's list didn't review that sends outside is installed with each closed. " +
			"A way out that reaches anyone (network.web, mail to anyone, …) only the administrator opens, in Server admin › Apps."}
}
