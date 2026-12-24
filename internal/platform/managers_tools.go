package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/agenttools"
)

// Who manages an app, through an agent: an administrator's passes an app on
// and takes it back, with their yes to that very change as for everything it
// does with the installed apps (manage.go), and the agent of someone an app was
// passed on to does what is theirs with it. Whose it is to do is said where
// the screens' presses are asked it (mayDo).

// managersRoute is where who manages an app changes.
const managersRoute = ownPrefix + "api/admin/managers"

// managesHere says whether a request in the installed apps' management may be
// the person's to make, before which app it names is read: an administrator's,
// and of whoever manages an app what they do with it.
func (service *Service) managesHere(request *http.Request, userID string) bool {
	return service.administers(request.Context(), userID) ||
		request.URL.Path == ownPrefix+"api/admin/audience" && service.managesAny(request.Context(), userID)
}

var managersWords = map[string]worded{
	"hand":      {"Pass on who manages an app", "앱을 관리할 사람 정하기"},
	"take":      {"Manage an app again", "앱의 관리 다시 맡기"},
	"people":    {"Managed by: %s", "관리할 사람: %s"},
	"seesFiles": {"They see all its files, and give it its secrets; the server’s administrators no longer do", "이 사람들이 앱의 모든 파일을 보고 비밀을 넣습니다. 서버 관리자는 이제 하지 못합니다"},
	"takes":     {"The server’s administrators see all its files again", "서버 관리자가 다시 앱의 모든 파일을 봅니다"},
	"told":      {"It is written down, and those who managed it are told", "기록이 남고, 관리하던 사람에게 알립니다"},
}

// managersQuestion words a change of who manages an app, for the administrator
// to say yes to; what its route would refuse is answered with that instead.
func (service *Service) managersQuestion(ctx context.Context, identity account.Identity, body []byte, language string) (account.AppQuestion, error) {
	none, asked := account.AppQuestion{}, managersAsked{}
	if !service.administers(ctx, identity.UserID) {
		return none, account.ErrAppUnasked
	}
	refused := func(err error) (account.AppQuestion, error) {
		if refusal := (managersRefusal{}); errors.As(err, &refusal) {
			return none, wouldRefuse(refusal.status, refusal.code, refusal.message)
		}
		return none, wouldRefuse(http.StatusInternalServerError, "managers_unread", "Who manages the app couldn't be read.")
	}
	if json.Unmarshal(body, &asked) != nil || asked.TakeBack == (len(asked.People) > 0) {
		return refused(errManagersInvalid)
	}
	app, found, err := service.managedNamed(ctx, asked.App)
	switch {
	case err != nil:
		return refused(err)
	case !found:
		return none, wouldRefuse(http.StatusNotFound, "app_not_found", "No such app.")
	}
	_, handed, err := service.managersOf(ctx, app.id)
	if err != nil {
		return refused(err)
	}
	say := func(key string) string { return managersWords[key].in(language) }
	name := " · " + quoted(language, app.view(language, false).Name)
	if asked.TakeBack {
		if !handed {
			return refused(errNotHanded)
		}
		return account.AppQuestion{Does: say("take") + name, Details: []string{say("takes"), say("told")}, Always: true}, nil
	}
	able, err := service.mayManage(ctx, asked.People)
	if err != nil {
		return refused(err)
	}
	names := []string{}
	for _, person := range asked.People {
		who, may := able[person]
		if !may {
			return refused(errManagerUnknown)
		}
		names = append(names, personSaid(chosenView{Name: who.Name, Email: who.Email}))
	}
	return account.AppQuestion{Does: say("hand") + name, Details: []string{fmt.Sprintf(say("people"), strings.Join(names, ", ")), say("seesFiles"), say("told")}, Always: true}, nil
}

