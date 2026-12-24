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
	"files": {"App files", "앱 파일"}, "units": {"The drive’s departments", "드라이브의 부서"}, "plugins": {"Code others wrote", "다른 사람이 만든 코드"}, "jobs": {"Work done later", "나중에 하는 일"},
	"notices": {"Notices", "알림"}, "schedules": {"Work at set times", "정한 시각에 하는 일"}, "network.mail": {"Mail", "메일"}, "network.web": {"Reading the internet", "인터넷 읽기"},
	"network.outside": {"Opening outside pages", "외부 페이지 열기"}, "network.relay": {"Outside services", "외부 서비스"}, "network.sockets": {"Outside services", "외부 서비스"},
	"network.oauth": {"Outside accounts", "외부 계정"}, "credentials": {"Outside accounts", "외부 계정"}, "realtime": {"Live rooms", "실시간 방"}, "realtime.keep": {"Kept rooms", "방 보관"},
	"guests": {"People with no account", "계정 없는 사람"}, "guests.byAddress": {"People with no account", "계정 없는 사람"}, "guests.actions": {"People with no account", "계정 없는 사람"},
	"guests.files": {"Files from people with no account", "계정 없는 사람이 올리는 파일"}, "uses.pages": {"Pages", "페이지"}, "uses.messenger": {"Messenger", "메신저"}, "uses.drive": {"Drive", "드라이브"},
}

// doorNames is a part's name by language, as a notice says it.
func doorNames(door string) map[string]string {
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
// it there, "manage" for one who sets it elsewhere, "ask", "asked" or
// "declined" lately for anyone else (mayAsk), "" where no one can.
type explained struct {
	Part string `json:"part"`
	Why  string `json:"why"`
	May  string `json:"may,omitempty"`
	// At is where in Server admin what it waits for is set, "" for the app's own page (setAt).
	At string `json:"at,omitempty"`
	// Wide tells the administrator who opens it there that by it what the app
	// knows can go anywhere (wideDoors), as an install's review says of it.
	Wide bool `json:"wide,omitempty"`
}

// explainPart answers a person's page why a part doesn't work: GET
// /a/<slug>/_/explain?part=network.mail.
func (service *Service) explainPart(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	ctx, told := request.Context(), explained{Part: request.URL.Query().Get("part")}
	told.Why = service.whyShut(ctx, app, told.Part)
	if told.Why == "" && told.Part == deviceKind+deviceLocation && service.locationDeclined(ctx, app, identity.UserID) {
		told.Why = whyLocationDeclined
	}
	// What this Leafen hasn't, or the version doesn't ask for, no one here turns on.
	if slices.Contains([]string{"", reasonNotHere, reasonNotDeclared, whyByUpload, whyLocationDeclined}, told.Why) || !pressed(identity) {
		answer(response, told)
		return
	}
	administrator := false
	if service.checks.Administrator != nil {
		// dropped read: unread, they are offered to ask the administrators
		administrator, _ = service.checks.Administrator(ctx, identity.UserID)
	}
	switch {
	case administrator && service.opensHere(app, told.Part):
		told.May, told.Wide = "let", slices.Contains(app.whole.wideDoors(), told.Part)
	case administrator:
		told.May, told.At = "manage", setAt(told.Part, told.Why)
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
		part, known = doorNamed(asked.Door)
	}
	if !known || !part.built || !part.has(app.whole) {
		refuse(response, http.StatusNotFound, "door_not_found", "The app asks for no such part.")
		return
	}
	if service.doorOpen(request.Context(), app, asked.Door) == nil {
		answer(response, map[string]any{"ok": true, "on": true})
		return
	}
	service.sendAsk(response, request, app, aboutDoor+asked.Door, identity.UserID)
}

// doorsAnswered answers the requests for the parts of an app that work now,
// however they were opened: by the request, in Server admin, with a version, or
// as the server's own switch let every app out again (outside_closed.go).
func (service *Service) doorsAnswered(ctx context.Context, app *installed, by string) {
	found, err := texts(service.records().QueryContext(ctx, `SELECT about FROM guest_asks WHERE app_id = ? AND answer = '' AND about LIKE ?`, app.manifest.ID, aboutDoor+"%"))
	if err != nil {
		return // a notice only: they find it open as they come back
	}
	for _, about := range found {
		if service.doorOpen(ctx, app, strings.TrimPrefix(about, aboutDoor)) == nil {
			service.answerAsks(ctx, app, about, guestsAskAllowed, by)
		}
	}
}

// whyShut is why a part of an app doesn't work now, by a name of refusals.go, "" where it does.
func (service *Service) whyShut(ctx context.Context, app *installed, door string) string {
	if app == nil {
		return ""
	}
	if no, is := service.doorOpen(ctx, app, door).(*hostNo); is && no != nil {
		return no.Reason
	}
	return ""
}

// setAt is the page of Server admin where what a part waits for is set, for one
// that waits for a setting of the server's and not for the app's own page: mail,
// for a mail server.
func setAt(door, why string) string {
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
