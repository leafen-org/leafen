package platform

import (
	"context"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/account"
)

// What is told of an app's management, in Leafen's own inbox: to whoever
// manages the app, or did, and to the server's administrators where an app is
// left with no one, or given back to them. The log has the same line for as
// long as the app's data is kept (managers_log.go): a notice that couldn't be
// put loses nothing.

// manageTold are the notices of what is done with an app that was passed on.
var manageTold = map[string]string{
	didVersion: account.AppManageVersion, didLink: account.AppManageLinks, didUnlink: account.AppManageLinks, didAudience: account.AppManageAudience,
	didRemove: account.AppManageRemoved, didEmpty: account.AppManageEmptied, didRestore: account.AppManageRestored, didRoom: account.AppManageRoom,
	didAddress: account.AppManageAddress,
}

// manageAsked opens the window of an app's management over its page (shared-web appManage.ts).
const manageAsked = "?manage"

// tellManagers tells people of an app's management, but for who did it. line
// is the log's, which names the notice: none is put twice.
func (service *Service) tellManagers(ctx context.Context, app managedApp, kind string, line int64, by string, people []string, about managedNote) {
	people = slices.DeleteFunc(slices.Clone(people), func(person string) bool { return person == by })
	if service.checks.TellPeople == nil || kind == "" || len(people) == 0 {
		return
	}
	// The window is over the app's own page, which shows someone who managed it before the log alone, and whoever
	// manages one that was removed what it kept, to export it: an app whose data is gone too has none, but for a bundle of it still to be downloaded.
	target := Prefix + app.slug + "/"
	switch {
	case app.here == nil && kind != account.AppManageRemoved && service.takeouts.untaken(app.id, "") == nil:
		target = "/"
	default:
		target += manageAsked
	}
	notice := account.AppNotice{Kind: kind, Key: actorID(app.id) + ":" + strconv.FormatInt(line, 10), Actor: by, Names: app.names, Target: target}
	if kind == account.AppManageLinks {
		notice.Other = about.App
	}
	if about.Dropped {
		notice.Count = 1
	}
	// dropped write: the app's log says the same
	_ = service.checks.TellPeople(ctx, people, notice)
}

// tellManagersChanged tells each of those a change of who manages an app is
// about: who manages it from now on, who doesn't any more, and the rest that it changed.
func (service *Service) tellManagersChanged(ctx context.Context, app managedApp, line int64, by string, was, is []string) {
	kinds := map[string][]string{}
	for _, person := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(was, is)))) {
		kind := account.AppManagePeople
		switch {
		case !slices.Contains(was, person):
			kind = account.AppManageGiven
		case !slices.Contains(is, person):
			kind = account.AppManageEnded
		}
		kinds[kind] = append(kinds[kind], person)
	}
	for kind, people := range kinds {
		service.tellManagers(ctx, app, kind, line, by, people, managedNote{})
	}
}

// tellAdministrators tells the server's administrators of an app's management.
func (service *Service) tellAdministrators(ctx context.Context, app managedApp, kind string, line int64, by string) {
	if service.checks.TellAdministrators == nil {
		return
	}
	// dropped write: the app's line in Server admin says who manages it
	_ = service.checks.TellAdministrators(ctx, account.AppNotice{Kind: kind, Key: actorID(app.id) + ":" + strconv.FormatInt(line, 10), Actor: by,
		Names: app.names, Target: adminPage(app.slug)})
}
