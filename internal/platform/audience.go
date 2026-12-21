package platform

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/approoms"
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
	has := service.has(ctx, userID)
	return func(app *installed) bool {
		may, err := has(app)
		return err == nil && may
	}
}

// has is usable, telling a read that failed apart from an app that isn't
// theirs.
func (service *Service) has(ctx context.Context, userID string) func(app *installed) (bool, error) {
	ours := sync.OnceValues(func() (bool, error) {
		if service.checks.Accounts == nil {
			return false, nil
		}
		found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
		return err == nil && len(found) == 1 && !found[0].Guest, err
	})
	groups := sync.OnceValues(func() ([]string, error) {
		if service.checks.InCompanyGroups == nil {
			return nil, nil
		}
		return service.checks.InCompanyGroups(ctx, userID)
	})
	return func(app *installed) (bool, error) {
		if len(app.audience.Groups) > 0 {
			in, err := groups()
			return err == nil && slices.ContainsFunc(app.audience.Groups, func(group string) bool { return slices.Contains(in, group) }), err
		}
		if app.audience.Guests {
			return true, nil
		}
		return ours()
	}
}

// mayStay says whether a person may use an app and act at all now (MayAct), for
// what stands by them while they make no request of their own: a place in a
// room, a link they made for guests. An error is a read that failed.
func (service *Service) mayStay(ctx context.Context, app *installed, userID string) (bool, error) {
	if service.checks.MayAct != nil {
		if may, err := service.checks.MayAct(ctx, userID); err != nil || !may {
			return false, err
		}
	}
	return service.has(ctx, userID)(app)
}

// endTakenBack ends what the people each app was taken back from still have
// open in it: their places in its rooms, and the sessions and places of the
// guests who came by links they made. Those who may still use it stay, with
// their guests.
func (service *Service) endTakenBack(ctx context.Context, apps ...*installed) {
	for _, app := range apps {
		if app.manifest.Realtime == nil {
			continue
		}
		makers, err := service.guestLinkMakers(ctx, app.manifest.ID)
		if err != nil {
			continue // each is asked again as they come in (serveRoom), and the next look tries again
		}
		// Who the app's guests and people are there by, asked ahead of ending any.
		used := map[string]bool{}
		for _, maker := range makers {
			used[maker] = false
		}
		for _, grant := range service.rooms.Grants() {
			if grant.App == app.manifest.ID && grant.GuestLink == "" {
				used[grant.Sender.Person] = false
			}
		}
		for person := range used {
			may, err := service.mayStay(ctx, app, person)
			if err != nil {
				delete(used, person) // theirs stays as it is, till the next look
				continue
			}
			used[person] = may
		}
		for _, maker := range slices.Compact(slices.Sorted(maps.Values(makers))) {
			if may, asked := used[maker]; asked && !may {
				// dropped write: a session left is refused while its link's maker may not use the app (guestLinkStands)
				_ = service.endGuestSessions(ctx, app.manifest.ID, maker)
			}
		}
		service.rooms.Close(func(grant approoms.Grant) bool {
			if grant.App != app.manifest.ID {
				return false
			}
			person := grant.Sender.Person
			if grant.GuestLink != "" {
				person = makers[grant.GuestLink]
			}
			// Someone who came in meanwhile was let in as the app is given now.
			may, asked := used[person]
			return asked && !may
		})
	}
}

// guestLinkMakers are who made each link of an app's that hasn't run out or
// been taken back.
func (service *Service) guestLinkMakers(ctx context.Context, appID string) (map[string]string, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT id, made_by FROM guest_links WHERE app_id = ? AND revoked_at = '' AND expires_at > ?`,
		appID, stamp(time.Now()))
	if err != nil {
		return nil, err
	}
	makers := map[string]string{}
	for rows.Next() {
		link, maker := "", ""
		if err := rows.Scan(&link, &maker); err != nil {
			rows.Close()
			return nil, err
		}
		makers[link] = maker
	}
	return makers, errors.Join(rows.Err(), rows.Close())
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
	slug, ok := appSlug(asked.App)
	if _, held := service.app(slug); !ok || !held {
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
	app, err := service.change(slug, func(now *installed) (*installed, error) {
		if now == nil {
			return nil, errAppGone
		}
		if _, err := service.db.ExecContext(request.Context(), `UPDATE apps SET audience = ? WHERE slug = ?`, to.kept(), slug); err != nil {
			return nil, err
		}
		next := *now
		next.audience = to
		return &next, nil
	})
	if errors.Is(err, errAppGone) {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	if err != nil {
		refuse(response, http.StatusInternalServerError, "audience_failed", "Who may use the app wasn't kept.")
		return
	}
	// Its rooms let go of those it isn't given to any more, and its places
	// keep to who may use it now, behind the answer (tables.go).
	service.endTakenBack(request.Context(), app)
	opening := service.openings.Now()
	opening.Go("an app's places' members", func() { guarded("an app's places' members", func() { service.keepMembers(opening, app) }) })
	answer(response, map[string]any{"ok": true, "groups": groups, "guests": to.Guests})
}

// appSlug is the slug an installed app's id names.
func appSlug(id string) (string, bool) {
	return strings.CutPrefix(id, "app:")
}
