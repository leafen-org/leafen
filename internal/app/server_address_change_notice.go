package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// When the server's address changes, everyone on it is told in their inbox
// (2026-10-20): the new address and, of what keeps the old one, what they use
// — their bookmarks always; notifications, turned on again at the new
// address; passkeys, made for the old address; app passwords — an app's or a
// service's —, which sync apps keep the address beside; and, for
// administrators, the apps' webhooks
// written at outside services. A browser signed in there carries its sign-in
// over by itself while the old address forwards (address_handoff.go).

const (
	addressFixBookmarks     = "bookmarks"
	addressFixNotifications = "notifications"
	addressFixPasskeys      = "passkeys"
	addressFixSync          = "sync"
	addressFixWebhooks      = "webhooks"
	// addressFixCut leads the list when the old address no longer reaches
	// the server: logins there don't carry over.
	addressFixCut = "cut"
)

// Each change of the address is told as a new notice (addressTold): an
// address the server had before and goes back to keeps one notice, and that
// one taken over as it was left would stay read, with no mail and no push.

// addressTold marks when a change of the address was told, for the IDs of its
// notices: the notice under the address's key gives its place to this one
// (productNotificationProjection.Anew).
func addressTold(now int64) string { return strconv.FormatInt(now, 10) }

// tellAddressChange tells, behind the change and stopped with the server
// (server_background.go), whoever the change of address concerns: the
// agents that came through the old one when it doesn't forward, every
// active person, and the administrators about their sign-in providers.
func tellAddressChange(app core.App, previous, address string) {
	background := serverBackgroundOf(app)
	background.behind("agent reconnect notice", func() { notifyAgentsCutOff(app, previous, address) })
	background.behind("address change notice", func() {
		// A hosting platform may let the old name go at once: then nobody
		// carries a login over from it, and the administrators are told what
		// it cut off (server_address_reaches_here.go).
		reaches, known := addressReachesThisServer(app, previous, true)
		cut := known && !reaches
		notifyAddressChanged(app, previous, address, cut)
		if cut {
			notifyAdministratorsOfAddress(app, addressCutActivityPrefix, address, "", "/server/users", true)
		}
	})
	background.behind("login redirect URIs", func() { keepAuthProviderReturnsBefore(app, previous, address) })
}

// notifyAddressChanged tells each active person the server's new address and
// what of theirs keeps the old one.
func notifyAddressChanged(app core.App, previous, address string, cut bool) {
	people := []struct {
		ID            string `db:"id"`
		Notifications bool   `db:"notifications"`
		Passkeys      bool   `db:"passkeys"`
		Sync          bool   `db:"sync"`
		Webhooks      bool   `db:"webhooks"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[user]].[[id]],
			EXISTS (SELECT 1 FROM {{leafen_web_push_subscriptions}} [[push]] WHERE [[push]].[[user_id]] = [[user]].[[id]]) AS [[notifications]],
			EXISTS (SELECT 1 FROM {{leafen_passkeys}} [[passkey]] WHERE [[passkey]].[[user_id]] = [[user]].[[id]] AND [[passkey]].[[rp_id]] = {:previousHost}) AS [[passkeys]],
			(EXISTS (SELECT 1 FROM {{leafen_app_passwords}} [[password]] WHERE [[password]].[[user_id]] = [[user]].[[id]])
				OR EXISTS (SELECT 1 FROM {{leafen_service_app_passwords}} [[servicePassword]] WHERE [[servicePassword]].[[user_id]] = [[user]].[[id]])) AS [[sync]],
			EXISTS (SELECT 1 FROM {{leafen_administrators}} [[administrator]] WHERE [[administrator]].[[user_id]] = [[user]].[[id]])
				AND ({:serviceWebhooks} OR EXISTS (SELECT 1 FROM {{leafen_app_hook_secrets}})) AS [[webhooks]]
		FROM {{users}} [[user]]
		JOIN {{leafen_administrator_account_states}} [[account]] ON [[account]].[[user_id]] = [[user]].[[id]] AND [[account]].[[status]] = 'active'
		ORDER BY [[user]].[[id]]
	`).Bind(dbx.Params{"previousHost": hostOf(previous), "serviceWebhooks": servicesHaveWebhooks(app)}).All(&people); err != nil {
		app.Logger().Warn("leafen address change notice failed", "error", err)
		return
	}
	now := time.Now().UnixMilli()
	key, told := "address-changed:"+appNoticeID("address-changed", address), addressTold(now)
	projections := []productNotificationProjection{}
	for _, person := range people {
		workspaceID, err := personNoticeInbox(app, person.ID, "")
		// dropped read: a notice only; unread, that person's notice is left out
		if err != nil || workspaceID == "" {
			continue
		}
		fixes := []string{addressFixBookmarks}
		if cut {
			fixes = append([]string{addressFixCut}, fixes...)
		}
		for _, fix := range []struct {
			uses bool
			name string
		}{{person.Notifications, addressFixNotifications}, {person.Passkeys, addressFixPasskeys}, {person.Sync, addressFixSync}, {person.Webhooks, addressFixWebhooks}} {
			if fix.uses {
				fixes = append(fixes, fix.name)
			}
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("address-changed", address, person.ID, told), EventID: appNoticeID("address-changed-event", address, told), Anew: true,
			WorkspaceID: workspaceID, UserID: person.ID, ActivityKey: key, Kind: "system", Personal: missedInOwnInbox(workspaceID),
			PageID: agentNoticePagePrefix + "address", Title: address, Preview: strings.Join(fixes, ","),
			Target: "/settings?section=account", OccurredAt: now,
		})
	}
	if len(projections) == 0 {
		return
	}
	if _, err := upsertProductNotifications(context.Background(), app, projections, now); err != nil {
		app.Logger().Warn("leafen address change notice failed", "error", err)
	}
}
