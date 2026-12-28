package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A service beside the documents may open the pages' files of its kinds —
// the office its Word, Excel, PowerPoint and Hangul editors — as an app
// installed for them does, and start the blank files of those kinds for the
// library's "새 문서" (Service.FileOpeners). It is no app: nobody installs,
// removes or turns it off, and it is there in every build, the one without
// the app platform too. Its openers are offered to the people apps are
// offered to — someone who belongs to a workspace of their own rather than
// as a page's guest (fileOpeningPerson) — after the apps installed for the
// same files, so an app an administrator or a person chose opens them first
// and the service's stays under "이 앱으로 열기". A page opens a service's
// screen in the window an app's file opens in, where the screen reaches the
// file it opened and nothing else: the window answers its few calls itself,
// as the person, for that file alone (web/src/components/apps/
// serviceFileCalls.ts). People and agents list them alike
// (GET /file-openers) and start a document with one ("service" in
// POST /workspaces/{workspaceId}/documents). An opener is called by its
// service's name, as people call the service (service_names.go): what a
// file opens in, the window it opens in and the page's history of what was
// saved through it say one word.

// ServiceFileOpener is a kind of the pages' files a service opens.
type ServiceFileOpener struct {
	// Key names it among the service's openers.
	Key string
	// Slug names the screen it opens in, as a Leafen app's slug names the
	// words its screen is handed (its catalog's appScreens).
	Slug string
	// Home is where the service lists the files it opens, an address under
	// its Prefix: what an address or a sidebar shortcut that named the app
	// whose screen it is (Slug) leads to (serviceHoldingAppScreen). "" is
	// the service's Prefix.
	Home string
	// Types are the endings (".docx") and media types it opens, in lower case.
	Types []string
	// Edit says it saves a file back for someone who may change its page.
	Edit bool
	// Alpha says its editors are still in alpha, which its window says.
	Alpha bool
	// NewFiles are the blank files it starts.
	NewFiles []ServiceNewFile
	// Screen is where the opener's screen is for a person, an address on the
	// server; "" for someone it has none for.
	Screen func(ctx context.Context, userID string) (string, error)
}

// ServiceNewFile is a blank file of a kind a service's opener starts.
type ServiceNewFile struct {
	// Type is its ending (".docx").
	Type string
	// Name is the kind's name by language.
	Name map[string]string
	// Template reads the blank file's bytes for a person, in the language
	// they read Leafen in where the service makes it so.
	Template func(ctx context.Context, userID string) ([]byte, error)
}

func registerServiceFileOpenersRoute(event *core.ServeEvent) {
	event.Router.GET(apiRoot+serviceFileOpenersListPath, listServiceFileOpenersRoute)
}

func listServiceFileOpenersRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	answer := serviceFileOpenersWire{Openers: []serviceFileOpenerWire{}}
	openers, err := serviceFileOpenersFor(event.Request.Context(), event.App, user.Id)
	if err != nil {
		return workspaceDocumentsFailure(event, err)
	}
	for _, opener := range openers {
		screen, err := opener.opener.Screen(event.Request.Context(), user.Id)
		if err != nil {
			return workspaceDocumentsFailure(event, err)
		}
		if screen == "" {
			continue
		}
		made := []serviceNewFileWire{}
		for _, newFile := range opener.opener.NewFiles {
			made = append(made, serviceNewFileWire{Type: newFile.Type, Name: newFile.Name})
		}
		answer.Openers = append(answer.Openers, serviceFileOpenerWire{Service: opener.service, Key: opener.opener.Key, Slug: opener.opener.Slug,
			Name: opener.names, Types: opener.opener.Types, Edit: opener.opener.Edit, NewFiles: made, Screen: screen, Alpha: opener.opener.Alpha})
	}
	return event.JSON(http.StatusOK, answer)
}

// serviceFileOpener is one of a service's openers, with the service's name
// and what people call it by language (serviceNamesByLanguage).
type serviceFileOpener struct {
	service string
	names   map[string]string
	opener  ServiceFileOpener
}

