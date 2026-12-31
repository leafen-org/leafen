package platform

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

// Why a part of an app's manifest doesn't work for its person now. An app
// draws what needs one dimmed and asks Leafen to say why as it is pressed
// (explain in the screen module): the page around the screen says it in a
// window of its own, with what its person can do of it — an administrator
// opens it there, or goes to where it is set, and anyone else asks them —, and
// the app hears only that the window closed. The requests go the way those for
// an app's guests do (guest_asks.go), one waiting for each app and part.

// aboutDoor starts what a request about a part of a manifest is about.
const aboutDoor = "door:"

// doorTitles are the parts people meet, as a notice of a request names one:
// the window has its own words for them in every language.
var doorTitles = map[string]worded{
	"files": {"App files", "앱 파일"}, "units": {"The drive’s departments", "드라이브의 부서"}, "people.byEmail": {"Finding people by email", "이메일로 사람 찾기"}, "plugins": {"Code others wrote", "다른 사람이 만든 코드"}, "jobs": {"Work done later", "나중에 하는 일"},
	"notices": {"Notices", "알림"}, "schedules": {"Work at set times", "정한 시각에 하는 일"}, "network.mail": {"Mail", "메일"}, "network.web": {"Reading the internet", "인터넷 읽기"}, "network.webHttp": {"Reading unprotected addresses", "보호되지 않은 주소 읽기"},
	hooksDoor:         {"Sending to webhooks", "웹훅으로 보내기"},
	emailsDoor:        {"Sending people’s emails out", "사람들의 이메일 보내기"},
	"network.outside": {"Opening external pages", "외부 페이지 열기"}, "network.relay": {"External services", "외부 서비스"}, "network.sockets": {"External services", "외부 서비스"},
	"network.oauth": {"External accounts", "외부 계정"}, "credentials": {"External accounts", "외부 계정"}, "realtime": {"Live rooms", "실시간 방"}, "realtime.keep": {"Kept rooms", "방 보관"},
	"guests": {"People without an account", "계정 없는 사람"}, "guests.byAddress": {"People without an account", "계정 없는 사람"}, "guests.actions": {"People without an account", "계정 없는 사람"},
	"endpoints": {"Endpoints", "엔드포인트"}, "guests.files": {"Files from people without an account", "계정 없는 사람이 올리는 파일"}, "uses.pages": {"Pages", "페이지"}, "uses.messenger": {"Messenger", "메신저"}, "uses.drive": {"Drive", "드라이브"},
}

// doorNames is a part's name by language, as a notice says it: an endpoint's is the app's own for it.
func (app *installed) doorNames(door string) map[string]string {
	if endpoint, declared := app.whole.endpointCalled(door); declared {
		return endpoint.Name
	}
	title, known := doorTitles[door]
	if !known {
		title = worded{"A feature", "기능"}
	}
	return map[string]string{"en": title.en, "ko": title.ko}
}

// What only Leafen's own pages are told of a part that doesn't work, beside the
// names of refusals.go: no one here changes the first, and the second is the
// person's own to change, in the window of what the app does.
const (
	whyByUpload         = "by_upload"
	whyLocationDeclined = "location_declined"
)

// explained is why a part doesn't work, by a name of refusals.go or one above,
// "" where it does, and what its person may do of it: "let" for an administrator who opens
// it there, "give" for one who gives there what it wants, "manage" for one who sets it elsewhere, "ask", "asked" or
// "declined" lately for anyone else (mayAsk), "" where no one can.
type explained struct {
	Part string `json:"part"`
	// Name is what the app calls the part, where it has a name for it: an endpoint.
	Name string `json:"name,omitempty"`
	Why  string `json:"why"`
	May  string `json:"may,omitempty"`
	// At is where in Server admin what it waits for is set, "" for the app's own page (setAt).
	At string `json:"at,omitempty"`
	// Wants are what the administrator hasn't given the app for it (doors_given.go).
	Wants []ungivenView `json:"wants,omitempty"`
	// Managers says the secrets and accounts among them are for whoever the app was passed on to to give.
	Managers bool `json:"managers,omitempty"`
	// Yours are the accounts of theirs a part that works waits for the person to
	// give or connect, which they do in the app: can doesn't count them.
	Yours []string `json:"yours,omitempty"`
	// Elsewhere tells the administrator who gives addresses there that the app
	// connects to others besides them (connectsElsewhere).
	Elsewhere bool `json:"elsewhere,omitempty"`
	// Wide tells the administrator who opens it there that by it what the app
	// knows can go anywhere (wideDoors), as an install's review says of it.
	Wide bool `json:"wide,omitempty"`
	// Sends tells them what it could send then, and where to (sendsOnceOpen).
	Sends string `json:"sends,omitempty"`
	// AsksAgain tells them how many people opening it asks again (asks_again.go).
	AsksAgain int `json:"asksAgain,omitempty"`
}

