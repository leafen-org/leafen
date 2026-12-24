package app

import (
	"os"
	"strings"
)

// Leafen shows no sponsors anywhere in the app and fetches no sponsor list;
// its one ask is the "칭찬 한마디 남겨 주세요" card on its administrators' start
// screen (account_praise_card.go). Whether this server shows that card at all is
// one decision, sponsorCreditShown: the administrator's switch in Settings ›
// Server › Updates (the server settings' sponsor_credit_enabled, on by
// default, so a desktop app's owner can turn it off too), overridden by
// LEAFEN_SPONSOR_CREDIT=off for the whole deployment, which the switch then
// shows as off and locked. Off, the runtime settings say so and the card goes
// for everyone (web/src/components/startScreen/PraiseCard.tsx) — for a
// company's own server that asks its people for nothing. The
// administrators' settings, read on the web, through the API or by an agent's
// call, carry the same decision.

const sponsorCreditEnv = "LEAFEN_SPONSOR_CREDIT"

func sponsorCreditDisabledByEnvironment() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(sponsorCreditEnv)), "off")
}

// sponsorCreditShown is the one decision every place that draws or returns
// the card follows. Settings that can't be read show none, so a card an
// administrator turned off doesn't come back on a failed read.
func sponsorCreditShown(settings storedAdministratorSettings, loaded bool) bool {
	return loaded && settings.SponsorCreditEnabled && !sponsorCreditDisabledByEnvironment()
}

// projectAdministratorSponsorCreditSettings gives the switch as saved and
// whether the deployment's setting overrides it, as the daily check's does:
// shown is enabled and not environmentDisabled. The saved value stays the
// administrator's while the override holds, so a save of the page then
// doesn't turn it off for good.
func projectAdministratorSponsorCreditSettings(settings storedAdministratorSettings) administratorSponsorCreditSettings {
	return administratorSponsorCreditSettings{
		Enabled: settings.SponsorCreditEnabled, EnvironmentDisabled: sponsorCreditDisabledByEnvironment(),
	}
}
