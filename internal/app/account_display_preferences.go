package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The account's display preferences other than its language, kept apart
// from the language row because that row also says the language was chosen
// (account_language.go). Each follows the person to every device ("기본
// 설정"): "한 주의 시작을 월요일로
// 설정하기" makes calendars and date pickers start their weeks on Monday,
// right away, the setting for Enter to add a new line makes Enter break the
// line in comment boxes, which Cmd/Ctrl+Enter then sends, "숫자 형식" sets
// the separators numbers and currencies show (accountNumberFormats), the time
// zone is the device's while "위치를 사용하여 자동으로 시간대 설정" is on, or
// the one chosen, and reminders without a zone of their own fire in it
// (loadAccountTimeZone), "텍스트 방향 제어 항상 표시" offers the block menu's
// text direction in a left-to-right language too, "날짜 형식" is the
// format new @date mentions take (date_mention_format.go), and the Developer
// item's "개발자 기능 활성화" shows the developer bar and page menu
// (developer_ids.go). Beside them the account keeps that the person pressed
// the start screen's praise card, a small pill for them since
// (account_praise_card.go), and what asked for a star on GitHub before it
// (account_github_support.go), whether their search window searches
// every workspace they reach, or the one open (account_search_workspaces.go),
// the newest Leafen version they saw in Server admin → Updates, which
// then marks the lines to it no more for them (account_update_seen.go), the
// bars over a landing page they closed (account_landing_bands.go), and when
// they closed the office's introduction, and each service's early-access card
// on an earlier release's screen (account_early_access.go), and whether the app list shows the apps in English too beside those in
// their language (account_english_apps.go).

const (
	accountDisplayPreferencesPath      = "/account/display-preferences"
	accountDisplayPreferencesBodyBytes = 4 << 10

	errorCodeAccountDisplayPreferencesInvalid = "LEAFEN_ACCOUNT_DISPLAY_PREFERENCES_INVALID"
	errorCodeAccountDisplayPreferencesFailed  = "LEAFEN_ACCOUNT_DISPLAY_PREFERENCES_FAILED"
)

type accountDisplayPreferences struct {
	WeekStartsOnMonday bool   `json:"weekStartsOnMonday"`
	EnterAddsNewLine   bool   `json:"enterAddsNewLine"`
	DeveloperMode      bool   `json:"developerMode"`
	DateMentionFormat  string `json:"dateMentionFormat"`
	NumberFormat       string `json:"numberFormat"`
	TimeZoneAuto       bool   `json:"timeZoneAuto"`
	TimeZone           string `json:"timeZone"`
	// The block menu offers text direction whatever the language.
	AlwaysShowTextDirection bool `json:"alwaysShowTextDirection"`
	// The person pressed what asked for a star on GitHub in an earlier release.
	GitHubSupportOpened bool `json:"githubSupportOpened"`
	// The search window searches every workspace the person reaches.
	SearchAllWorkspaces bool `json:"searchAllWorkspaces"`
	// The newest Leafen version the person saw in Server admin → Updates,
	// which the server's settings answer to its administrators
	// (updates.seenVersion), not this one.
	UpdateSeenVersion string `json:"-"`
	// The landing pages whose bar the person closed, one a workspace.
	LandingBandsClosed []closedLandingBand `json:"landingBandsClosed"`
	// The office's introduction once the person closed it, and the services
	// whose early-access card they closed on their today, on their own clock,
	// on an earlier release's screen.
	EarlyAccessCardsClosed []string `json:"earlyAccessCardsClosed"`
	// The app list shows the apps in English too ("영어 앱도 보기").
	EnglishAppsShown bool `json:"englishAppsShown"`
	// The person pressed the start screen's praise card, a small pill since.
	PraiseCardPressed bool `json:"praiseCardPressed"`
}

