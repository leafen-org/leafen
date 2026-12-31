package platform

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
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
	ownPrefix + "api/admin/remove", ownPrefix + "api/admin/empty", ownPrefix + "api/admin/link", managersRoute, accessRoute}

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
		"earlier": "Install an earlier version of an app", "again": "Install an app again",
		"signed": "Signed by %s", "unsigned": "Not signed: install it only if you trust its maker", "now": "Installed now: %s",
		"unreviewed": "Not reviewed: it isn’t from Leafen’s list of apps", "byItsWord": "Says it’s by %s",
		"stays": "Its data stays until it’s deleted", "gone": "Everything it kept is deleted", "catalog": "From the list %s",
		"newer": "Not its newest: version %s needs Leafen %s or later, which this server isn’t",
		"link":  "Let an app use another app", "unlink": "Cut an app off from another app", "opens": "Let an app do this", "shuts": "Keep an app from this", "runs": "Uses %s: %s",
		"guestsOff":  "Its invite links stay off: you allow them yourself, in Server admin → Apps",
		"guestsOn":   "Its invite links stay on, though this version isn’t reviewed by Leafen or does more than play in its own rooms: you turn them off in Server admin → Apps",
		"addressOff": "Its own address stays shut to people without an account: you open it yourself, in Server admin → Apps",
		"who":        "Who can use it — %s",
		"give":       "You give it these yourself once it is installed, in Server admin → Apps: %s",
		"peopleGive": "People can give it these once it is installed: %s. You turn this off, or delete all they gave, in Server admin → Apps",
		"peopleWait": "People can’t give it these until you let them, in Server admin → Apps: %s",
		"drive":      "The drive is turned on too, for everyone on the server", "driveOff": "The drive is off by the server’s settings, so the app can’t use files"},
	"ko": {"install": "앱 설치", "update": "앱 새 버전 설치", "audience": "앱을 쓸 수 있는 사람 바꾸기", "pause": "앱 멈추기",
		"resume": "앱 다시 켜기", "remove": "앱 지우기", "empty": "지운 앱의 데이터 지우기",
		"earlier": "앱 이전 버전 설치", "again": "앱 다시 설치",
		"signed": "서명: %s", "unsigned": "서명 없음 — 만든 이를 믿을 때만 설치하세요", "now": "지금 설치된 버전: %s",
		"unreviewed": "검수 안 됨 — 리펜의 앱 목록에서 온 앱이 아님", "byItsWord": "제작자가 적은 이름: %s",
		"stays": "데이터는 따로 지울 때까지 남습니다", "gone": "앱이 담아 둔 것을 모두 지웁니다", "catalog": "목록: %s",
		"newer": "가장 새 버전은 아님 — 새 버전 %s: 리펜 %s 이상 필요해 이 서버에는 설치할 수 없음",
		"link":  "다른 앱을 쓰게 허용", "unlink": "다른 앱과의 연결 끊기", "opens": "앱에 허용", "shuts": "앱에서 끄기", "runs": "%s 앱을 씀: %s",
		"guestsOff":  "초대 링크는 꺼 둔 채 설치함 — 서버 관리 → 앱에서 직접 허용합니다",
		"guestsOn":   "지금 허용해 둔 초대 링크는 그대로 남음 — 이 버전은 리펜이 검수하지 않았거나 자기 방에서 노는 것보다 많은 일을 합니다. 끄려면 서버 관리 → 앱에서 끕니다",
		"addressOff": "앱 주소로는 계정 없는 사람을 받지 않는 채 설치함 — 서버 관리 → 앱에서 직접 허용합니다",
		"who":        "쓸 사람 — %s",
		"give":       "설치한 뒤 서버 관리 → 앱에서 직접 적을 것: %s",
		"peopleGive": "설치하면 사람들이 이 앱에 줄 수 있는 자기 계정 정보: %s — 서버 관리 → 앱에서 끄거나 모두 폐기합니다",
		"peopleWait": "서버 관리 → 앱에서 허용할 때까지 사람들이 이 앱에 줄 수 없는 계정 정보: %s",
		"drive":      "드라이브도 함께 켜집니다 — 이 서버를 쓰는 모두에게", "driveOff": "드라이브가 서버 설정으로 꺼져 있어 이 앱이 파일을 쓰지 못합니다"},
}