// managersTool is the administrator's agent's tool for it.
func managersTool(app string, post func(route string) func(context.Context, json.RawMessage) (*http.Request, error)) agenttools.Tool {
	return agenttools.Tool{Name: Name + "-admin-set-managers", Title: "Choose who manages an app", RouteAsks: true, Request: post("api/admin/managers"),
		Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"people":{"type":"array","items":{"type":"string"},"description":"Who manages it from now on, all of them, by their accounts' ids: two or more, so that one leaving leaves someone. platform-admin-list-people has the ids."},
			"takeBack":{"type":"boolean","description":"Instead of people: true makes it the server's administrators' again."}},"required":["app"],"additionalProperties":false}`),
		Description: "Passes an installed app on to people who manage it in the administrators' place, or takes it back. Whoever manages it alone sees all its files, gives it its secrets and takes its data out; " +
			"the administrators go on installing, updating, pausing and removing it. Who manages each is managers in platform-admin-list-apps, and what was done of it " +
			"GET " + ownPrefix + "api/managed/log?app=app:<slug>."}
}

// managedTools are the agent's tools of someone an app was passed on to.
func (service *Service) managedTools() agenttools.Group {
	app := `"app":{"type":"string","description":"The app, as \"app:<slug>\", its id in platform-manage-list-apps."}`
	return agenttools.Group{Name: Name + "-manage", About: "Manage an app your person was given to manage: who may use it, what it keeps, who manages it with them. Its files are theirs to see in the drive.",
		Offers: func(ctx context.Context, userID string) []agenttools.Offer {
			if !service.managesAny(ctx, userID) {
				return nil
			}
			return []agenttools.Offer{{Name: "Apps you manage", About: "The apps the server's administrators passed on to your person."}}
		},
		Tools: []agenttools.Tool{
			{Name: Name + "-manage-list-apps", Title: "List the apps your person manages", Reads: true,
				Description: "The apps passed on to your person to manage, each with whether they alone can (alone).",
				Request: func(context.Context, json.RawMessage) (*http.Request, error) {
					return http.NewRequest(http.MethodGet, ownPrefix+"api/managed", nil)
				}},
			{Name: Name + "-manage-read-app", Title: "Read how an app your person manages stands", Reads: true,
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `},"required":["app"],"additionalProperties":false}`),
				Description: "Who may use it and who manages it, what it keeps, the addresses it reaches, and which of its secrets and accounts are given (never a value). " +
					"Your person gives those themselves, in the app's management on its own page; an address only the server's administrators change.",
				Request: func(_ context.Context, arguments json.RawMessage) (*http.Request, error) {
					asked := struct {
						App string `json:"app"`
					}{}
					if err := json.Unmarshal(arguments, &asked); err != nil {
						return nil, err
					}
					return http.NewRequest(http.MethodGet, ownPrefix+"api/managed/app?"+url.Values{"app": {asked.App}}.Encode(), nil)
				}},
			{Name: Name + "-manage-set-audience", Title: "Choose who may use an app your person manages", RouteAsks: true,
				Input: json.RawMessage(`{"type":"object","properties":{` + app + `,"everyone":{"type":"boolean","description":"Every account but guests."},
					"guests":{"type":"boolean","description":"With everyone: guests too."},"groups":{"type":"array","items":{"type":"string"},"description":"Or the company groups' ids whose people may."},
					"people":{"type":"array","items":{"type":"string"},"description":"And, or instead, people by their accounts' ids. The ids of people and groups: GET /a/_platform/api/managed/choices?app=app:<slug>&find=<a name>."}},"required":["app"],"additionalProperties":false}`),
				Description: "Opens the app to every account but guests (everyone), guests too, or some people and company groups. Your person says yes to each change.",
				Request: func(_ context.Context, arguments json.RawMessage) (*http.Request, error) {
					request, err := http.NewRequest(http.MethodPost, ownPrefix+"api/admin/audience", strings.NewReader(string(arguments)))
					if err == nil {
						request.Header.Set("Content-Type", "application/json")
					}
					return request, err
				}},
		}}
}
