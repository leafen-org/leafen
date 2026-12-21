package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/agenttools"
)

// The server's administrator manages the installed apps from the platform's
// page, or through their agent (installing, who may use an app, pausing,
// removing): an agent's key does it only with the
// administrator's yes to that very request, asked each time whatever the
// connection says (account.AppQuestion.Always) — by the tools below, a
// package sent up first as a file and named by its file_upload_id
// (agenttools.Upload), or by the same routes straight, as a program sending a
// package's file does.

// manageRoutes are the routes that change the installed apps.
var manageRoutes = []string{ownPrefix + "api/apps", fromCatalogRoute, ownPrefix + "api/admin/audience", ownPrefix + "api/admin/pause",
	ownPrefix + "api/admin/remove", ownPrefix + "api/admin/empty"}

// manages says a request changes the installed apps.
func manages(request *http.Request) bool {
	if request.Method != http.MethodPost {
		return false
	}
	for _, route := range manageRoutes {
		if request.URL.Path == route {
			return true
		}
	}
	return false
}

// serviceNamesKo are Leafen's services as the Korean screens name them; the
// services give their titles in English.
var serviceNamesKo = map[string]string{"pages": "페이지", "messenger": "메신저", "drive": "드라이브", "office": "오피스"}

// manageWords are what an administrator is asked, by language.
var manageWords = map[string]map[string]string{
	"en": {"install": "Install an app", "update": "Update an app", "audience": "Change who may use an app", "pause": "Pause an app",
		"resume": "Turn an app on again", "remove": "Remove an app", "empty": "Delete a removed app’s data",
		"signed": "Signed by %s", "unsigned": "Not signed: install it only if you trust its maker", "uses": "As each person who allows it: %s",
		"read": "reads %s", "change": "reads and changes %s", "now": "Installed now: %s",
		"everyone": "Every account but guests", "guests": "Every account, guests too", "groups": "People in these groups: %s",
		"stays": "Its data stays until it’s deleted", "gone": "Everything it kept is deleted", "catalog": "From the list %s"},
	"ko": {"install": "앱 설치", "update": "앱 새 버전 설치", "audience": "앱을 쓸 수 있는 사람 바꾸기", "pause": "앱 멈추기",
		"resume": "앱 다시 켜기", "remove": "앱 지우기", "empty": "지운 앱의 데이터 지우기",
		"signed": "서명: %s", "unsigned": "서명 없음 — 만든 이를 믿을 때만 설치하세요", "uses": "허용한 사람의 이름으로: %s",
		"read": "%s 읽기", "change": "%s 읽고 바꾸기", "now": "지금 설치된 버전: %s",
		"everyone": "게스트를 뺀 모든 계정", "guests": "게스트까지 모든 계정", "groups": "이 그룹의 사람만: %s",
		"stays": "데이터는 따로 지울 때까지 남습니다", "gone": "앱이 담아 둔 것을 모두 지웁니다", "catalog": "목록: %s"},
}