// manageQuestion words what a request that changes the installed apps does,
// for the administrator to say yes to. One that isn't theirs isn't asked
// about: its route says why. One of theirs its route would refuse isn't asked
// about either, and is answered with that refusal itself — what is wrong
// with it, not that it needs their yes (wouldRefuse).
func (service *Service) manageQuestion(request *http.Request, language string) (account.AppQuestion, error) {
	identity, ok := account.FromContext(request.Context())
	if !ok || !service.managesHere(request, identity.UserID) {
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
		pack, got, err := service.catalogPackage(request.Context(), asked, readToReview)
		if err != nil {
			return account.AppQuestion{}, *packageRefused("catalog_package_refused", err)
		}
		if refused := service.refusedFirst(request.Context(), pack); refused != nil {
			return account.AppQuestion{}, *refused
		}
		if refused := untrusted(request, pack); refused != nil {
			return account.AppQuestion{}, refused
		}
		question, err := service.installQuestion(request, pack, asked.source(got), language, say)
		if err != nil {
			return account.AppQuestion{}, err
		}
		question.Details = append(question.Details, say("catalog", got.Catalog))
		if got.NewerVersion != "" {
			question.Details = append(question.Details, say("newer", got.NewerVersion, got.NewerNeeds))
		}
		return question, nil
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, MaxPackageBytes+1))
	if err != nil {
		return account.AppQuestion{}, wouldRefuse(http.StatusBadRequest, "package_unread", "The package didn't arrive whole.")
	}
	if request.URL.Path == managersRoute {
		return service.managersQuestion(request.Context(), identity, body, language)
	}
	if request.URL.Path == accessRoute {
		request.Body = io.NopCloser(bytes.NewReader(body))
		return service.accessQuestion(request, identity, language, say)
	}
	if request.URL.Path == ownPrefix+"api/apps" {
		pack, err := service.readForHere(body)
		if err != nil {
			return account.AppQuestion{}, *packageRefused("package_invalid", err)
		}
		if refused := service.refusedFirst(request.Context(), pack); refused != nil {
			return account.AppQuestion{}, *refused
		}
		if refused := untrusted(request, pack); refused != nil {
			return account.AppQuestion{}, refused
		}
		return service.installQuestion(request, pack, source{Kind: sourceFile}, language, say)
	}
	asked := struct {
		App string `json:"app"`
		audienceAsked
		Paused bool   `json:"paused"`
		To     string `json:"to"`
		Action string `json:"action"`
		On     *bool  `json:"on"`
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
	name = quoted(language, name)
	question := account.AppQuestion{Always: true}
	switch {
	case strings.HasSuffix(request.URL.Path, "/audience") && held:
		app, _ := service.app(slug)
		if may, err := service.mayDo(request.Context(), app.manifest.ID, identity.UserID, dutyAudience); err != nil || !may {
			return account.AppQuestion{}, account.ErrAppUnasked
		}
		to, err := service.audienceSaid(request.Context(), asked.audienceAsked, app.audience)
		if err == nil {
			err = service.audienceFound(request.Context(), identity.UserID, to, app.audience)
		}
		if refusal := (audienceRefusal{}); errors.As(err, &refusal) {
			return account.AppQuestion{}, wouldRefuse(refusal.status, refusal.code, refusal.message)
		}
		who, err := service.audienceInWords(request.Context(), to, language)
		if err != nil {
			return account.AppQuestion{}, wouldRefuse(http.StatusInternalServerError, "audience_failed", "Who may use the app couldn't be read.")
		}
		question.Does, question.Details = say("audience")+" · "+name, who
	case strings.HasSuffix(request.URL.Path, "/pause") && held:
		question.Does = say(map[bool]string{true: "pause", false: "resume"}[asked.Paused]) + " · " + name
	case strings.HasSuffix(request.URL.Path, "/link") && held:
		app, _ := service.app(slug)
		if len(app.manifest.Uses.Apps[asked.To]) == 0 || asked.Action != "" && !app.manifest.Uses.runs(asked.To, asked.Action) || asked.On == nil {
			return account.AppQuestion{}, wouldRefuse(http.StatusNotFound, "link_not_found", "The app runs no such action of that app's.")
		}
		question.Does = say(map[bool]string{true: "link", false: "unlink"}[*asked.On]) + " · " + name
		actions := app.manifest.Uses.Apps[asked.To]
		if asked.Action != "" {
			actions = []string{asked.Action}
		}
		named := []string{}
		for _, action := range actions {
			_, opened, _ := service.linkState(asked.To, action, link{}, false)
			named = append(named, linkSaid(opened, action, language))
		}
		question.Details = []string{say("runs", quoted(language, nameIn(service.otherNames(asked.To), language)), strings.Join(named, ", "))}
		if err := service.linkAsksAgain(request, app, asked.To, *asked.On, language, &question.Details); err != nil {
			return account.AppQuestion{}, err
		}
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
	case slices.ContainsFunc([]string{"/audience", "/pause", "/remove", "/link"}, func(end string) bool { return strings.HasSuffix(request.URL.Path, end) }):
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
				Input: json.RawMessage(`{"type":"object","properties":{"app":{"type":"string","description":"An app on Leafen's list by its id, com.example.notes: installed, or brought to the newest version the list has for this server's Leafen."},
					"catalog":{"type":"string","description":"With app: another list the server trusts, by its id in GET /admin/apps/catalogs."},
					"package":{"type":"string","description":"Or a package's file_upload_id: its zip sent up first."},
					"only_me":{"type":"boolean","description":"As an app is first installed: keep it to your person alone, who opens it to others later (platform-admin-set-audience). Left out, every account but guests can use it. An update leaves who may use it as it is."},
					"people_credentials":{"type":"boolean","description":"For an app that asks people for accounts of theirs (credentials), as it first asks: false keeps them from giving any until the administrator lets them, in Server admin › Apps. Left out, they can from the install on."},
					"open":{"type":"array","items":{"type":"string"},"description":"For an app Leafen's list didn't review that sends outside, which is installed with each access closed: those your person told you to open, by the part's name — uses.pages (reading pages), uses.pages.change, uses.messenger, uses.drive, network.relay, …. The question names each. Left out, they stay closed, and platform-admin-set-access opens them later."},
					"trust_unsigned":{"type":"boolean","description":"Install a package that isn't signed: only one whose maker the administrator trusts."}},
					"additionalProperties":false}`),
				Description: "Installs an app, or a new version of an installed one, and asks the administrator first, each time. " +
					"An app that uses the drive turns it on too, for everyone, where it is off. From Leafen's list, name it with app; POST /admin/apps/updates/check reads the list again and says which installed apps have a newer version. " +
					"A package of your own, name with package. Send its zip up first, not in this call: " +
					"notion-create-file-upload gives an upload_url, curl -F 'file=@<the zip>' '<upload_url>' sends it, and its file_upload_id is package. " +
					"How to build an app and its package: this server's guide at /a/_platform/guide, the SDK's files at /a/_platform/sdk/.",
				Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
					asked := struct {
						App     string   `json:"app"`
						Catalog string   `json:"catalog"`
						Package string   `json:"package"`
						OnlyMe  bool     `json:"only_me"`
						Gives   *bool    `json:"people_credentials"`
						Trust   bool     `json:"trust_unsigned"`
						Open    []string `json:"open"`
					}{}
					if err := json.Unmarshal(arguments, &asked); err != nil {
						return nil, err
					}
					if (asked.App == "") == (asked.Package == "") {
						return nil, errors.New("name one of the two: app, an app on Leafen's list by its id, or package, a zip's file_upload_id")
					}
					if asked.App != "" {
						// One installed goes by its id here too, as platform-admin-list-apps names it.
						if slug, named := appSlug(asked.App); named {
							if installed, held := service.app(slug); held {
								asked.App = installed.manifest.ID
							}
						}
						return listedInstall(catalogAsked{Catalog: cmp.Or(asked.Catalog, officialCatalog), App: asked.App}, installSaid(asked.Trust, asked.OnlyMe, asked.Gives, asked.Open))
					}
					pack, err := agenttools.UploadIn(ctx, asked.Package)
					if err != nil {
						return nil, err
					}
					request, err := pack.Request(ctx, http.MethodPost, ownPrefix+"api/apps"+installSaid(asked.Trust, asked.OnlyMe, asked.Gives, asked.Open))
					if err == nil {
						request.Header.Set("Content-Type", "application/zip")
					}
					return request, err
				}},
			{Name: Name + "-admin-set-audience", Title: "Choose who may use an app", RouteAsks: true, Request: post("api/admin/audience"),
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"everyone":{"type":"boolean","description":"Every account but guests."},
					"guests":{"type":"boolean","description":"With everyone: guests too."},"groups":{"type":"array","items":{"type":"string"},"description":"Or the company groups' ids whose people may."},
					"people":{"type":"array","items":{"type":"string"},"description":"Or, with or without groups, the people who may, by their accounts' ids; your person's own id alone keeps the app to them. platform-admin-list-people has the ids."}},
					"required":["app"],"additionalProperties":false}`),
				Description: "Opens an installed app to every account but guests (everyone), guests too (everyone and guests), or only some: people by name, the people of company groups, or both. It takes the place of who could use it before."},
			{Name: Name + "-admin-list-people", Title: "Find who an app may be given to", Reads: true,
				Input:       json.RawMessage(`{"type":"object","properties":{"find":{"type":"string","description":"The start of a word of a name, or of an address; left out, the first hundred."}},"additionalProperties":false}`),
				Description: "The server's accounts an app may be given to by name, with their ids, up to a hundred; guests aren't among them. The company's groups are in platform-admin-list-apps.",
				Request: func(_ context.Context, arguments json.RawMessage) (*http.Request, error) {
					asked := struct {
						Find string `json:"find"`
					}{}
					if err := json.Unmarshal(arguments, &asked); err != nil {
						return nil, err
					}
					return http.NewRequest(http.MethodGet, ownPrefix+"api/admin/people?"+url.Values{"find": {asked.Find}}.Encode(), nil)
				}},
			managersTool(app, post),
			accessTool(app, post),
			{Name: Name + "-admin-pause-app", Title: "Pause an app or turn it on again", RouteAsks: true, Request: post("api/admin/pause"),
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"paused":{"type":"boolean","description":"true pauses it, false turns it on again."}},
					"required":["app","paused"],"additionalProperties":false}`),
				Description: "A paused app runs nothing, and its people see it's paused; its data and who may use it stay."},
			{Name: Name + "-admin-link-apps", Title: "Let an app use another app, or cut it off", RouteAsks: true, Request: post("api/admin/link"),
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"to":{"type":"string","description":"The other app's id, callee.id in the app's links in platform-admin-list-apps."},
					"action":{"type":"string","description":"One action of the other app's; left out, every one the app runs there."},
					"on":{"type":"boolean","description":"true lets it, false cuts it."}},"required":["app","to","on"],"additionalProperties":false}`),
				Description: "Lets an installed app run what another installed app opens to other apps, or cuts it off at once: a call after that is refused. What can't be undone only the administrator turns on, in the app's install review."},
			{Name: Name + "-admin-remove-app", Title: "Remove an app", RouteAsks: true, Request: post("api/admin/remove"),
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `},"required":["app"],"additionalProperties":false}`),
				Description: "Removes an installed app for everyone, with what people allowed it, its outside logins, secrets, webhooks, set times and guest links; its data stays until it's deleted, and installing it again goes on with it. " +
					"To take it off your person's own start screen alone, PATCH /account/start-screen with hide."},
			{Name: Name + "-admin-delete-app-data", Title: "Delete a removed app's data", RouteAsks: true, Request: post("api/admin/empty"),
				Input:       json.RawMessage(`{"type":"object","properties":{` + app + `},"required":["app"],"additionalProperties":false}`),
				Description: "Deletes for good what a removed app kept."},
		}}
}

// installSaid is what an agent's tool says of an install beside its package, as the route reads it.
func installSaid(trustUnsigned, onlyMe bool, peopleGive *bool, open []string) string {
	said := url.Values{}
	if trustUnsigned {
		said.Set("trust", "unsigned")
	}
	if onlyMe {
		said.Set("who", "me")
	}
	if peopleGive != nil {
		said.Set(peopleGiveSaid, onOff(*peopleGive))
	}
	for _, door := range open {
		said.Add("let", door)
	}
	if len(said) == 0 {
		return ""
	}
	return "?" + said.Encode()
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

// installQuestion words installing a package, or another version of an
// installed app: whose it is, then what it asks, line for line as the review's
// window has it (asked.go).
func (service *Service) installQuestion(request *http.Request, pack Package, from source, language string, say func(string, ...any) string) (account.AppQuestion, error) {
	ctx, does, details := request.Context(), "install", []string{}
	installed, held := service.app(pack.Manifest.Slug)
	if held {
		does = map[string]string{"downgrade": "earlier", "reinstall": "again", "unchanged": "again"}[service.changeOf(installed, pack)]
		if does == "" {
			does = "update"
		}
		details = append(details, say("now", installed.manifest.Version))
	}
	if pack.SignedBy != "" {
		maker := pack.SignedBy[:12] + "…"
		if from.Reviewed && pack.Manifest.Developer != nil {
			maker = quoted(language, pack.Manifest.Developer.Name) + " (" + maker + ")"
		}
		details = append(details, say("signed", maker))
	} else {
		details = append(details, say("unsigned"))
	}
	if !from.Reviewed {
		details = append(details, say("unreviewed"))
		// A signature proves its key alone: who made it is the package's own word.
		if pack.Manifest.Developer != nil {
			details = append(details, say("byItsWord", quoted(language, pack.Manifest.Developer.Name)))
		}
	}
	asks, _ := account.FromContext(ctx)
	answers, refusal := installAnswered(request.URL.Query(), asks, pack)
	if refusal != nil {
		return account.AppQuestion{}, *refusal
	}
	details = append(details, service.askedSaid(ctx, pack, from, language, answers)...)
	if give := service.newToGive(service.askedOf(ctx, pack.Manifest, language, nil)); len(give) > 0 {
		details = append(details, listedIn(say("give", "%s"), allQuoted(language, namesGiven(give)))...)
	}
	// Whether people may give it accounts of theirs, as the install says it or as the review's box opens (people_give.go).
	gives, refused := service.peopleGiveAnswered(ctx, request.URL.Query(), pack.Manifest)
	if refused != nil {
		return account.AppQuestion{}, *refused
	}
	if box := service.peopleGiveOf(ctx, pack.Manifest); box != nil {
		names, says := []string{}, map[bool]string{true: "peopleGive", false: "peopleWait"}
		for _, each := range pack.Manifest.given() {
			names = append(names, nameIn(each.Name, language))
		}
		details = append(details, listedIn(say(says[gives == nil && box.Ticked || gives != nil && *gives], "%s"), allQuoted(language, names))...)
	}
	// The drive an app needs comes on with it (drive_comes.go).
	switch service.driveFor(pack.Manifest) {
	case account.ServiceTurnsOn:
		details = append(details, say("drive"))
	case account.ServiceSetOff:
		details = append(details, say("driveOff"))
	}
	// The review asks of its guests by a box only the administrator ticks: a key's install leaves them as they are (guestsAnswered).
	if line := service.guestsLineOf(ctx, pack, from, "en"); line != nil {
		first := !held || opensFirst(pack.Manifest, installed)
		switch {
		case !line.On:
			details = append(details, say("guestsOff"))
		case line.Yes == guestsSaidAddress && first:
			details = append(details, say("addressOff"))
		default:
			details = append(details, say("guestsOn"))
		}
	}
	if err := service.installAsksAgain(request, pack, from, language, &details); err != nil {
		return account.AppQuestion{}, err
	}
	// Who may use one installed already stays as it is: asked for, it is refused here as its route would.
	identity, _ := account.FromContext(ctx)
	who, refusal := service.firstAudience(ctx, request.URL.Query(), identity, pack)
	if refusal != nil {
		return account.AppQuestion{}, *refusal
	}
	if !held {
		if who == nil {
			// dropped read: unread, the install itself says what is wrong
			left, _, _ := service.removedApp(ctx, pack.Manifest.Slug)
			who = &left.audience
		}
		named, err := service.audienceInWords(ctx, *who, language)
		if err != nil {
			return account.AppQuestion{}, wouldRefuse(http.StatusInternalServerError, "audience_failed", "Who may use the app couldn't be read.")
		}
		for _, line := range named {
			details = append(details, say("who", line))
		}
	}
	return account.AppQuestion{Does: say(does) + " · " + quoted(language, pack.Manifest.NameIn(language)) + " " + oneLine(pack.Manifest.Version),
		Details: details, Always: true}, nil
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
// administrator didn't say they trust, or of a key's word on what only they
// answer in its review (installAnswered), nil for one it takes.
func untrusted(request *http.Request, pack Package) error {
	identity, _ := account.FromContext(request.Context())
	if _, refusal := installAnswered(request.URL.Query(), identity, pack); refusal != nil {
		return *refusal
	}
	if pack.SignedBy == "" && request.URL.Query().Get("trust") != "unsigned" {
		return wouldRefuse(http.StatusConflict, "unsigned_needs_trust", unsignedRefusal)
	}
	return nil
}
