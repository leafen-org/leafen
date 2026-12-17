package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/account"
)

// Who may use an app, as Google's admin console installs a Marketplace app:
// every account of the server but its guests, the default, them too, or the
// people of some of the company's groups (account.Checks.CompanyGroups). A
// guest is someone from outside who was let into a page or a channel alone
// (account.Account.Guest): an app works with the company's own, so its
// administrator opens it to them knowingly. A person an app isn't given to
// sees no card for it nor its blocks in pages, and its page and actions
// refuse them.

// audience is who may use an app: the people of Groups, or without any every
// account, the server's guests with Guests alone.
type audience struct {
	Groups []string `json:"groups,omitempty"`
	Guests bool     `json:"guests,omitempty"`
}

// unreadAudience is what an audience that doesn't read is held as: a group
// there isn't, so nobody has the app, rather than everyone.
const unreadAudience = "unread"

// readAudience reads an audience as platform.db keeps it: "" for every
// account but guests, the list of its groups, or {"guests": true}. One that
// doesn't read names nobody who is there, never everyone.
func readAudience(kept string) audience {
	to := audience{}
	switch {
	case kept == "", json.Unmarshal([]byte(kept), &to.Groups) == nil && len(to.Groups) > 0:
		return to
	case json.Unmarshal([]byte(kept), &to) == nil && to.Guests && len(to.Groups) == 0:
		return to
	}
	return audience{Groups: []string{unreadAudience}}
}

// kept is an audience as platform.db keeps it.
func (to audience) kept() string {
	switch {
	case len(to.Groups) > 0:
		raw, _ := json.Marshal(to.Groups)
		return string(raw)
	case to.Guests:
		return `{"guests":true}`
	}
	return ""
}

// mayUse says whether a person may use an app.
func (service *Service) mayUse(ctx context.Context, app *installed, userID string) bool {
	return service.usable(ctx, userID)(app)
}

// usable says of each app whether a person may use it, what it needs to know
// of them read once, and only where an app's audience asks it. What can't be
// read opens nothing.
func (service *Service) usable(ctx context.Context, userID string) func(app *installed) bool {
	ours := sync.OnceValue(func() bool {
		if service.checks.Accounts == nil {
			return false
		}
		found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
		return err == nil && len(found) == 1 && !found[0].Guest
	})
	groups := sync.OnceValue(func() []string {
		if service.checks.InCompanyGroups == nil {
			return nil
		}
		in, err := service.checks.InCompanyGroups(ctx, userID)
		if err != nil {
			return nil
		}
		return in
	})
	return func(app *installed) bool {
		if len(app.audience.Groups) > 0 {
			return slices.ContainsFunc(app.audience.Groups, func(group string) bool { return slices.Contains(groups(), group) })
		}
		return app.audience.Guests || ours()
	}
}

// given is mayUse for a request, answering the refusal itself.
func (service *Service) given(response http.ResponseWriter, request *http.Request, app *installed, identity account.Identity) bool {
	if service.mayUse(request.Context(), app, identity.UserID) {
		return true
	}
	refuse(response, http.StatusForbidden, "not_given", "This app isn't given to you; ask the server's administrator.")
	return false
}

// companyGroups are the company's groups.
func (service *Service) companyGroups(ctx context.Context) ([]account.CompanyGroup, error) {
	if service.checks.CompanyGroups == nil {
		return []account.CompanyGroup{}, nil
	}
	groups, err := service.checks.CompanyGroups(ctx)
	if groups == nil {
		groups = []account.CompanyGroup{}
	}
	return groups, err
}

// adminAudience sets who may use an installed app: every account, its guests
// left out unless it says them too, or the people of the groups named — at
// least one, so that naming none never opens the app to everyone.
func (service *Service) adminAudience(response http.ResponseWriter, request *http.Request) {
	if _, ok := service.administratorThemself(response, request); !ok {
		return
	}
	asked := struct {
		App      string   `json:"app"`
		Everyone bool     `json:"everyone"`
		Guests   bool     `json:"guests"`
		Groups   []string `json:"groups"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Everyone == (len(asked.Groups) > 0) || asked.Guests && !asked.Everyone {
		refuse(response, http.StatusBadRequest, "audience_invalid",
			`Who may use an app takes {"app": "app:<slug>", "everyone": true}, with "guests": true for the server's guests too, or {"app": "app:<slug>", "groups": ["…"]}.`)
		return
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	known, err := service.companyGroups(request.Context())
	if err != nil {
		refuse(response, http.StatusInternalServerError, "audience_failed", "The company's groups couldn't be read.")
		return
	}
	groups := []string{}
	for _, group := range slices.Compact(slices.Sorted(slices.Values(asked.Groups))) {
		if !slices.ContainsFunc(known, func(each account.CompanyGroup) bool { return each.ID == group }) {
			refuse(response, http.StatusBadRequest, "group_unknown", "No company group "+group+".")
			return
		}
		groups = append(groups, group)
	}
	to := audience{Groups: groups, Guests: asked.Guests}
	if _, err := service.db.ExecContext(request.Context(), `UPDATE apps SET audience = ? WHERE slug = ?`, to.kept(), slug); err != nil {
		refuse(response, http.StatusInternalServerError, "audience_failed", "Who may use the app wasn't kept.")
		return
	}
	changed := *app
	changed.audience = to
	service.mu.Lock()
	service.apps[slug] = &changed
	service.mu.Unlock()
	// Its places keep to who may use it now, behind the answer (tables.go).
	opening := service.openings.Now()
	opening.Go("an app's places' members", func() { guarded("an app's places' members", func() { service.keepMembers(opening, &changed) }) })
	answer(response, map[string]any{"ok": true, "groups": groups, "guests": to.Guests})
}

// appSlug is the slug an installed app's id names.
func appSlug(id string) (string, bool) {
	return strings.CutPrefix(id, "app:")
}
