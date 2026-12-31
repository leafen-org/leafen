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

// A service's notice about one of its apps (account.AppNotice) — for the
// server's administrators (account.Checks.TellAdministrators), the
// platform's app stopped for being refused too often, one whose signing key
// was revoked, webhook calls a stopped app never ran, what an app had planned
// and wasn't done or waits as its data came back from a backup, the day's mail
// of apps nearly gone, or a member's
// request to let it take guests; for those who made one, what was answered
// (TellPeople) — is Leafen's own system notice, worded as the page plugins'
// are ("app-stopped:", "app-revoked:", "app-calls-lost:", "app-later-…:", "app-mail-low:", "app-clock-back:", "app-times-held:", "app-guests-…:", "app-link-…:", "app-use-…:", "app-manage-…:",
// system_notice_words.go) with the app's name in each reader's language. It
// is about the server, not a page, so it always shows
// (agentNoticePagePrefix), and pressing it opens where the service says.

// serviceAppRevocations are what the trusted catalogs revoked of the
// platform's apps (account.Checks.Revocations); a build without apps has no
// catalogs, and none (app_platform_catalog_platform_revoked.go).
var serviceAppRevocations = func(core.App) (account.AppRevocations, error) { return account.AppRevocations{}, nil }

// tellServiceAdministrators puts the notice in each administrator's inbox,
// once for its key.
func tellServiceAdministrators(ctx context.Context, app core.App, notice account.AppNotice) error {
	if !slices.Contains([]string{account.AppStopped, account.AppRevoked, account.AppCallsLost, account.AppLaterMissed, account.AppLaterHeld,
		account.AppGuestsAsked, account.AppLinkAsked, account.AppUseAsked, account.AppLinkLost, account.AppDoorAsked,
		account.AppMailLow, account.AppsClockBack, account.AppTimesHeld, account.AppManageNobody, account.AppManageReturned}, notice.Kind) || notice.Key == "" {
		return errors.New("a notice for the administrators names what happened and its key")
	}
	administrators, err := serverAdministrators(app)
	if err != nil {
		return err
	}
	return putServiceAppNotice(ctx, app, administrators, notice, false)
}

// tellServicePeople puts the notice in the inbox of each of the people
// named, once for its key.
func tellServicePeople(ctx context.Context, app core.App, userIDs []string, notice account.AppNotice) error {
	if !slices.Contains([]string{account.AppGuestsAllowed, account.AppGuestsDeclined, account.AppLinkAllowed, account.AppLinkDeclined,
		account.AppUseAllowed, account.AppUseDeclined, account.AppDoorAllowed, account.AppDoorDeclined, account.AppDataReady, account.AppDataFailed,
		account.AppManageGiven, account.AppManageEnded, account.AppManageTaken, account.AppManagePeople, account.AppManageVersion, account.AppManageLinks,
		account.AppManageAudience, account.AppManageRemoved, account.AppManageEmptied, account.AppManageRestored, account.AppManageRoom, account.AppManageBackup,
		account.AppManageAddress}, notice.Kind) || notice.Key == "" {
		return errors.New("a notice for people names what was answered or done, and its key")
	}
	return putServiceAppNotice(ctx, app, userIDs, notice, true)
}

// putServiceAppNotice puts a service's notice about an app in people's inboxes.
// One they were told to expect goes to those in no workspace by mail and push too.
func putServiceAppNotice(ctx context.Context, app core.App, people []string, notice account.AppNotice, expected bool) error {
	now, activity, preview := time.Now().UnixMilli(), "app-"+notice.Kind+":"+notice.Key, ""
	if notice.Count > 0 {
		preview = strconv.Itoa(notice.Count)
	}
	projections := []productNotificationProjection{}
	for _, person := range people {
		workspaceID, err := personNoticeInbox(app, person, "")
		// dropped read: a notice only; unread, that person's notice is left out
		if err != nil || workspaceID == "" {
			continue
		}
		// dropped read: the notice's words only; unread, the app's name is said in English
		language, _ := accountLanguageCodeIn(ctx, app, person)
		// A notice about two apps says the other's name where others say how many.
		if len(notice.Other) > 0 {
			preview = serviceAppName(notice.Other, language)
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("service-app", activity, person), EventID: appNoticeID("service-app-event", activity),
			WorkspaceID: workspaceID, UserID: person, ActivityKey: activity, Kind: "system", ActorID: notice.Actor,
			PageID: agentNoticePagePrefix + "service-app", Title: serviceAppName(notice.Names, language),
			Preview: preview, Target: notice.Target, OccurredAt: now, Personal: expected && missedInOwnInbox(workspaceID),
		})
	}
	if len(projections) == 0 {
		return nil
	}
	_, err := upsertProductNotifications(ctx, app, projections, now)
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