// serviceFileOpenersFor are the openers of the services that answer now,
// for a person they are offered to; none for anyone else.
func serviceFileOpenersFor(ctx context.Context, app core.App, userID string) ([]serviceFileOpener, error) {
	offered, err := fileOpeningPerson(app, userID)
	if err != nil || !offered {
		return nil, err
	}
	found := []serviceFileOpener{}
	for _, service := range servicesOn() {
		if len(service.FileOpeners) == 0 || service.Answers != nil && !service.Answers(ctx) {
			continue
		}
		for _, opener := range service.FileOpeners {
			if !slices.ContainsFunc(found, func(one serviceFileOpener) bool { return one.service == service.Name && one.opener.Key == opener.Key }) {
				found = append(found, serviceFileOpener{service: service.Name, names: serviceNamesByLanguage(service), opener: opener})
			}
		}
	}
	return found, nil
}

// serviceHoldingAppScreen is the home of the file opener whose screen goes by
// an app's slug, while its service answers — the office's, whose editors were
// once the Office Editor and Hangul Documents apps, at "/office/" and
// "/office/hwp" — and "" where none does. An address or a sidebar shortcut
// that named such an app goes there, so what a person kept of the app still
// leads to the files it opened; an app installed under the slug comes first.
func serviceHoldingAppScreen(ctx context.Context, slug string) string {
	if slug == "" {
		return ""
	}
	for _, service := range servicesOn() {
		if len(service.FileOpeners) == 0 || !serviceAnswers(ctx, service) {
			continue
		}
		for _, opener := range service.FileOpeners {
			if opener.Slug != slug {
				continue
			}
			if opener.Home != "" {
				return opener.Home
			}
			return service.Prefix
		}
	}
	return ""
}

// checkServiceFileOpeners refuses an opener whose home is no address of its
// service's.
func checkServiceFileOpeners(service Service) {
	for _, opener := range service.FileOpeners {
		if opener.Home != "" && !strings.HasPrefix(opener.Home, service.Prefix) {
			panic(fmt.Sprintf("leafen: service %q's file opener %q has its home at %q, outside %q", service.Name, opener.Key, opener.Home, service.Prefix))
		}
	}
}

// serviceNewFileFor is the blank file of a type a service's opener starts.
func serviceNewFileFor(ctx context.Context, app core.App, userID, service, key, kind string) (ServiceNewFile, bool, error) {
	openers, err := serviceFileOpenersFor(ctx, app, userID)
	if err != nil {
		return ServiceNewFile{}, false, err
	}
	for _, one := range openers {
		if one.service != service || one.opener.Key != key || !one.opener.Edit {
			continue
		}
		for _, newFile := range one.opener.NewFiles {
			if strings.EqualFold(newFile.Type, kind) && newFile.Template != nil {
				return newFile, true, nil
			}
		}
	}
	return ServiceNewFile{}, false, nil
}

// fileOpeningPerson says whether a person is one the apps that open files
// are offered to: the owner or a member of a workspace other than an app's
// own, in an organization or outside any (appPersonOrdinaryWorkspaces). A
// page's guest alone reads its files in Leafen's preview.
func fileOpeningPerson(app core.App, userID string) (bool, error) {
	if userID == "" {
		return false, nil
	}
	held := false
	// Asked from the person — the workspaces they own, then those they are a
	// member of, each by its index —, never by reading every workspace on the
	// server, which a guest with none would read to the end each time.
	ordinary := `[[workspace]].[[deletion_job_id]] = '' AND NOT EXISTS (SELECT 1 FROM {{leafen_app_workspaces}} [[app_own]]
		WHERE [[app_own]].[[workspace_id]] = [[workspace]].[[id]])`
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[workspace]]
			WHERE ` + workspacePermissionOwnerSQL(app, "[[workspace]]") + ` = {:user} AND ` + ordinary + `)
		OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[membership]]
			CROSS JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[membership]].[[workspace_id]]
			WHERE [[membership]].[[user_id]] = {:user} AND [[membership]].[[role]] = 'member' AND ` + ordinary + `)`).
		Bind(dbx.Params{"user": userID}).Row(&held)
	return held, err
}
