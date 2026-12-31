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

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/approoms"
)

// Who may use an app: every account of the server but its guests, the default,
// them too, or only some — the people chosen, and those of some of the
// company's groups (account.Checks.CompanyGroups). A guest is someone from
// outside who was let into a page or a channel alone (account.Account.Guest):
// an app works with the company's own, so its administrator opens it to them
// knowingly, and one is never among the people chosen. A person an app isn't
// given to sees no card for it nor its blocks in pages, and its page and
// actions refuse them. Whoever asks who may use an app asks here (has).

// audience is who may use an app: the people of Groups and People, or without
// any every account, the server's guests with Guests alone.
type audience struct {
	Groups []string `json:"groups,omitempty"`
	People []string `json:"people,omitempty"`
	// Some says it is kept to some, those of Groups and People: nobody once
	// none of them is left, never everyone.
	Some   bool `json:"some,omitempty"`
	Guests bool `json:"guests,omitempty"`
}

// unreadAudience is what an audience that doesn't read is held as: a group
// there isn't, so nobody has the app, rather than everyone.
const unreadAudience = "unread"

// readAudience reads an audience as platform.db keeps it: "" for every
// account but guests, the list of its groups, {"guests": true}, or for one
// with people chosen {"some": true, "people": […], "groups": […]}, which a
// Leafen from before people were chosen reads as nobody. One that doesn't
// read names nobody who is there, never everyone.
func readAudience(kept string) audience {
	to := audience{}
	switch {
	case kept == "", json.Unmarshal([]byte(kept), &to.Groups) == nil && len(to.Groups) > 0:
		return to
	case json.Unmarshal([]byte(kept), &to) == nil && (to.Some || to.Guests && !to.narrowed()):
		return audience{Groups: to.Groups, People: to.People, Some: to.Some, Guests: to.Guests && !to.Some}
	}
	return audience{Groups: []string{unreadAudience}}
}

// kept is an audience as platform.db keeps it.
func (to audience) kept() string {
	switch {
	case to.Some || len(to.People) > 0:
		raw, _ := json.Marshal(audience{Groups: to.Groups, People: to.People, Some: true})
		return string(raw)
	case len(to.Groups) > 0:
		raw, _ := json.Marshal(to.Groups)
		return string(raw)
	case to.Guests:
		return `{"guests":true}`
	}
	return ""
}

// narrowed says an app is kept to some people, chosen or by their groups.
func (to audience) narrowed() bool {
	return to.Some || len(to.Groups) > 0 || len(to.People) > 0
}

// OpenToCompany counts the apps every account of the server may use but its
// guests.
func (service *Service) OpenToCompany(context.Context) (int, error) {
	count := 0
	for _, app := range service.installedApps() {
		if !app.audience.narrowed() && !app.audience.Guests {
			count++
		}
	}
	return count, nil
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
		return service.takes(ctx, app, userID, ours, func() (bool, error) {
			in, err := groups()
			return err == nil && slices.ContainsFunc(app.audience.Groups, func(group string) bool { return slices.Contains(in, group) }), err
		})
	}
}

// takes says an app is given to a person: ours says they are one of the
// server's own people, no guest, and grouped that they are in a group it is
// given to, each asked only where the app's audience turns on it.
func (service *Service) takes(ctx context.Context, app *installed, userID string, ours, grouped func() (bool, error)) (bool, error) {
	if app.audience.narrowed() {
		chosen, unread := false, error(nil)
		// Whoever an app was passed on to uses it, whoever else it is given to (managers.go).
		if slices.Contains(app.audience.People, userID) || service.managesHanded(ctx, app.manifest.ID, userID) {
			chosen, unread = ours()
		}
		if chosen || len(app.audience.Groups) == 0 {
			return chosen, unread
		}
		by, err := grouped()
		if by {
			return true, nil
		}
		return false, errors.Join(unread, err)
	}
	if app.audience.Guests {
		return true, nil
	}
	return ours()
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
// open in it: what a run of theirs has outside, their places in its rooms, and
// the sessions and places of the guests who came by links they made. Those who
// may still use it stay, with their guests.
func (service *Service) endTakenBack(ctx context.Context, apps ...*installed) {
	for _, app := range apps {
		cutShut(app.manifest.ID)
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
			if grant.App == app.manifest.ID && !grant.Guest() {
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
			if grant.Guest() {
				// "" for one by the app's address, who is there by nobody (keepToLinks).
				person = makers[grant.GuestLink]
			}
			// Someone who came in meanwhile was let in as the app is given now.
			may, asked := used[person]
			return asked && !may
		})
	}
}

// guestLinkMakers are the people who made each link of an app's that hasn't
// run out or been taken back; a guest's links go with their visit.
func (service *Service) guestLinkMakers(ctx context.Context, appID string) (map[string]string, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT id, made_by FROM guest_links WHERE app_id = ? AND made_by NOT LIKE 'guest:%' AND revoked_at = '' AND expires_at > ?`,
		appID, stamp(appNow()))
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
	refuse(response, http.StatusForbidden, "not_given", notGivenSaid)
	return false
}

const notGivenSaid = "This app isn't given to you; ask the server's administrator."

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

// appSlug is the slug an installed app's id names.
func appSlug(id string) (string, bool) {
	return strings.CutPrefix(id, "app:")
}
