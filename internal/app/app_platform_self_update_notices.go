//go:build !leafen_noapps

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/appupdate"
)

// What the server's administrators hear of the new versions that came by
// themselves: one line for those of one look, however many — the first look
// after a server learned to do it may find a dozen —, and one for those that
// didn't install, each with the apps' names in the reader's language. It
// opens where the one app is, or the list of them.

// appUpdatesNamed is how many apps a notice names; the rest are a number.
const appUpdatesNamed = 5

func tellAppUpdates(app core.App, came, failed []appupdate.Outcome) {
	for prefix, outcomes := range map[string][]appupdate.Outcome{appUpdatedActivityPrefix: came, appUpdateFailedActivityPrefix: failed} {
		if len(outcomes) == 0 {
			continue
		}
		if err := putAppUpdatesNotice(app, prefix, outcomes); err != nil {
			app.Logger().Warn("leafen app updates weren't told to the administrators", "error", err)
		}
	}
}

func putAppUpdatesNotice(app core.App, prefix string, outcomes []appupdate.Outcome) error {
	administrators, err := serverAdministrators(app)
	if err != nil {
		return err
	}
	said := []string{}
	for _, each := range outcomes {
		said = append(said, serviceAppName(each.Names, "en")+" "+each.Version)
	}
	sum := sha256.Sum256([]byte(strings.Join(said, "\n")))
	now := time.Now().UnixMilli()
	activity, target := prefix+hex.EncodeToString(sum[:8])+":"+strconv.FormatInt(now, 10), appNoticeAdministratorTarget
	if len(outcomes) == 1 {
		target = outcomes[0].Target
	}
	projections := []productNotificationProjection{}
	for _, person := range administrators {
		workspaceID, err := personNoticeInbox(app, person, "")
		// dropped read: a notice only; unread, that person's notice is left out
		if err != nil || workspaceID == "" {
			continue
		}
		// dropped read: the notice's words only; unread, the apps' names are said in English
		language, _ := accountLanguageCodeIn(context.Background(), app, person)
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("app-updates", activity, person), EventID: appNoticeID("app-updates-event", activity),
			WorkspaceID: workspaceID, UserID: person, ActivityKey: activity, Kind: "system",
			PageID: agentNoticePagePrefix + "app-updates", Title: appOneLine(appUpdatesTitle(outcomes, language), 300), Target: target, OccurredAt: now,
		})
	}
	if len(projections) == 0 {
		return nil
	}
	_, err = upsertProductNotifications(context.Background(), app, projections, now)
	return err
}

// appUpdatesTitle names the apps with their versions, the first few of many.
func appUpdatesTitle(outcomes []appupdate.Outcome, language string) string {
	named := []string{}
	for _, each := range outcomes {
		named = append(named, serviceAppName(each.Names, language)+" "+each.Version)
	}
	slices.Sort(named)
	if rest := len(named) - appUpdatesNamed; rest > 0 {
		more := " +" + strconv.Itoa(rest)
		switch language {
		case accountLanguageKo:
			more = " 외 " + strconv.Itoa(rest) + "개"
		case "en", "":
			more = " and " + strconv.Itoa(rest) + " more"
		}
		return strings.Join(named[:appUpdatesNamed], ", ") + more
	}
	return strings.Join(named, ", ")
}
