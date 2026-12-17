package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An API token connection's token ending, as Notion's token rotation guide
// says (read 2026-12-09), and its "자동 교체" (Rotate automatically):
//
//   - Its owners — those on its owners list who are still the workspace's
//     members, or else the workspace's owners — are told 7 days and 1 day
//     before its token ends, in their inbox and so by mail as their settings
//     say, each only in the second half of the token's life (a 7-day token
//     hears only the day before); a token that never ends hears nothing, and
//     one a newer token replaced isn't the current one, so isn't told of.
//   - With "자동 교체" on, 7 days before its token ends a new one is made,
//     living as its "새 토큰 만료일" says, and the same people are told; the
//     token it had works until its own end, so they copy the new one from the
//     connection's page into their app before then. It takes a lifetime of
//     30 days or more — 7 days or none turns it off —, and none while the
//     connection has a signing key, which rotates by token exchange: a key
//     added after it was turned on stops it, and the token's end is told of
//     instead. Turned on for a token that never ends or ends within a week,
//     that token takes the lifetime from then too, so it can rotate.
//
// Migration 933 keeps "자동 교체" and the end each warning was last sent for.

const (
	internalConnectionRotateBefore = 7 * 24 * time.Hour
	internalConnectionWarnDay      = 24 * time.Hour
	internalConnectionNoticeBatch  = 100
	internalConnectionNoticePage   = agentNoticePagePrefix + "connection-token"
)

// internalConnectionRotatingLifetimes are the lifetimes "자동 교체" takes.
var internalConnectionRotatingLifetimes = map[string]bool{"30d": true, "90d": true, "180d": true, "1y": true}

var (
	internalConnectionEndsTitle = mcpWords{"API 토큰이 곧 만료됨: %s", "An API token expires soon: %s"}
	internalConnectionEndsLine  = mcpWords{
		"%s에 만료됩니다. 연결 페이지에서 토큰을 새로고침하고 새 토큰을 앱에 넣으세요.",
		"It expires on %s. Refresh the token on the connection’s page and give your app the new one.",
	}
	internalConnectionRotatedTitle = mcpWords{"새 API 토큰을 만들었음: %s", "A new API token was made: %s"}
	internalConnectionRotatedLine  = mcpWords{
		"지금까지 쓰던 토큰은 %s에 만료됩니다. 그 전에 연결 페이지에서 새 토큰을 복사해 앱에 넣으세요.",
		"The token in use until now expires on %s. Before then, copy the new token from the connection’s page into your app.",
	}
)

// internalConnectionRotationAnswer is a connection's "자동 교체", and when its
// token rotates while it is on and no signing key stops it.
type internalConnectionRotationAnswer struct {
	AutoRotate bool  `json:"autoRotate"`
	RotatesAt  int64 `json:"rotatesAt,omitzero"`
}

// internalConnectionRotationOf is the rotation a connection's page shows.
func internalConnectionRotationOf(stored storedInternalConnection, keys []internalConnectionSigningKey) internalConnectionRotationAnswer {
	answer := internalConnectionRotationAnswer{AutoRotate: stored.AutoRotate}
	if stored.AutoRotate && stored.ExpiresAt > 0 && !internalConnectionHasLiveKey(keys) {
		answer.RotatesAt = stored.ExpiresAt - internalConnectionRotateBefore.Milliseconds()
	}
	return answer
}

func internalConnectionHasLiveKey(keys []internalConnectionSigningKey) bool {
	for _, key := range keys {
		if key.RevokedAt == 0 {
			return true
		}
	}
	return false
}

