package appdoc

import "testing"

func TestRead(t *testing.T) {
	manifest, problems := Read(`
display_information:
  name: Deploys   # what it is called
  long_description: >-
    Says when something
    is out.
features:
  bot_user: {display_name: deploys, always_online: true}
  slash_commands:
    - command: /deploy
      url: https://example.com/slash
      description: "Ship: it"
oauth_config:
  scopes:
    bot: [commands, chat:write, app_mentions:read]
settings:
  event_subscriptions:
    request_url: https://example.com/events
    bot_events:
      - app_mention
`)
	if len(problems) != 0 {
		t.Fatalf("a good manifest: %v", problems)
	}
	if manifest.Display.Name != "Deploys" || manifest.Display.LongDescription != "Says when something is out." || !manifest.Features.Bot.Always ||
		manifest.Features.Commands[0].Description != "Ship: it" || manifest.OAuth.Scopes.Bot[1] != "chat:write" {
		t.Fatalf("as read: %+v", manifest)
	}
	if bot, user := manifest.Hears("app_mention"); !bot || user {
		t.Fatal("what it is told of")
	}
	for text, pointer := range map[string]string{
		`{"display_information":{}}`: "/display_information/name",
		`{"display_information":{"name":"A"},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`:                                             "/features/bot_user",
		`{"display_information":{"name":"A"},"features":{"bot_user":{"display_name":"a"}},"oauth_config":{"scopes":{"bot":["no:such"]}}}`:   "/oauth_config/scopes/bot/0",
		`{"display_information":{"name":"A"},"features":{"slash_commands":[{"command":"deploy","url":"https://a.b/c","description":"d"}]}}`: "/features/slash_commands/0/command",
		`{"display_information":{"name":"A"},"settings":{"event_subscriptions":{"bot_events":["app_mention"]}}}`:                            "/settings/event_subscriptions",
		`{"display_information":{"name":3}}`: "/display_information/name",
	} {
		if _, problems := Read(text); len(problems) == 0 || problems[0].Pointer != pointer {
			t.Errorf("%s: %v, not at %s", text, problems, pointer)
		}
	}
}
