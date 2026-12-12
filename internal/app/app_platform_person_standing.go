//go:build !leafen_noapps

package app

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who can use an installed app, said where it is decided: an install gives
// it to no one, so its answer says how to choose who (every answer that
// shows an install — installing, choosing who, the administrator's list),
// and a person who can't open an app hears why — the apps list and the
// app's own page alike: an organization's apps are for the owners and
// members of its workspaces, so a guest is told that rather than that an
// administrator hasn't given them the app, which no administrator could.

const (
	appUnavailableGuest      = "guest"
	appUnavailableNotGranted = "notGranted"
)

// appPersonOnlyGuest says whether the person owns or is a member of no
// workspace in any of the server's tenancies but has pages shared with them
// as a guest.
func appPersonOnlyGuest(app core.App, userID string, tenancies []appTenancyWire) (bool, error) {
	for _, tenancy := range tenancies {
		workspaces, err := appPersonOrdinaryWorkspaces(app, userID, tenancy.Key)
		if err != nil || len(workspaces) > 0 {
			return false, err
		}
	}
	guest, err := loadBootstrapGuestWorkspaceWindow(app, userID, "", "", 1)
	return len(guest) > 0, err
}

// appCatalogUnavailable gives the reason the person can't open each app of
// the apps list, by its ID: a guest can open none of them; anyone else can't
// open an app installed and running here that isn't given to them. An
// administrator, who chooses who may use them, gets no reason.
func appCatalogUnavailable(app core.App, userID string, manager bool) (func(appID string, usable bool, stopped string) string, error) {
	none := func(string, bool, string) string { return "" }
	if manager {
		return none, nil
	}
	tenancies, err := appTenancies(app)
	if err != nil {
		return nil, err
	}
	if guest, err := appPersonOnlyGuest(app, userID, tenancies); err != nil {
		return nil, err
	} else if guest {
		return func(string, bool, string) string { return appUnavailableGuest }, nil
	}
	running, err := loadAppInstalls(app, "[[removed_at]] = 0 AND [[status]] = 'active'", dbx.Params{})
	if err != nil {
		return nil, err
	}
	installed := map[string]bool{}
	for _, install := range running {
		installed[install.AppID] = true
	}
	return func(appID string, usable bool, stopped string) string {
		if usable || stopped != "" || !installed[appID] {
			return ""
		}
		return appUnavailableNotGranted
	}, nil
}

// showAppInstallNotes adds to an install's answer what its data couldn't
// finish and, while no one may use it, how to choose who. An app open by
// default is open to every organization's people until one turns it off.
func showAppInstallNotes(app core.App, install storedAppInstall, wire *appInstallWire) {
	showAppDataFailures(app, install, wire)
	if install.RemovedAt != 0 || install.OpenByDefault {
		return
	}
	for _, grant := range wire.Grants {
		if grant.Everyone || len(grant.UserIDs) > 0 || len(grant.GroupIDs) > 0 {
			return
		}
	}
	tenancies, err := appTenancies(app)
	if err != nil { // dropped read: words only; unread, the keys go unnamed
		tenancies = nil
	}
	wire.Next = appInstallNobodyNext(install.ID, tenancies)
}

// appInstallNobodyNext is what an install that no one may use says to do.
func appInstallNobodyNext(installID string, tenancies []appTenancyWire) string {
	keys := "an organization's key from GET /admin/apps' tenancies"
	if len(tenancies) > 0 {
		keys = appTenancyKeysSaid(tenancies)
	}
	return strings.Join([]string{
		"No one can use this app yet: it was installed before a new install opened to every organization at first.",
		fmt.Sprintf(`An organization's owner or IT admin turns it on with PUT /organizations/{organizationId}/apps/%s/grant and {"everyone": true};`, installID),
		fmt.Sprintf(`the server's administrator may PUT /admin/apps/installs/%s/grants with {"grants": [{"tenancyKey": "<key>", "everyone": true, "userIds": []}]}, <key> being %s.`, installID, keys),
		"An organization's apps are for the owners and members of its workspaces: its guests use none.",
	}, " ")
}

// appAvailabilityForGuest gives a guest, in place of a reason that sends
// them to an administrator — not installed, not given to them — the one
// that holds: guests use no app here.
func appAvailabilityForGuest(app core.App, userID string, answer appAvailabilityWire) (appAvailabilityWire, error) {
	if answer.CanManage {
		return answer, nil
	}
	tenancies, err := appTenancies(app)
	if err != nil {
		return answer, err
	}
	if guest, err := appPersonOnlyGuest(app, userID, tenancies); err != nil {
		return answer, err
	} else if guest {
		answer.State, answer.CanAdd = appUnavailableGuest, false
	}
	return answer, nil
}