// internalConnectionAutoRotateChange checks "자동 교체" in a change of the
// lifetime (lifetime, the one the connection has after it) and gives the
// value to keep: on only with a lifetime of 30 days or more and no signing
// key; a lifetime under that turns it off. Turned on for a token that never
// ends or ends within a week, the change applies to the current token too.
func internalConnectionAutoRotateChange(
	app core.App, stored storedInternalConnection, change *internalConnectionLifetimeChange, now int64,
) (bool, error) {
	lifetime := stored.TokenLifetime
	if change.TokenLifetime != nil {
		lifetime = *change.TokenLifetime
	}
	on := stored.AutoRotate
	if change.AutoRotate != nil {
		on = *change.AutoRotate
	}
	if !internalConnectionRotatingLifetimes[lifetime] {
		if change.AutoRotate != nil && *change.AutoRotate {
			return false, refuse(errInternalConnectionInvalid, "autoRotate takes a tokenLifetime of 30d, 90d, 180d or 1y")
		}
		return false, nil
	}
	if !on || stored.AutoRotate {
		return on, nil
	}
	keys, err := loadInternalConnectionSigningKeys(app, stored.ID, false)
	if err != nil {
		return false, err
	}
	if internalConnectionHasLiveKey(keys) {
		return false, refuse(errInternalConnectionInvalid, "autoRotate can't be on while the connection has a signing key: it rotates "+
			"its token by token exchange; revoke its signing keys first")
	}
	if stored.ExpiresAt == 0 || stored.ExpiresAt-now <= internalConnectionRotateBefore.Milliseconds() {
		change.TokenLifetime, change.ApplyToCurrent = &lifetime, true
	}
	return true, nil
}

func registerInternalConnectionTokenEnds(event *core.ServeEvent) {
	app := event.App
	// Stopped with the server (server_background.go).
	event.App.Cron().MustAdd("leafenInternalConnectionTokenEnds", "23 * * * *", func() {
		serverBackgroundOf(app).run("API token connection token ends", func(context.Context) {
			// Held, they wait for the next hour's turn (server_work_held.go).
			if serverWorkHeld(app) {
				return
			}
			if err := turnInternalConnectionTokenEnds(app, time.Now()); err != nil {
				app.Logger().Warn("leafen API token connection token ends failed", "error", err)
			}
		})
	})
}

type endingInternalConnection struct {
	ID          string `db:"id"`
	WorkspaceID string `db:"workspace_id"`
	Name        string `db:"name"`
	Lifetime    string `db:"token_lifetime"`
	MadeAt      int64  `db:"token_made_at"`
	ExpiresAt   int64  `db:"expires_at"`
	Rotates     bool   `db:"rotates"`
	WeekFor     int64  `db:"expiry_notice_week_for"`
	DayFor      int64  `db:"expiry_notice_day_for"`
}