// explainPart answers a person's page why a part doesn't work: GET
// /a/<slug>/_/explain?part=network.mail.
func (service *Service) explainPart(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	ctx, told := request.Context(), explained{Part: request.URL.Query().Get("part")}
	waits := awaiting{}
	if endpoint, declared := app.whole.endpointCalled(told.Part); declared {
		told.Name = oneLine(nameIn(endpoint.Name, service.language(ctx, identity.UserID)))
	}
	told.Why, waits = service.whyShut(ctx, app, told.Part)
	if told.Why == "" {
		told.Yours = service.personOwes(ctx, app, told.Part, identity.UserID)
	}
	if told.Why == "" && told.Part == deviceKind+deviceLocation && service.locationDeclined(ctx, app, identity.UserID) {
		told.Why = whyLocationDeclined
	}
	// What this Leafen hasn't, or the version doesn't ask for, no one here turns on.
	if slices.Contains([]string{"", reasonNotHere, reasonNotDeclared, whyByUpload, whyLocationDeclined}, told.Why) || !pressed(identity) {
		answer(response, told)
		return
	}
	told.Wants = waits.told(app.manifest, service.language(ctx, identity.UserID))
	administrator := false
	if service.checks.Administrator != nil {
		// dropped read: unread, they are offered to ask the administrators
		administrator, _ = service.checks.Administrator(ctx, identity.UserID)
	}
	// Who manages the app keeps its secrets and its own accounts, where it was passed on (duties).
	keeps, _ := service.mayDo(ctx, app.manifest.ID, identity.UserID, dutySecrets)
	_, handed, _ := service.managersOf(ctx, app.manifest.ID)
	told.Managers = handed && !keeps && waits.kept()
	switch {
	case administrator && service.opensHere(app, told.Part):
		told.May, told.Wide = "let", slices.Contains(app.whole.wideDoors(), told.Part)
		told.Sends = service.sendsOnceOpen(ctx, app, told.Part, service.language(ctx, identity.UserID))
		again := service.countsAgain(ctx)
		if told.AsksAgain = again.byDoor(app, told.Part); again.unread != nil {
			refuse(response, http.StatusInternalServerError, "app_unread", "What people let the app do couldn't be read.")
			return
		}
	case administrator && waits.givenHere():
		told.May, told.Elsewhere = "give", waits.wants(givesAddress) && service.connectsElsewhere(ctx, app)
		for index, each := range told.Wants {
			if endpoint, declared := app.manifest.endpointCalled(endpointKind + each.Key); declared && each.Kind == givesEndpoint {
				told.Wants[index].Short = service.wishedShort(ctx, app, endpoint)
				told.Wants[index].Images, told.Wants[index].Frames = endpoint.Images == imagesAnywhere, endpoint.Frames
			}
		}
	case keeps && !administrator && waits.kept():
		told.May, told.At = "manage", Prefix+app.manifest.Slug+"/"+manageAsked
	case administrator:
		told.May, told.At = "manage", setAt(told.Part, told.Why)
		if told.At == "" && waits.wants(givesService) {
			told.At = servicesAt
		}
	default:
		told.May = service.mayAsk(ctx, app, aboutDoor+told.Part, identity.UserID)
	}
	answer(response, told)
}

