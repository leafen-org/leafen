package platform

import "strings"

// What removing an app takes away beside the app itself. Its data stays
// (remove.go), but what was given to it here doesn't: installed again it
// finds its data, and asks for these again. The administrator reads them
// before they remove it, on the screen (appView.Ends) and in the question
// their agent's removal asks (manage.go), each only where the app has it.

// What an installed app was given, as appView.Ends names it.
const (
	endsAllowed   = "allowed"   // what people let it do as them
	endsLogins    = "logins"    // its outside logins
	endsSecrets   = "secrets"   // secrets, set addresses and people's credentials for outside services
	endsWebhooks  = "webhooks"  // its webhooks' secrets and what waits for them
	endsSchedules = "schedules" // who turned its set times on
	endsGuests    = "guests"    // the links its guests come by
	endsLinks     = "links"     // what it runs of other apps, and they of it
)

// ends is what removing an app takes away beside it, as its manifest asks
// for each.
func (manifest Manifest) ends() []string {
	network := manifest.Network
	if network == nil {
		network = &networkPart{}
	}
	secrets := len(manifest.Settings) > 0 || len(manifest.Credentials) > 0
	for _, entry := range network.Relay {
		secrets = secrets || len(entry.Secrets) > 0
	}
	given := []string{}
	for _, each := range []struct {
		name string
		has  bool
	}{
		{endsAllowed, !manifest.Uses.IsZero()}, {endsLogins, len(network.OAuth) > 0}, {endsSecrets, secrets},
		{endsWebhooks, len(manifest.Webhooks) > 0}, {endsSchedules, len(manifest.Schedules) > 0}, {endsGuests, manifest.Guests != nil},
		{endsLinks, len(manifest.Uses.Apps) > 0 || len(manifest.ForApps) > 0},
	} {
		if each.has {
			given = append(given, each.name)
		}
	}
	return given
}

// endsWords are those as an administrator is asked of them, by language,
// with the line that lists them.
var endsWords = map[string]map[string]string{
	"en": {"line": "These go, and are set up again if it’s installed again: %s", endsAllowed: "what people let it do", endsLogins: "external logins",
		endsSecrets: "secrets and credentials", endsWebhooks: "webhooks", endsSchedules: "set times", endsGuests: "invite links", endsLinks: "connections with other apps"},
	"ko": {"line": "사라져서 다시 설치하면 새로 해야 하는 것: %s", endsAllowed: "사람들이 준 허용", endsLogins: "외부 서비스 로그인",
		endsSecrets: "넣어 둔 비밀과 계정 정보", endsWebhooks: "웹훅", endsSchedules: "정해 둔 실행 시각", endsGuests: "초대 링크", endsLinks: "다른 앱과의 연결"},
}

// endsSaid is the line for what an app's removal takes away, "" for one that
// was given nothing.
func (manifest Manifest) endsSaid(language string) string {
	words, named := endsWords["en"], []string{}
	if strings.HasPrefix(language, "ko") {
		words = endsWords["ko"]
	}
	for _, each := range manifest.ends() {
		named = append(named, words[each])
	}
	if len(named) == 0 {
		return ""
	}
	return strings.Replace(words["line"], "%s", strings.Join(named, ", "), 1)
}
