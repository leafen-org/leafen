package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/nothingdone"
	"leafen.org/leafen/internal/outbound"
)

// The line Leafen itself sends to a webhook as someone gives it to an app,
// where its host doesn't say whose it is: a chat service has everyone's
// webhooks at one host, so whoever made the app could have a person enter one
// of its own — "paste this" —, and the window's host would look right. The
// line comes to the channel the person meant or it doesn't, and says who
// added it to those who read there. At any other host the host tells, and a
// line of Leafen's could set someone's automation going.

// chatHook is how a chat service's webhooks are told, by their hosts, and what is sent there to say a line.
type chatHook struct {
	hosts []string
	says  func(line string) any
}

// asText is a line as the field of that name.
func asText(field string) func(string) any {
	return func(line string) any { return map[string]string{field: line} }
}

// chatHooks are the services whose webhooks all have the same host, or one of
// the service's choosing. A host that starts with a dot is any under it.
var chatHooks = []chatHook{
	{[]string{"hooks.slack.com", "hooks.slack-gov.com"}, func(line string) any {
		// It reads "&" as the start of a sign.
		return map[string]string{"text": strings.ReplaceAll(line, "&", "&amp;")}
	}},
	{[]string{"discord.com", "discordapp.com", ".discord.com", ".discordapp.com"}, func(line string) any {
		return map[string]any{"content": line, "allowed_mentions": map[string]any{"parse": []string{}}}
	}},
	{[]string{"chat.googleapis.com"}, asText("text")},
	{[]string{".webhook.office.com", "outlook.office.com", ".logic.azure.com", ".api.powerplatform.com"}, func(line string) any {
		card := map[string]any{"type": "AdaptiveCard", "version": "1.4", "$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
			"body": []any{map[string]any{"type": "TextBlock", "text": line, "wrap": true}}}
		return map[string]any{"type": "message", "attachments": []any{map[string]any{"contentType": "application/vnd.microsoft.card.adaptive", "content": card}}}
	}},
}

// chatOf is the chat service a host is of, false for any other host.
func chatOf(host string) (chatHook, bool) {
	for _, chat := range chatHooks {
		for _, each := range chat.hosts {
			if host == each || strings.HasPrefix(each, ".") && strings.HasSuffix(host, each) {
				return chat, true
			}
		}
	}
	return chatHook{}, false
}

var hookGreeting = worded{"“%s” sends messages here from now on. %s added it in Leafen.", "‘%s’의 알림이 여기로 옵니다. %s님이 리펜에서 추가했습니다."}

// unmarked is a name as a chat shows it as it is: none of the signs one reads
// as a mention, a link or a look.
func unmarked(name string) string {
	return unlinked(strings.NewReplacer("<", "‹", ">", "›", "[", "(", "]", ")", "`", "'", "*", "∗", "_", "＿", "~", "∼", "|", "¦", "@", "＠").Replace(oneLine(name)))
}

// greet says at a chat's webhook which app sends there and who added it, and
// refused is why it wasn't said, by which the address isn't kept: said is false
// for a host that needs no such line.
func (service *Service) greet(ctx context.Context, app *installed, identity account.Identity, address, host string) (said bool, refused *account.AppRefusal) {
	chat, known := chatOf(host)
	if !known {
		return false, nil
	}
	language := service.language(ctx, identity.UserID)
	name := identity.Name
	if found, err := service.accountsNamed(ctx, []string{identity.UserID}); err == nil {
		if who, there := found[identity.UserID]; there {
			name = goesBy(who)
		}
	}
	body, _ := json.Marshal(chat.says(hookGreeting.with(language, unmarked(app.manifest.NameIn(language)), unmarked(name))))
	nothingdone.Did(ctx)
	answered, record, err := outbound.SendHook(ctx, service.hookCall(ctx, performance{app: app, person: identity}, host+" "+identity.UserID), address, body)
	if errors.Is(err, errLeavingRefused) {
		record.Outcome = "dlp"
	}
	service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, identity, record)
	switch {
	case errors.Is(err, errLeavingRefused):
		return false, hookNo("hook_address_rules", "The organization's data rules keep the line Leafen sends there from leaving, so nothing was added.")
	case errors.Is(err, errRelayLimited):
		return false, hookNo("hook_address_often", "Too much was sent for this app just now; try again in a minute.")
	case err != nil && !errors.Is(err, errRelayFailed) && !errors.Is(err, errRelayDenied):
		return false, &account.AppRefusal{Status: http.StatusInternalServerError, Body: refusalBody("hook_address_unsaved", "The webhook wasn't saved.")}
	case err != nil || !answered.Taken():
		return false, hookNo("hook_address_refused", "The other service didn't take the line Leafen sends there first, so nothing was added: check that the whole address is there.")
	}
	return true, nil
}