// manageQuestion words what a request that changes the installed apps does,
// for the administrator to say yes to. One that isn't theirs isn't asked
// about: its route says why. One of theirs its route would refuse isn't asked
// about either, and is answered with that refusal itself — what is wrong
// with it, not that it needs their yes (wouldRefuse).
func (service *Service) manageQuestion(request *http.Request, language string) (account.AppQuestion, error) {
	identity, ok := account.FromContext(request.Context())
	if !ok || service.checks.Administrator == nil {
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	if admin, err := service.checks.Administrator(request.Context(), identity.UserID); err != nil || !admin {
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	words := manageWords["en"]
	if strings.HasPrefix(language, "ko") {
		words = manageWords["ko"]
	}
	say := func(key string, values ...any) string { return fmt.Sprintf(words[key], values...) }
	if request.URL.Path == fromCatalogRoute {
		asked, ok := readCatalogAsked(request.Body)
		if !ok {
			return account.AppQuestion{}, wouldRefuse(http.StatusBadRequest, "catalog_app_unnamed", `Name the app as {"catalog": "<catalog id>", "app": "<its id>"}.`)
		}
		pack, got, err := service.catalogPackage(request.Context(), asked, true)
		if err != nil {
			return account.AppQuestion{}, wouldRefuse(http.StatusBadRequest, "catalog_package_refused", err.Error())
		}
		if refused := untrusted(request, pack); refused != nil {
			return account.AppQuestion{}, refused
		}
		question := service.installQuestion(request.Context(), pack, language, say)
		question.Details = append(question.Details, say("catalog", got.Catalog))
		return question, nil
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, maxPackageBytes+1))
	if err != nil {
		return account.AppQuestion{}, wouldRefuse(http.StatusBadRequest, "package_unread", "The package didn't arrive whole.")
	}
	if request.URL.Path == ownPrefix+"api/apps" {
		pack, err := readPackage(body)
		if err != nil {
			return account.AppQuestion{}, wouldRefuse(http.StatusBadRequest, "package_invalid", err.Error())
		}
		if refused := untrusted(request, pack); refused != nil {
			return account.AppQuestion{}, refused
		}
		return service.installQuestion(request.Context(), pack, language, say), nil
	}
	asked := struct {
		App      string   `json:"app"`
		Everyone bool     `json:"everyone"`
		Guests   bool     `json:"guests"`
		Groups   []string `json:"groups"`
		Paused   bool     `json:"paused"`
	}{}
	if json.Unmarshal(body, &asked) != nil {
		return account.AppQuestion{}, wouldRefuse(http.StatusBadRequest, "app_invalid", `This takes {"app": "app:<slug>", …}.`)
	}
	slug, _ := appSlug(asked.App)
	name, held := "", false
	if app, found := service.app(slug); found {
		name, held = app.manifest.NameIn(language), true
	} else if removed, found, err := service.removedApp(request.Context(), slug); err == nil && found {
		name = nameIn(removed.Name, language)
	}
	if name == "" {
		return account.AppQuestion{}, wouldRefuse(http.StatusNotFound, "app_not_found", "No such app.")
	}
	question := account.AppQuestion{Always: true}
	switch {
	case strings.HasSuffix(request.URL.Path, "/audience") && held:
		question.Does = say("audience") + " · " + name
		switch {
		case len(asked.Groups) > 0:
			named := []string{}
			known, err := service.companyGroups(request.Context())
			if err != nil {
				return account.AppQuestion{}, wouldRefuse(http.StatusInternalServerError, "audience_failed", "The company's groups couldn't be read.")
			}
			for _, group := range known {
				for _, id := range asked.Groups {
					if group.ID == id {
						named = append(named, group.Name)
					}
				}
			}
			question.Details = []string{say("groups", strings.Join(named, ", "))}
		case asked.Guests:
			question.Details = []string{say("guests")}
		default:
			question.Details = []string{say("everyone")}
		}
	case strings.HasSuffix(request.URL.Path, "/pause") && held:
		question.Does = say(map[bool]string{true: "pause", false: "resume"}[asked.Paused]) + " · " + name
	case strings.HasSuffix(request.URL.Path, "/remove") && held:
		question.Does, question.Details = say("remove")+" · "+name, []string{say("stays")}
		if app, found := service.app(slug); found {
			if goes := app.manifest.endsSaid(language); goes != "" {
				question.Details = append(question.Details, goes)
			}
		}
	case strings.HasSuffix(request.URL.Path, "/empty") && !held:
		question.Does, question.Details, question.Final = say("empty")+" · "+name, []string{say("gone")}, true
	case strings.HasSuffix(request.URL.Path, "/empty"):
		return account.AppQuestion{}, wouldRefuse(http.StatusNotFound, "app_not_found", "No data of a removed app is kept under this name.")
	case slices.ContainsFunc([]string{"/audience", "/pause", "/remove"}, func(end string) bool { return strings.HasSuffix(request.URL.Path, end) }):
		return account.AppQuestion{}, wouldRefuse(http.StatusNotFound, "app_not_found", "No such installed app.")
	default:
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	return question, nil
}

// manageTools are the administrator's agent's tools for the installed apps,
// on leafen_operations' map while the person is the server's administrator.
func (service *Service) manageTools() agenttools.Group {
	post := func(route string) func(context.Context, json.RawMessage) (*http.Request, error) {
		return func(_ context.Context, arguments json.RawMessage) (*http.Request, error) {
			request, err := http.NewRequest(http.MethodPost, ownPrefix+route, bytes.NewReader(arguments))
			if err == nil {
				request.Header.Set("Content-Type", "application/json")
			}
			return request, err
		}
	}
	app := `"app":{"type":"string","description":"The app, as \"app:<slug>\", its id in platform-admin-list-apps."}`
	return agenttools.Group{Name: Name + "-admin", About: "Manage the server's installed apps as its administrator: read what one did, install one, choose who may use it, pause it, remove it. " +
		"Each change waits for the administrator's yes.",
		Offers: service.manageOffers,
		Tools: []agenttools.Tool{
			{Name: Name + "-admin-list-apps", Title: "List the server's installed apps", Reads: true,
				Description: "The installed apps with who may use each, what they use as their people, whether they run (paused, revoked), and the data of apps removed.",
				Request: func(context.Context, json.RawMessage) (*http.Request, error) {
					return http.NewRequest(http.MethodGet, ownPrefix+"api/admin", nil)
				}},
			{Name: Name + "-admin-list-calls", Title: "Read what an app did", Reads: true,
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"before":{"type":"integer","description":"The next of the window before, to read on."}},
					"additionalProperties":false}`),
				Description: "The calls installed apps made to the server's services, the latest first: when, as whom, what was asked and the status it was answered " +
					"(0: no answer came). Of one app, or of all without app; next, while it's there, reads on with before.",
				Request: func(_ context.Context, arguments json.RawMessage) (*http.Request, error) {
					asked := struct {
						App    string `json:"app"`
						Before int64  `json:"before"`
					}{}
					if err := json.Unmarshal(arguments, &asked); err != nil {
						return nil, err
					}
					query := url.Values{}
					if asked.App != "" {
						query.Set("app", asked.App)
					}
					if asked.Before != 0 {
						query.Set("before", strconv.FormatInt(asked.Before, 10))
					}
					return http.NewRequest(http.MethodGet, ownPrefix+"api/admin/calls?"+query.Encode(), nil)
				}},
			{Name: Name + "-admin-install-app", Title: "Install an app", RouteAsks: true,
				Input: json.RawMessage(`{"type":"object","properties":{"package":{"type":"string","description":"The package's file_upload_id: its zip sent up first."},
					"trust_unsigned":{"type":"boolean","description":"Install a package that isn't signed: only one whose maker the administrator trusts."}},
					"required":["package"],"additionalProperties":false}`),
				Description: "Installs an app's package, or a new version of an installed one. Send its zip up first, not in this call: " +
					"notion-create-file-upload gives an upload_url, curl -F 'file=@<the zip>' '<upload_url>' sends it, and its file_upload_id is package. " +
					"How to build an app and its package: this server's guide at /a/_platform/guide, the SDK's files at /a/_platform/sdk/.",
				Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
					asked := struct {
						Package string `json:"package"`
						Trust   bool   `json:"trust_unsigned"`
					}{}
					if err := json.Unmarshal(arguments, &asked); err != nil {
						return nil, err
					}
					pack, err := agenttools.UploadIn(ctx, asked.Package)
					if err != nil {
						return nil, err
					}
					route := ownPrefix + "api/apps"
					if asked.Trust {
						route += "?trust=unsigned"
					}
					request, err := http.NewRequest(http.MethodPost, route, bytes.NewReader(pack.Content))
					if err == nil {
						request.Header.Set("Content-Type", "application/zip")
					}
					return request, err
				}},
			{Name: Name + "-admin-set-audience", Title: "Choose who may use an app", RouteAsks: true, Request: post("api/admin/audience"),
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"everyone":{"type":"boolean","description":"Every account but guests."},
					"guests":{"type":"boolean","description":"With everyone: guests too."},"groups":{"type":"array","items":{"type":"string"},"description":"Or the company groups' ids whose people may."}},
					"required":["app"],"additionalProperties":false}`),
				Description: "Opens an installed app to every account but guests (everyone), guests too (everyone and guests), or the people of company groups."},
			{Name: Name + "-admin-pause-app", Title: "Pause an app or turn it on again", RouteAsks: true, Request: post("api/admin/pause"),
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"paused":{"type":"boolean","description":"true pauses it, false turns it on again."}},
					"required":["app","paused"],"additionalProperties":false}`),
				Description: "A paused app runs nothing, and its people see it's paused; its data and who may use it stay."},
			{Name: Name + "-admin-remove-app", Title: "Remove an app", RouteAsks: true, Request: post("api/admin/remove"),
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `},"required":["app"],"additionalProperties":false}`),
				Description: "Removes an installed app for everyone, with what people allowed it, its outside logins, secrets, webhooks, set times and guest links; its data stays until it's deleted, and installing it again goes on with it. " +
					"To take it off your person's own start screen alone, PATCH /account/start-screen with hide."},
			{Name: Name + "-admin-delete-app-data", Title: "Delete a removed app's data", RouteAsks: true, Request: post("api/admin/empty"),
				Input:       json.RawMessage(`{"type":"object","properties":{` + app + `},"required":["app"],"additionalProperties":false}`),
				Description: "Deletes for good what a removed app kept."},
		}}
}

// manageOffers shows the administrator's tools to the server's administrator alone.
func (service *Service) manageOffers(ctx context.Context, userID string) []agenttools.Offer {
	if service.checks.Administrator == nil {
		return nil
	}
	if admin, err := service.checks.Administrator(ctx, userID); err != nil || !admin {
		return nil
	}
	return []agenttools.Offer{{Name: "Apps", About: "The server's installed apps."}}
}

// installQuestion words installing a package, or a new version of an
// installed app.
func (service *Service) installQuestion(ctx context.Context, pack Package, language string, say func(string, ...any) string) account.AppQuestion {
	does, details := "install", []string{}
	if installed, held := service.app(pack.Manifest.Slug); held {
		does = "update"
		details = append(details, say("now", installed.manifest.Version))
	}
	if pack.SignedBy != "" {
		maker := pack.SignedBy[:12] + "…"
		if pack.Manifest.Developer != nil {
			maker = pack.Manifest.Developer.Name + " (" + maker + ")"
		}
		details = append(details, say("signed", maker))
	} else {
		details = append(details, say("unsigned"))
	}
	if uses := service.usesOf(ctx, pack.Manifest, language); len(uses) > 0 {
		each := []string{}
		for _, use := range uses {
			title := use.Title
			if named := serviceNamesKo[use.Service]; named != "" && strings.HasPrefix(language, "ko") {
				title = named
			}
			each = append(each, say(string(use.May), title))
		}
		details = append(details, say("uses", strings.Join(each, ", ")))
	}
	return account.AppQuestion{Does: say(does) + " · " + pack.Manifest.NameIn(language) + " " + pack.Manifest.Version,
		Details: details, Always: true}
}

// wouldRefuse is the refusal a request's route would answer, said in its
// place: the agent hears what is wrong with what it sent.
func wouldRefuse(status int, code, message string) error {
	return account.AppRefusal{Status: status, Body: refusalBody(code, message)}
}

// unsignedRefusal is the refusal of a package not signed whose maker the
// administrator didn't say they trust, in the words of both ways one is
// installed: an agent's tool (platform-admin-install-app) takes
// trust_unsigned, a request to the route ?trust=unsigned — an agent that
// heard only the route's word sent it to the tool, which doesn't take it.
const unsignedRefusal = "The package isn't signed: install it only if you trust its maker, with trust_unsigned: true (over HTTP, ?trust=unsigned)."

// untrusted is the route's refusal of a package not signed that the
// administrator didn't say they trust, nil for one it takes.
func untrusted(request *http.Request, pack Package) error {
	if pack.SignedBy == "" && request.URL.Query().Get("trust") != "unsigned" {
		return wouldRefuse(http.StatusConflict, "unsigned_needs_trust", unsignedRefusal)
	}
	return nil
}