// turnInternalConnectionTokenEnds rotates each token "자동 교체" makes again
// a week before its end, and tells of each other ending within a week that
// wasn't told of yet.
func turnInternalConnectionTokenEnds(app core.App, now time.Time) error {
	rows := []endingInternalConnection{}
	at, week, day := now.UnixMilli(), internalConnectionRotateBefore.Milliseconds(), internalConnectionWarnDay.Milliseconds()
	if err := app.DB().NewQuery(`
		SELECT [[connection]].[[id]], [[connection]].[[workspace_id]], [[connection]].[[name]], [[connection]].[[token_lifetime]],
			[[connection]].[[token_made_at]], [[connection]].[[expires_at]], [[connection]].[[expiry_notice_week_for]],
			[[connection]].[[expiry_notice_day_for]],
			([[connection]].[[auto_rotate]] = 1 AND [[connection]].[[token_lifetime]] IN ('30d', '90d', '180d', '1y') AND NOT EXISTS (
				SELECT 1 FROM {{` + internalConnectionSigningKeysTable + `}} [[key]]
				WHERE [[key]].[[connection_id]] = [[connection]].[[id]] AND [[key]].[[revoked_at]] = 0)) AS [[rotates]]
		FROM {{leafen_notion_internal_connections}} [[connection]]
		JOIN {{leafen_notion_oauth_grants}} [[grant]] ON [[grant]].[[id]] = [[connection]].[[grant_id]] AND [[grant]].[[status]] = 'active'
		WHERE [[connection]].[[expires_at]] > {:now} AND [[connection]].[[expires_at]] <= {:now} + {:week}
			AND ([[connection]].[[expiry_notice_week_for]] <> [[connection]].[[expires_at]]
				OR [[connection]].[[expires_at]] <= {:now} + {:day} AND [[connection]].[[expiry_notice_day_for]] <> [[connection]].[[expires_at]])
		ORDER BY [[connection]].[[expires_at]], [[connection]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"now": at, "week": week, "day": day, "limit": internalConnectionNoticeBatch}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		var err error
		if row.Rotates {
			err = rotateInternalConnectionToken(app, row, at)
		} else {
			err = warnInternalConnectionTokenEnd(app, row, at)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// warnInternalConnectionTokenEnd tells the connection's owners of its token's
// end: the day's warning within a day of it, the week's before — each only
// in the second half of the token's life.
func warnInternalConnectionTokenEnd(app core.App, row endingInternalConnection, now int64) error {
	life, week, day := row.ExpiresAt-row.MadeAt, internalConnectionRotateBefore.Milliseconds(), internalConnectionWarnDay.Milliseconds()
	dayWarning := row.ExpiresAt-now <= day
	stage := "week"
	told := 2*week <= life && row.WeekFor != row.ExpiresAt
	if dayWarning {
		stage, told = "day", 2*day <= life && row.DayFor != row.ExpiresAt
	}
	if told {
		if err := noticeInternalConnectionOwners(app, row, stage, internalConnectionEndsTitle, internalConnectionEndsLine, row.ExpiresAt, now); err != nil {
			return err
		}
	}
	// Past the week's window the week's warning isn't sent late.
	_, err := app.DB().NewQuery(`UPDATE {{leafen_notion_internal_connections}}
		SET [[expiry_notice_week_for]] = [[expires_at]],
			[[expiry_notice_day_for]] = CASE WHEN {:day} THEN [[expires_at]] ELSE [[expiry_notice_day_for]] END
		WHERE [[id]] = {:id} AND [[expires_at]] = {:ends}`).
		Bind(dbx.Params{"day": dayWarning, "id": row.ID, "ends": row.ExpiresAt}).Execute()
	return err
}

// rotateInternalConnectionToken makes the connection's token again, the one
// it had working until its own end, and tells its owners. A new token that
// would end no later — its organization holding keys to a week or less —
// isn't made, and its end is told of instead.
func rotateInternalConnectionToken(app core.App, row endingInternalConnection, now int64) error {
	expiresAt, err := internalConnectionExpiry(app, row.WorkspaceID, now, row.Lifetime)
	if err != nil {
		return err
	}
	if expiresAt <= row.ExpiresAt {
		return warnInternalConnectionTokenEnd(app, row, now)
	}
	secret, err := newInternalConnectionSecret()
	if err != nil {
		return err
	}
	sealed, err := sealInternalConnectionSecret(app, secret)
	if err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_notion_internal_connections}}
		SET [[previous_token_hash]] = [[token_hash]], [[previous_token_until]] = [[expires_at]],
			[[previous_token_made_at]] = [[token_made_at]], [[previous_token_expires_at]] = [[expires_at]],
			[[token_hash]] = {:hash}, [[token_hint]] = {:hint}, [[token_sealed]] = {:sealed}, [[token_made_at]] = {:now},
			[[expires_at]] = {:expires}, [[token_used_at]] = 0, [[previous_token_exchanged]] = 0, [[updated_at]] = {:now}
		WHERE [[id]] = {:id} AND [[expires_at]] = {:ends} AND [[auto_rotate]] = 1`).Bind(dbx.Params{
		"hash": notionPersonalAccessTokenHash(secret), "hint": internalConnectionTokenHint(secret), "sealed": sealed,
		"now": now, "expires": expiresAt, "id": row.ID, "ends": row.ExpiresAt,
	}).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return err
	}
	return noticeInternalConnectionOwners(app, row, "rotated", internalConnectionRotatedTitle, internalConnectionRotatedLine, row.ExpiresAt, now)
}

