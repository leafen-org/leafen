package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A tunnel's address changing: a quick tunnel
// gets a new address each time it starts. When it comes up at an address
// other than the one it had last, the people whose agents came through the
// old one are told, in their inbox, to connect them again; their connections
// show it until they come through the new address. The administrators are
// told what the old address cut off — nothing forwards from it — and how
// people come back (quickAddressChangedActivityPrefix). Remote access no longer
// opens by itself at the first run (2026-10-19): the administrator chooses an
// address when something first needs one (RemoteAddressChoice on the screen).

const agentNoticePagePrefix = "agents:"

// The administrators' notice that a quick tunnel came up at a new address:
// the devices, phones, invitations, page links and outside agents that used
// the old one no longer reach the server.
const quickAddressChangedActivityPrefix = "address-quick-changed:"

// The administrators' notice that the server's address changed and the old
// one no longer reaches it (a hosting platform that let the old name go), and
// the one that the start settings' address no longer reaches it, so links go
// out at an address that leads nowhere (server_address_reaches_here.go).
const (
	addressCutActivityPrefix            = "address-cut:"
	startAddressUnreachedActivityPrefix = "address-start-unreached:"
)

// currentTunnelAddress is the address agents outside reach the server at
// through its tunnel as set: a quick tunnel's latest, a tunnel of the
// administrator's own its address, Tailscale's public name, none when it is
// off.
func currentTunnelAddress(app core.App) string {
	settings, err := loadServerTunnelSettings(app)
	// dropped read: an address only; unread, none is named
	if err != nil {
		return ""
	}
	switch settings.Mode {
	case serverTunnelQuick:
		return settings.QuickAddress
	case serverTunnelToken:
		return settings.Address
	case serverTunnelTailscale:
		if settings.TailscaleAddress != "" {
			return "https://" + settings.TailscaleAddress
		}
	case serverTunnelOwnAddress:
		return settings.Address
	}
	return ""
}

// noteQuickTunnelAddress keeps the address a quick tunnel came up at and,
// when it had another before, tells whoever's agents came through that one.
func noteQuickTunnelAddress(app core.App, address string) {
	var previous string
	err := app.DB().NewQuery(`SELECT [[quick_address]] FROM {{leafen_server_tunnel}} WHERE [[id]] = 'tunnel'`).Row(&previous)
	// dropped read: notes an address only; unread, no change is noted this time
	if errors.Is(err, sql.ErrNoRows) || err != nil || previous == address {
		return
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_server_tunnel}} SET [[quick_address]] = {:address} WHERE [[id]] = 'tunnel'`).
		Bind(dbx.Params{"address": address}).Execute(); err != nil {
		app.Logger().Warn("leafen tunnel address not kept", "error", err)
		return
	}
	if previous != "" {
		// A tab still open at the old one may go on here (socket_earlier_origins.go).
		rememberEarlierQuickAddress(app, previous)
		notifyAgentReconnect(app, previous, address)
		notifyAdministratorsOfAddress(app, quickAddressChangedActivityPrefix, address, "", "/server/users", true)
	}
}

// notifyAdministratorsOfAddress tells each administrator, once for the
// address, a notice of Leafen's own about the server's address: a quick
// tunnel's new one, or a new one the old doesn't reach, with what the old
// cut off and the way back — the new address sent again, a device code from
// Server › Users for someone with no password, agents connected again — in
// its line (systemNoticeLine); or a start address that reaches nothing. A
// change is told each time the server comes to the address (addressTold); how
// an address stands, asked again and again, once for it.
func notifyAdministratorsOfAddress(app core.App, prefix, address, preview, target string, change bool) {
	notifyAdministratorsOfServer(app, prefix, address, address, preview, target, change)
}

// notifyAdministratorsOfServer puts a notice about the server in each
// administrator's inbox, once for what it is about, or, anew, as a new one
// each time (addressTold).
func notifyAdministratorsOfServer(app core.App, prefix, about, title, preview, target string, anew bool) {
	administrators, err := serverAdministrators(app)
	if err != nil {
		app.Logger().Warn("leafen server notice failed", "error", err)
		return
	}
	kind := strings.TrimSuffix(prefix, ":")
	now := time.Now().UnixMilli()
	key, told := prefix+appNoticeID(kind, about), ""
	if anew {
		told = addressTold(now)
	}
	projections := []productNotificationProjection{}
	for _, administrator := range administrators {
		workspaceID, err := personNoticeInbox(app, administrator, "")
		// dropped read: a notice only; unread, that administrator's notice is left out
		if err != nil || workspaceID == "" {
			continue
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID(kind, about, administrator, told), EventID: appNoticeID(kind+"-event", about, told), Anew: anew,
			WorkspaceID: workspaceID, UserID: administrator, ActivityKey: key, Kind: "system", Personal: missedInOwnInbox(workspaceID),
			PageID: agentNoticePagePrefix + kind, Title: title, Preview: preview,
			Target: target, OccurredAt: now,
		})
	}
	if len(projections) == 0 {
		return
	}
	if _, err := upsertProductNotifications(context.Background(), app, projections, now); err != nil {
		app.Logger().Warn("leafen server notice failed", "error", err)
	}
}

// notifyAgentReconnect tells each person with a live connection that came
// through the old address to connect it again at the new one, called when
// the old address doesn't forward (notifyAgentsCutOff): an OAuth one can't
// renew there either.
func notifyAgentReconnect(app core.App, previous, address string) {
	now := time.Now().UnixMilli()
	owners := []struct {
		ID         string `db:"owner_id"`
		Connection string `db:"connection_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[owner_id]], MIN([[id]]) AS [[connection_id]] FROM {{leafen_mcp_connections}}
		WHERE [[reached_via]] = {:previous} AND [[revoked_at]] = 0 AND ([[token_expires_at]] = 0 OR [[token_expires_at]] > {:now})
		GROUP BY [[owner_id]] ORDER BY [[owner_id]]
	`).Bind(dbx.Params{"previous": previous, "now": now}).All(&owners); err != nil {
		app.Logger().Warn("leafen reconnect notice failed", "error", err)
		return
	}
	key, told := "agent-reconnect:"+appNoticeID("agent-reconnect", address), addressTold(now)
	projections := []productNotificationProjection{}
	for _, owner := range owners {
		workspaceID, err := personNoticeInbox(app, owner.ID, "")
		// dropped read: a notice only; unread, that person's notice is left out
		if err != nil || workspaceID == "" {
			continue
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("agent-reconnect", address, owner.ID, told), EventID: appNoticeID("agent-reconnect-event", address, told), Anew: true,
			WorkspaceID: workspaceID, UserID: owner.ID, ActivityKey: key, Kind: "system", Personal: missedInOwnInbox(workspaceID),
			PageID: agentNoticePagePrefix + "reconnect", Title: address,
			Target: agentsTargetIn(workspaceID, owner.Connection), OccurredAt: now,
		})
	}
	if len(projections) == 0 {
		return
	}
	if _, err := upsertProductNotifications(context.Background(), app, projections, now); err != nil {
		app.Logger().Warn("leafen reconnect notice failed", "error", err)
	}
}

// mcpConnectionNeedsReconnect says a connection came through a tunnel
// address the server no longer has.
func mcpConnectionNeedsReconnect(reachedVia, current string) bool {
	return reachedVia != "" && reachedVia != current
}