// askForDoor asks the administrators for a part of an app's manifest: POST
// /a/<slug>/_/doors/ask {"door": "network.mail"}, a person's own press.
func (service *Service) askForDoor(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	if !pressed(identity) {
		refuse(response, http.StatusForbidden, "sign_in_needed", "Only the person asks for this, on the app's own page.")
		return
	}
	asked := struct {
		Door string `json:"door"`
	}{}
	part, known := door{}, false
	if err := readJSON(request, &asked); err == nil {
		part, known = partCalled(asked.Door)
	}
	if !known || !part.built || !part.has(app.whole) {
		refuse(response, http.StatusNotFound, "door_not_found", "The app asks for no such part.")
		return
	}
	if why, _ := service.whyShut(request.Context(), app, asked.Door); why == "" {
		answer(response, map[string]any{"ok": true, "on": true})
		return
	}
	service.sendAsk(response, request, app, aboutDoor+asked.Door, identity.UserID)
}

// doorsAnswered answers the requests for the parts of an app that want nothing
// more now, whatever gave the last of it: the part opened by the request, in
// Server admin or with a version, an address, a secret, an account, a login or
// the word that people may, or a setting of the server's own (ServerSet). One
// opened while something is still to be given waits on, and is answered once,
// with that: told it is allowed, its people would find it refused as before.
func (service *Service) doorsAnswered(ctx context.Context, app *installed, by string) {
	found, err := texts(service.records().QueryContext(ctx, `SELECT about FROM guest_asks WHERE app_id = ? AND answer = '' AND about LIKE ?`, app.manifest.ID, aboutDoor+"%"))
	if err != nil {
		return // a notice only: they find it open as they come back
	}
	for _, about := range found {
		if why, _ := service.whyShut(ctx, app, strings.TrimPrefix(about, aboutDoor)); why == "" {
			service.answerAsks(ctx, app, about, guestsAskAllowed, by)
		}
	}
}

// ServerSet answers the requests that waited for something of the server's own,
// in every app, as an administrator sets it: a service turned on, the mail
// server, whether apps connect to the outside. The platform's own tick looks as
// well (startSchedules), for what was set while the server was off, or by a way
// that tells nobody.
func (service *Service) ServerSet(ctx context.Context, by string) {
	service.waysMoved.all()
	if !service.works(ctx) {
		return
	}
	waiting, err := texts(service.records().QueryContext(ctx, `SELECT DISTINCT app_id FROM guest_asks WHERE answer = '' AND about LIKE ?`, aboutDoor+"%"))
	if err != nil {
		return // a notice only: the next tick looks again
	}
	for _, appID := range waiting {
		if app := service.appByID(appID); app != nil {
			service.doorsAnswered(ctx, app, by)
		}
	}
}

// whyShut is why a part of an app doesn't work now, by a name of refusals.go, ""
// where all of it does, and what it waits for that the administrator gives the
// app: one that goes on by some of its entries is told of what the others want.
func (service *Service) whyShut(ctx context.Context, app *installed, name string) (string, awaiting) {
	if app == nil {
		return "", awaiting{}
	}
	shut, waits := service.doorOpen(ctx, app, name), awaiting{}
	if part, known := partCalled(name); known && part.built && part.has(app.manifest) {
		waits, _ = service.awaits(ctx, app, part) // dropped read: unread, the part's own no says so
		// What shuts every app's comes first: given an address, it stays shut.
		if part.ready != nil && !waits.wants(givesService) && part.ready(ctx, service, app) != "" {
			waits = awaiting{}
		}
	}
	if no, is := shut.(*hostNo); is && no != nil {
		return no.Reason, waits
	}
	return waits.why(), waits
}

// setAt is the page of Server admin where what a part waits for is set, for one
// that waits for a setting of the server's and not for the app's own page: mail,
// for a mail server, or for a word on all the apps.
func setAt(door, why string) string {
	if why == whyOtherServer {
		return adminPage("")
	}
	if door == "network.mail" && why == reasonNotSet {
		return "/server/email"
	}
	return ""
}

// opensHere says whether a request's notice opens the part itself: it waits
// for the administrator's word alone, and not for what they set elsewhere.
func (service *Service) opensHere(app *installed, door string) bool {
	return app != nil && slices.ContainsFunc(app.shutDoors(), func(each doorView) bool { return each.Door == door })
}