// A change names only the preferences it sets.
type accountDisplayPreferencesInput struct {
	WeekStartsOnMonday      *bool   `json:"weekStartsOnMonday"`
	EnterAddsNewLine        *bool   `json:"enterAddsNewLine"`
	DeveloperMode           *bool   `json:"developerMode"`
	DateMentionFormat       *string `json:"dateMentionFormat"`
	NumberFormat            *string `json:"numberFormat"`
	TimeZoneAuto            *bool   `json:"timeZoneAuto"`
	TimeZone                *string `json:"timeZone"`
	AlwaysShowTextDirection *bool   `json:"alwaysShowTextDirection"`
	GitHubSupportOpened     *bool   `json:"githubSupportOpened"`
	SearchAllWorkspaces     *bool   `json:"searchAllWorkspaces"`
	UpdateSeenVersion       *string `json:"updateSeenVersion"`
	// One bar closed is added to those kept.
	LandingBandClosed *closedLandingBand `json:"landingBandClosed"`
	// The office's introduction closed, for good; or a service's early-access
	// card, on an earlier release's screen, for the rest of the person's day.
	EarlyAccessCardClosed *string `json:"earlyAccessCardClosed"`
	// When it was closed, in Unix milliseconds, for a closing a device kept
	// while the account couldn't take it: the day it falls on is the one it
	// keeps the card closed. Now when not sent, and never later than now.
	EarlyAccessCardClosedAt *int64 `json:"earlyAccessCardClosedAt"`
	EnglishAppsShown        *bool  `json:"englishAppsShown"`
	PraiseCardPressed       *bool  `json:"praiseCardPressed"`
}

// accountNumberFormats are the "숫자 형식": the separators of the person's
// language, "1,000,000.00" or "1.000.000,00".
const (
	accountNumberFormatPoint = "comma_period"
	accountNumberFormatComma = "period_comma"
)

var accountNumberFormats = map[string]struct{}{"default": {}, accountNumberFormatPoint: {}, accountNumberFormatComma: {}}

func validAccountNumberFormat(format string) bool {
	_, ok := accountNumberFormats[format]
	return ok
}

// validAccountTimeZone holds a time zone to the ones this server knows, or
// none yet.
func validAccountTimeZone(zone string) bool {
	if zone == "" {
		return true
	}
	if len(zone) > 64 || strings.TrimSpace(zone) != zone {
		return false
	}
	_, err := time.LoadLocation(zone)
	return err == nil
}