// noticeInternalConnectionOwners tells each of the connection's owners, in
// their inbox, of its token's end: kind names the notice, ends the end said.
func noticeInternalConnectionOwners(
	app core.App, row endingInternalConnection, kind string, title, line mcpWords, ends, now int64,
) error {
	people, err := internalConnectionNoticePeople(app, row.ID, row.WorkspaceID)
	if err != nil {
		return err
	}
	stamp := fmt.Sprint(row.ExpiresAt)
	notices := make([]productNotificationProjection, 0, len(people))
	for _, person := range people {
		language, err := serverTextLanguage(app, person, nil)
		// dropped read: words' language only; unread, they are in English
		if err != nil {
			language = accountLanguageEn
		}
		day := mcpKeyEndDate(time.UnixMilli(ends).In(accountLocation(app, person)), language)
		notices = append(notices, productNotificationProjection{
			ID: appNoticeID("connection-token-"+kind, row.ID, stamp, person), EventID: appNoticeID("connection-token-"+kind+"-event", row.ID, stamp),
			WorkspaceID: row.WorkspaceID, UserID: person, ActivityKey: "connection-token-" + kind + ":" + row.ID + ":" + stamp, Kind: "system",
			PageID: internalConnectionNoticePage, Title: fmt.Sprintf(title.in(language), appOneLine(row.Name, 80)),
			Preview: fmt.Sprintf(line.in(language), day), Target: "/developers/connections/" + row.ID, OccurredAt: now, Personal: true,
		})
	}
	if len(notices) == 0 {
		return nil
	}
	_, err = upsertProductNotifications(context.Background(), app, notices, now)
	return err
}

// internalConnectionNoticePeople are those told of a connection's token: its
// owners still in its workspace, or else the workspace's owners — the owner
// it names and those owning it beside them.
func internalConnectionNoticePeople(app core.App, connectionID, workspaceID string) ([]string, error) {
	owners := []string{}
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_notion_internal_connection_owners}}
		WHERE [[connection_id]] = {:connectionId} ORDER BY [[created_at]], [[user_id]]`).
		Bind(dbx.Params{"connectionId": connectionID}).Column(&owners); err != nil {
		return nil, err
	}
	people := []string{}
	for _, owner := range owners {
		_, err := authorizeWorkspace(app, owner, workspaceID, permissionWorkspaceRead)
		if err == nil {
			people = append(people, owner)
		} else if !isPermissionDenied(err) {
			return nil, err
		}
	}
	if len(people) > 0 {
		return people, nil
	}
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return nil, err
	}
	workspaceOwner := workspacePermissionOwnerID(workspace)
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_workspace_owner_members}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] <> {:owner} ORDER BY [[user_id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID, "owner": workspaceOwner}).Column(&people); err != nil {
		return nil, err
	}
	if workspaceOwner != "" {
		people = append([]string{workspaceOwner}, people...)
	}
	return people, nil
}

// Migration 933: "자동 교체", and the end each warning was last sent for.
func ensureNativeInternalConnectionAutoRotationSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_notion_internal_connections}} ADD COLUMN [[auto_rotate]] INTEGER NOT NULL DEFAULT 0
			CHECK ([[auto_rotate]] IN (0, 1))`,
		`ALTER TABLE {{leafen_notion_internal_connections}} ADD COLUMN [[expiry_notice_week_for]] INTEGER NOT NULL DEFAULT 0
			CHECK ([[expiry_notice_week_for]] >= 0)`,
		`ALTER TABLE {{leafen_notion_internal_connections}} ADD COLUMN [[expiry_notice_day_for]] INTEGER NOT NULL DEFAULT 0
			CHECK ([[expiry_notice_day_for]] >= 0)`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeInternalConnectionAutoRotationSchema(app)
}

func validateNativeInternalConnectionAutoRotationSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_notion_internal_connections')
		WHERE [[name]] IN ('auto_rotate', 'expiry_notice_week_for', 'expiry_notice_day_for') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 3 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
