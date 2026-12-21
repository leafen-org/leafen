package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A service's notice about one of its apps for the server's administrators
// (account.Checks.TellAdministrators) — the platform's app stopped for being
// refused too often, one whose signing key was revoked, or webhook calls a
// stopped app never ran — is Leafen's own system notice, worded as the page
// plugins' same notices are ("app-stopped:", "app-revoked:",
// "app-calls-lost:", system_notice_words.go) with the app's name in each
// administrator's language. It is about the server, not a page, so it always
// shows (agentNoticePagePrefix), and pressing it opens where the service says.

// serviceAppRevocations are what the trusted catalogs revoked of the
// platform's apps (account.Checks.Revocations); a build without apps has no
// catalogs, and none (app_platform_catalog_platform_revoked.go).
var serviceAppRevocations = func(core.App) (account.AppRevocations, error) { return account.AppRevocations{}, nil }

// tellServiceAdministrators puts the notice in each administrator's inbox,
// once for its key.
func tellServiceAdministrators(ctx context.Context, app core.App, notice account.AppAdministratorNotice) error {
	if !slices.Contains([]string{account.AppStopped, account.AppRevoked, account.AppCallsLost}, notice.Kind) || notice.Key == "" {
		return errors.New("a notice for the administrators names what happened and its key")
	}
	administrators, err := serverAdministrators(app)
	if err != nil {
		return err
	}
	now, activity, preview := time.Now().UnixMilli(), "app-"+notice.Kind+":"+notice.Key, ""
	if notice.Count > 0 {
		preview = strconv.Itoa(notice.Count)
	}
	projections := []productNotificationProjection{}
	for _, administrator := range administrators {
		workspaceID, err := personNoticeWorkspace(app, administrator, "")
		// dropped read: a notice only; unread, that administrator's notice is left out
		if err != nil || workspaceID == "" {
			continue
		}
		// dropped read: the notice's words only; unread, the app's name is said in English
		language, _ := accountLanguageCodeIn(ctx, app, administrator)
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("service-app", activity, administrator), EventID: appNoticeID("service-app-event", activity),
			WorkspaceID: workspaceID, UserID: administrator, ActivityKey: activity, Kind: "system",
			PageID: agentNoticePagePrefix + "service-app", Title: serviceAppName(notice.Names, language),
			Preview: preview, Target: notice.Target, OccurredAt: now,
		})
	}
	if len(projections) == 0 {
		return nil
	}
	_, err = upsertProductNotifications(ctx, app, projections, now)
	return err
}

// serviceAppName is an app's name in a language, else in its base language,
// else in English, else in any it has.
func serviceAppName(names map[string]string, language string) string {
	if name := names[language]; name != "" {
		return name
	}
	for at := range language {
		if language[at] == '-' && names[language[:at]] != "" {
			return names[language[:at]]
		}
	}
	if name := names["en"]; name != "" {
		return name
	}
	for _, name := range names {
		return name
	}
	return ""
}