// loadAccountTimeZone is the time zone a person's reminders without a zone
// of their own fire in; empty when the person has none.
func loadAccountTimeZone(app core.App, userID string) string {
	if userID == "" {
		return ""
	}
	var zone string
	// dropped read: the zone only words the times shown; unread, they are worded without the person's own zone
	if err := app.DB().NewQuery(`
		SELECT [[time_zone]] FROM {{leafen_account_display_preferences}} WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": userID}).Row(&zone); err != nil || !validAccountTimeZone(zone) {
		return ""
	}
	return zone
}

type storedAccountDisplayPreferences struct {
	WeekStartsMonday        int    `db:"week_starts_monday"`
	EnterAddsNewLine        int    `db:"enter_adds_new_line"`
	DeveloperMode           int    `db:"developer_mode"`
	DateMentionFormat       string `db:"date_mention_format"`
	NumberFormat            string `db:"number_format"`
	TimeZoneAuto            int    `db:"time_zone_auto"`
	TimeZone                string `db:"time_zone"`
	AlwaysShowTextDirection int    `db:"always_show_text_direction"`
	GitHubSupportOpened     int    `db:"github_support_opened"`
	SearchAllWorkspaces     int    `db:"search_all_workspaces"`
	UpdateSeenVersion       string `db:"update_seen_version"`
	LandingBandsClosed      string `db:"landing_bands_closed"`
	EarlyAccessCardsClosed  string `db:"early_access_cards_closed"`
	StartScreen             string `db:"start_screen"`
}

func registerAccountDisplayPreferenceRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+accountDisplayPreferencesPath, readAccountDisplayPreferences)
	event.Router.PATCH(apiRoot+accountDisplayPreferencesPath, saveAccountDisplayPreferences).
		Bind(requestBodyLimit(accountDisplayPreferencesBodyBytes))
	registerAccountWorkspaceOrderRoutes(event)
	registerAccountStartScreenRoutes(event)
}

func loadAccountDisplayPreferences(app core.App, ownerID string) (accountDisplayPreferences, error) {
	stored := storedAccountDisplayPreferences{}
	err := app.DB().NewQuery(`
		SELECT [[week_starts_monday]], [[enter_adds_new_line]], [[developer_mode]], [[date_mention_format]],
			[[number_format]], [[time_zone_auto]], [[time_zone]], [[always_show_text_direction]], [[github_support_opened]],
			[[search_all_workspaces]], [[update_seen_version]], [[landing_bands_closed]], [[early_access_cards_closed]], [[start_screen]]
		FROM {{leafen_account_display_preferences}}
		WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": ownerID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return accountDisplayPreferences{
			DateMentionFormat: dateMentionFormatRelative, NumberFormat: "default", TimeZoneAuto: true, SearchAllWorkspaces: true,
			LandingBandsClosed: []closedLandingBand{}, EarlyAccessCardsClosed: []string{},
		}, nil
	}
	if err != nil {
		return accountDisplayPreferences{}, err
	}
	closed, err := closedLandingBands(app, stored.LandingBandsClosed)
	if !validDateMentionFormat(stored.DateMentionFormat) {
		stored.DateMentionFormat = dateMentionFormatRelative
	}
	if !validAccountNumberFormat(stored.NumberFormat) {
		stored.NumberFormat = "default"
	}
	if !validAccountTimeZone(stored.TimeZone) {
		stored.TimeZone = ""
	}
	if !validUpdateSeenVersion(stored.UpdateSeenVersion) {
		stored.UpdateSeenVersion = ""
	}
	return accountDisplayPreferences{
		WeekStartsOnMonday:      stored.WeekStartsMonday == 1,
		EnterAddsNewLine:        stored.EnterAddsNewLine == 1,
		DeveloperMode:           stored.DeveloperMode == 1,
		DateMentionFormat:       stored.DateMentionFormat,
		NumberFormat:            stored.NumberFormat,
		TimeZoneAuto:            stored.TimeZoneAuto == 1,
		TimeZone:                stored.TimeZone,
		AlwaysShowTextDirection: stored.AlwaysShowTextDirection == 1,
		GitHubSupportOpened:     stored.GitHubSupportOpened == 1,
		SearchAllWorkspaces:     stored.SearchAllWorkspaces == 1,
		UpdateSeenVersion:       stored.UpdateSeenVersion,
		LandingBandsClosed:      closed,
		EarlyAccessCardsClosed:  closedEarlyAccessCards(readEarlyAccessClosings(stored.EarlyAccessCardsClosed), personZoneLocation(stored.TimeZone), time.Now()),
		EnglishAppsShown:        startScreenShowsEnglishApps(stored.StartScreen),
		PraiseCardPressed:       startScreenPraiseCardPressed(stored.StartScreen),
	}, err
}

func readAccountDisplayPreferences(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	preferences, err := loadAccountDisplayPreferences(event.App, user.Id)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountDisplayPreferencesFailed,
			"Couldn't load the display settings.", "account_display_preferences.read", "storage-read",
			errorCodeAccountDisplayPreferencesFailed, err,
		)
	}
	return event.JSON(http.StatusOK, preferences)
}

func saveAccountDisplayPreferences(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := accountDisplayPreferencesInput{}
	bound := event.BindBody(&input)
	if bound == nil && input.WeekStartsOnMonday == nil && input.EnterAddsNewLine == nil && input.DeveloperMode == nil &&
		input.DateMentionFormat == nil && input.NumberFormat == nil && input.TimeZoneAuto == nil &&
		input.TimeZone == nil && input.AlwaysShowTextDirection == nil && input.GitHubSupportOpened == nil && input.SearchAllWorkspaces == nil &&
		input.UpdateSeenVersion == nil && input.LandingBandClosed == nil && input.EarlyAccessCardClosed == nil && input.EnglishAppsShown == nil &&
		input.PraiseCardPressed == nil {
		// Each is a change of its own; one at least is sent (api_missing_input.go).
		return apiError(event, http.StatusBadRequest, errorCodeAccountDisplayPreferencesInvalid, "Send at least one of weekStartsOnMonday, "+
			"enterAddsNewLine, developerMode, dateMentionFormat, numberFormat, timeZoneAuto, timeZone, alwaysShowTextDirection, githubSupportOpened, searchAllWorkspaces, updateSeenVersion, landingBandClosed, earlyAccessCardClosed, englishAppsShown and praiseCardPressed to change.")
	}
	if bound != nil || input.TimeZone != nil && !validAccountTimeZone(*input.TimeZone) ||
		input.DateMentionFormat != nil && !validDateMentionFormat(*input.DateMentionFormat) ||
		input.NumberFormat != nil && !validAccountNumberFormat(*input.NumberFormat) ||
		input.UpdateSeenVersion != nil && !validUpdateSeenVersion(*input.UpdateSeenVersion) {
		return apiError(event, http.StatusBadRequest, errorCodeAccountDisplayPreferencesInvalid, refusalMessage("Check the display settings.",
			firstNonempty(requestBodyProblem("change of display settings", bound), accountDisplayPreferencesProblem(input))))
	}
	if input.EarlyAccessCardClosed != nil && !validEarlyAccessService(*input.EarlyAccessCardClosed) {
		return apiError(event, http.StatusBadRequest, errorCodeAccountDisplayPreferencesInvalid,
			"earlyAccessCardClosed names a service in early access, messenger, drive or office, or officeIntro, the office's introduction.")
	}
	if input.EarlyAccessCardClosedAt != nil && (input.EarlyAccessCardClosed == nil || *input.EarlyAccessCardClosedAt <= 0) {
		return apiError(event, http.StatusBadRequest, errorCodeAccountDisplayPreferencesInvalid,
			"earlyAccessCardClosedAt goes with earlyAccessCardClosed: when that card was closed, in Unix milliseconds.")
	}
	if input.LandingBandClosed != nil {
		shown, err := landingBandShown(event.App, user.Id, *input.LandingBandClosed)
		if err == nil && !shown {
			return apiError(event, http.StatusBadRequest, errorCodeAccountDisplayPreferencesInvalid,
				"landingBandClosed names a workspace of yours and the page that is its landing page now.")
		}
		if err != nil {
			return apiErrorWithCause(
				event, http.StatusInternalServerError, errorCodeAccountDisplayPreferencesFailed,
				"Couldn't save the display settings.", "account_display_preferences.save", "storage-read",
				errorCodeAccountDisplayPreferencesFailed, err,
			)
		}
	}
	flag := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	preferences := accountDisplayPreferences{}
	closedAt := earlyAccessClosedMoment(input.EarlyAccessCardClosedAt, time.Now())
	err := event.App.RunInTransaction(func(txApp core.App) error {
		current, err := loadAccountDisplayPreferences(txApp, user.Id)
		if err != nil {
			return err
		}
		if input.WeekStartsOnMonday != nil {
			current.WeekStartsOnMonday = *input.WeekStartsOnMonday
		}
		if input.EnterAddsNewLine != nil {
			current.EnterAddsNewLine = *input.EnterAddsNewLine
		}
		if input.DeveloperMode != nil {
			current.DeveloperMode = *input.DeveloperMode
		}
		if input.DateMentionFormat != nil {
			current.DateMentionFormat = *input.DateMentionFormat
		}
		if input.NumberFormat != nil {
			current.NumberFormat = *input.NumberFormat
		}
		if input.TimeZoneAuto != nil {
			current.TimeZoneAuto = *input.TimeZoneAuto
		}
		if input.TimeZone != nil {
			current.TimeZone = *input.TimeZone
		}
		if input.AlwaysShowTextDirection != nil {
			current.AlwaysShowTextDirection = *input.AlwaysShowTextDirection
		}
		if input.GitHubSupportOpened != nil {
			current.GitHubSupportOpened = *input.GitHubSupportOpened
		}
		if input.SearchAllWorkspaces != nil {
			current.SearchAllWorkspaces = *input.SearchAllWorkspaces
		}
		if input.UpdateSeenVersion != nil {
			current.UpdateSeenVersion = newerSeenVersion(current.UpdateSeenVersion, *input.UpdateSeenVersion)
		}
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_account_display_preferences}}
				([[owner_id]], [[week_starts_monday]], [[enter_adds_new_line]], [[developer_mode]],
				 [[date_mention_format]], [[number_format]], [[time_zone_auto]], [[time_zone]],
				 [[always_show_text_direction]], [[github_support_opened]], [[search_all_workspaces]], [[update_seen_version]],
				 [[updated_at]])
			VALUES ({:ownerId}, {:weekStartsMonday}, {:enterAddsNewLine}, {:developerMode}, {:dateMentionFormat},
				{:numberFormat}, {:timeZoneAuto}, {:timeZone}, {:alwaysShowTextDirection}, {:githubSupportOpened},
				{:searchAllWorkspaces}, {:updateSeenVersion}, {:updatedAt})
			ON CONFLICT ([[owner_id]]) DO UPDATE SET
				[[week_starts_monday]] = excluded.[[week_starts_monday]],
				[[enter_adds_new_line]] = excluded.[[enter_adds_new_line]],
				[[developer_mode]] = excluded.[[developer_mode]],
				[[date_mention_format]] = excluded.[[date_mention_format]],
				[[number_format]] = excluded.[[number_format]],
				[[time_zone_auto]] = excluded.[[time_zone_auto]],
				[[time_zone]] = excluded.[[time_zone]],
				[[always_show_text_direction]] = excluded.[[always_show_text_direction]],
				[[github_support_opened]] = excluded.[[github_support_opened]],
				[[search_all_workspaces]] = excluded.[[search_all_workspaces]],
				[[update_seen_version]] = excluded.[[update_seen_version]],
				[[updated_at]] = excluded.[[updated_at]]
		`).Bind(dbx.Params{
			"ownerId": user.Id, "weekStartsMonday": flag(current.WeekStartsOnMonday),
			"enterAddsNewLine": flag(current.EnterAddsNewLine), "developerMode": flag(current.DeveloperMode),
			"dateMentionFormat": current.DateMentionFormat, "numberFormat": current.NumberFormat,
			"timeZoneAuto": flag(current.TimeZoneAuto), "timeZone": current.TimeZone,
			"alwaysShowTextDirection": flag(current.AlwaysShowTextDirection),
			"githubSupportOpened":     flag(current.GitHubSupportOpened),
			"searchAllWorkspaces":     flag(current.SearchAllWorkspaces),
			"updateSeenVersion":       current.UpdateSeenVersion,
			"updatedAt":               time.Now().UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
		if input.LandingBandClosed != nil {
			if err := keepClosedLandingBand(txApp, user.Id, current.LandingBandsClosed, *input.LandingBandClosed); err != nil {
				return err
			}
		}
		if input.EarlyAccessCardClosed != nil {
			if err := keepClosedEarlyAccessCard(txApp, user.Id, *input.EarlyAccessCardClosed, closedAt); err != nil {
				return err
			}
		}
		if input.EnglishAppsShown != nil {
			if err := keepEnglishAppsShown(txApp, user.Id, *input.EnglishAppsShown); err != nil {
				return err
			}
		}
		if input.PraiseCardPressed != nil {
			if err := keepPraiseCardPressed(txApp, user.Id, *input.PraiseCardPressed); err != nil {
				return err
			}
		}
		preferences, err = loadAccountDisplayPreferences(txApp, user.Id)
		return err
	})
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountDisplayPreferencesFailed,
			"Couldn't save the display settings.", "account_display_preferences.save", "storage-write",
			errorCodeAccountDisplayPreferencesFailed, err,
		)
	}
	// The person's open screens take them, wherever they were changed.
	noteAccountPreferencesChanged(event.App, user.Id)
	return event.JSON(http.StatusOK, preferences)
}
