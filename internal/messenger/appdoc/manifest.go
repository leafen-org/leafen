// Package appdoc is an app as its manifest says it, the same as Slack's app
// manifests: what it is called, what it offers people, what it may do and
// what it is told of. A manifest written for Slack is taken as it is.
package appdoc

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Manifest is what an app says of itself.
type Manifest struct {
	Metadata struct {
		Major int `json:"major_version,omitempty"`
		Minor int `json:"minor_version,omitempty"`
	} `json:"_metadata,omitzero"`
	Display  Display  `json:"display_information"`
	Features Features `json:"features,omitzero"`
	OAuth    OAuth    `json:"oauth_config,omitzero"`
	// Settings are written whole, each switch on or off, as Slack exports them.
	Settings Settings `json:"settings"`
	// Functions are the steps it does in people's workflows, by callback_id.
	Functions map[string]Function `json:"functions,omitempty"`
	// Datastores are the tables of items a server-run app keeps, by name.
	Datastores map[string]Datastore `json:"datastores,omitempty"`
	// Workflows are those it brings, by callback_id.
	Workflows map[string]Workflow `json:"workflows,omitempty"`
	// External are the services outside it signs people in to.
	External ExternalAuth `json:"external_auth_providers,omitzero"`
	// Types are kinds of values of its own, by name, as it wrote them.
	Types map[string]json.RawMessage `json:"types,omitempty"`
	// Outgoing are the domains a server-run app's functions reach.
	Outgoing []string `json:"outgoing_domains,omitempty"`
}

// Display is what people see of it.
type Display struct {
	Name            string `json:"name"`
	Description     string `json:"description,omitempty"`
	LongDescription string `json:"long_description,omitempty"`
	BackgroundColor string `json:"background_color,omitempty"`
}

// Features are what it has in the messenger.
type Features struct {
	AppHome struct {
		Home     bool `json:"home_tab_enabled,omitempty"`
		Messages bool `json:"messages_tab_enabled,omitempty"`
		ReadOnly bool `json:"messages_tab_read_only_enabled,omitempty"`
		// Tasks is an agent's Tasks tab, on unless said off.
		Tasks *bool `json:"agent_tasks_enabled,omitempty"`
	} `json:"app_home,omitzero"`
	Bot struct {
		Name string `json:"display_name,omitempty"`
		// Always is on unless the manifest says off, as Slack makes a bot (Read).
		Always bool `json:"always_online"`
	} `json:"bot_user,omitzero"`
	Shortcuts []Shortcut `json:"shortcuts,omitempty"`
	Commands  []Command  `json:"slash_commands,omitempty"`
	Unfurls   []string   `json:"unfurl_domains,omitempty"`
	// Assistant makes it an app one talks with: each conversation with it is
	// a thread of its own.
	Assistant *Assistant `json:"assistant_view,omitempty"`
	// Agent is Slack's agent messaging, assistant_view's successor: what the
	// agent says of itself in its Messages tab, what it offers to be asked
	// and the actions it lists.
	Agent *Agent `json:"agent_view,omitempty"`
	// CodeChannels has the app work in code channels (agents.conversations.*):
	// told of its mentions, its channel commands sent to an address.
	CodeChannels *CodeChannels `json:"code_channels,omitempty"`
	// UserConnections is Slack's standardized sign-in: people connect to the
	// app's own service from Slack, at the hosts it names.
	UserConnections *UserConnections `json:"user_connections,omitempty"`
	// RichPreviews are its Work Object previews (previews.go).
	RichPreviews *RichPreviews `json:"rich_previews,omitempty"`
}

// Agent is an agent's Messages tab, as Slack's agent_view.
type Agent struct {
	Description string        `json:"agent_description,omitempty"`
	Prompts     []Prompt      `json:"suggested_prompts"`
	Actions     []AgentAction `json:"actions,omitempty"`
}

// MarshalJSON writes an agent's prompts as a list even when it offers none,
// as Slack's manifest has them from the moment the agent is switched on.
func (agent Agent) MarshalJSON() ([]byte, error) {
	type plain Agent
	if agent.Prompts == nil {
		agent.Prompts = []Prompt{}
	}
	return json.Marshal(plain(agent))
}

// AgentAction is something an agent lists it does.
type AgentAction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// CodeChannels is whether an app works in code channels, and where their
// commands go.
type CodeChannels struct {
	Enabled       bool   `json:"enabled"`
	CommandsURL   string `json:"slash_command_url,omitempty"`
	QuietMentions *bool  `json:"suppress_mention_ephemeral,omitempty"`
}

// UserConnections is whether people connect to an app's service from Slack,
// and the hosts its sign-in addresses may be at (each with its subdomains).
type UserConnections struct {
	Enabled bool     `json:"is_enabled"`
	Hosts   []string `json:"auth_hosts,omitempty"`
}

// Assistant is what an app one talks with says of itself there, and what it
// offers to be asked first.
type Assistant struct {
	Description string   `json:"assistant_description"`
	Prompts     []Prompt `json:"suggested_prompts,omitempty"`
}

// Prompt is something to ask, by a short name.
type Prompt struct {
	Title   string `json:"title"`
	Message string `json:"message"`
}

// Shortcut is an entry in the shortcuts' menu ("global") or a message's.
type Shortcut struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Callback    string `json:"callback_id"`
	Description string `json:"description,omitempty"`
}

// Command is a slash command.
type Command struct {
	Command     string `json:"command"`
	URL         string `json:"url,omitempty"`
	Description string `json:"description"`
	UsageHint   string `json:"usage_hint,omitempty"`
	Escapes     bool   `json:"should_escape,omitempty"`
}

// OAuth is what it asks for, and where it is installed from.
type OAuth struct {
	Redirects []string `json:"redirect_urls,omitempty"`
	Scopes    struct {
		Bot  []string `json:"bot,omitempty"`
		User []string `json:"user,omitempty"`
		// BotOptional and UserOptional are those of them one installing it
		// may leave out.
		BotOptional  []string `json:"bot_optional,omitempty"`
		UserOptional []string `json:"user_optional,omitempty"`
	} `json:"scopes,omitzero"`
	// PKCE says it signs people in with a code challenge, as an app sent
	// back to an address of its own scheme must.
	PKCE bool `json:"pkce_enabled"`
}

// Settings are what it is told of and where.
type Settings struct {
	Events struct {
		URL  string   `json:"request_url,omitempty"`
		Bot  []string `json:"bot_events,omitempty"`
		User []string `json:"user_events,omitempty"`
		// Metadata are the messages' metadata it hears of, by the app that
		// put it and its event_type ("*" any, of one of the two).
		Metadata []MetadataSubscription `json:"metadata_subscriptions,omitempty"`
	} `json:"event_subscriptions,omitzero"`
	Interactivity struct {
		Enabled bool   `json:"is_enabled,omitempty"`
		URL     string `json:"request_url,omitempty"`
		Options string `json:"message_menu_options_url,omitempty"`
	} `json:"interactivity,omitzero"`
	OrgDeploy bool `json:"org_deploy_enabled"`
	Socket    bool `json:"socket_mode_enabled"`
	// MCP lets the people who authorize it reach the messenger's MCP server
	// with its tokens (slack_mcp.go), as Slack's is_mcp_enabled.
	MCP bool `json:"is_mcp_enabled"`
	// Rotation has its tokens expire in twelve hours, refreshed by a
	// refresh token (Slack's token rotation).
	Rotation bool `json:"token_rotation_enabled"`
	// AppTokenRotation has its app-level tokens expire, as Slack's.
	AppTokenRotation bool `json:"app_level_token_rotation_enabled"`
	// Runtime is where its functions run (RuntimeRemote, RuntimeServer).
	Runtime string `json:"function_runtime,omitempty"`
}

// MetadataSubscription is one kind of message metadata an app hears of.
type MetadataSubscription struct {
	App  string `json:"app_id"`
	Type string `json:"event_type"`
}

// HearsMetadata says whether it hears of metadata of a type an app put:
// either may be named "*", any.
func (manifest Manifest) HearsMetadata(app, kind string) bool {
	for _, one := range manifest.Settings.Events.Metadata {
		if (one.App == "*" || one.App == app) && (one.Type == "*" || one.Type == kind) {
			return true
		}
	}
	return false
}

// Problem is something wrong with a manifest, at a place in it, as Slack's
// apps.manifest methods say it.
type Problem struct {
	Message string `json:"message"`
	Pointer string `json:"pointer"`
	// Code names the kind of what is wrong, for the few the Web API names.
	Code string `json:"code,omitempty"`
	// Line is where a manifest that can't be read stops, counted from 1; 0 for
	// what its pointer finds.
	Line int `json:"line,omitempty"`
}

// The most of a manifest's things, as Slack's.
const (
	MostName      = 35
	MostAbout     = 140
	MostBotName   = 80
	MostCommands  = 50
	MostShortcuts = 10
	MostEvents    = 100
	MostScopes    = 255
	MostRedirects = 1000
)

var commandName = regexp.MustCompile(`^/[^\s/]{1,31}$`)

// Read reads a manifest written in JSON or YAML and says what is wrong
// with it.
func Read(text string) (Manifest, []Problem) {
	manifest := Manifest{}
	above := strings.Count(text[:len(text)-len(strings.TrimLeftFunc(text, unicode.IsSpace))], "\n")
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "{") {
		converted, err := fromYAML(text)
		if err != nil {
			return manifest, []Problem{{Message: err.Error(), Pointer: "/", Line: yamlLine(err, above)}}
		}
		text = converted
	}
	if err := json.Unmarshal([]byte(text), &manifest); err != nil {
		problem := Problem{Message: "Must be a manifest: " + err.Error(), Pointer: "/"}
		switch wrong := err.(type) {
		case *json.UnmarshalTypeError:
			problem.Pointer += strings.ReplaceAll(wrong.Field, ".", "/")
		case *json.SyntaxError:
			problem.Line = above + 1 + strings.Count(text[:min(int(wrong.Offset), len(text))], "\n")
		}
		return manifest, []Problem{problem}
	}
	// A bot is always shown online unless the manifest says it isn't, as
	// Slack makes one of a manifest that doesn't say.
	said := struct {
		Features struct {
			Bot map[string]json.RawMessage `json:"bot_user"`
		} `json:"features"`
	}{}
	if json.Unmarshal([]byte(text), &said) == nil && said.Features.Bot != nil && said.Features.Bot["always_online"] == nil {
		manifest.Features.Bot.Always = true
	}
	return manifest, manifest.Check()
}

// Check says what is wrong with a manifest.
func (manifest Manifest) Check() []Problem {
	problems := []Problem{}
	wrong := func(pointer, format string, args ...any) {
		problems = append(problems, Problem{Message: fmt.Sprintf(format, args...), Pointer: pointer})
	}
	address := func(pointer, given string) {
		if given == "" {
			return
		}
		at, err := url.Parse(given)
		if err != nil || at.Scheme != "https" && at.Scheme != "http" || at.Host == "" {
			wrong(pointer, "Must be a web address")
		}
	}
	name := strings.TrimSpace(manifest.Display.Name)
	if name == "" {
		wrong("/display_information/name", "Missing required field `name`")
	} else if utf8.RuneCountInString(name) > MostName {
		wrong("/display_information/name", "Must be at most %d characters", MostName)
	}
	if utf8.RuneCountInString(manifest.Display.Description) > MostAbout {
		wrong("/display_information/description", "Must be at most %d characters", MostAbout)
	}
	if bot := manifest.Features.Bot.Name; bot != "" {
		if utf8.RuneCountInString(bot) > MostBotName {
			wrong("/features/bot_user/display_name", "Must be at most %d characters", MostBotName)
		}
		for _, problem := range botNameProblems(bot) {
			wrong("/features/bot_user/display_name", "%s", problem)
		}
	}
	if manifest.Features.Bot.Name == "" && len(manifest.OAuth.Scopes.Bot) > 0 {
		wrong("/features/bot_user", "An app with bot scopes has a bot user")
	}
	// A bot asks for something its bot may do, as Slack refuses one without.
	if (manifest.Features.Bot.Name != "" || manifest.Features.Bot.Always) && len(manifest.OAuth.Scopes.Bot) == 0 {
		wrong("/features/bot_user", "Bot user requires bot scope")
	}
	if len(manifest.Features.Commands) > MostCommands {
		wrong("/features/slash_commands", "At most %d", MostCommands)
	}
	seen := map[string]bool{}
	for at, command := range manifest.Features.Commands {
		place := fmt.Sprintf("/features/slash_commands/%d", at)
		if !commandName.MatchString(command.Command) || command.Command != strings.ToLower(command.Command) {
			wrong(place+"/command", "Must be a / and a word in lowercase")
		}
		if seen[command.Command] {
			wrong(place+"/command", "Named twice")
		}
		seen[command.Command] = true
		if command.URL == "" && !manifest.Settings.Socket {
			wrong(place+"/url", "Must be there unless Socket Mode is on")
		}
		address(place+"/url", command.URL)
	}
	if len(manifest.Features.Shortcuts) > MostShortcuts {
		wrong("/features/shortcuts", "At most %d", MostShortcuts)
	}
	callbacks := map[string]bool{}
	for at, shortcut := range manifest.Features.Shortcuts {
		place := fmt.Sprintf("/features/shortcuts/%d", at)
		if shortcut.Name == "" || shortcut.Callback == "" || callbacks[shortcut.Callback] {
			wrong(place, "Must have a name and a callback_id of its own")
		}
		callbacks[shortcut.Callback] = true
		if shortcut.Type != "global" && shortcut.Type != "message" {
			wrong(place+"/type", "Must be `global` or `message`")
		}
	}
	if len(manifest.OAuth.Redirects) > MostRedirects {
		wrong("/oauth_config/redirect_urls", "At most %d", MostRedirects)
	}
	// Those it can't send people back to are named together, as Slack's.
	invalid := []string{}
	for _, redirect := range manifest.OAuth.Redirects {
		if !RedirectAllowed(redirect, manifest.OAuth.PKCE) {
			invalid = append(invalid, redirect)
		}
	}
	if len(invalid) > 0 {
		wrong("/oauth_config/redirect_urls", "Invalid redirect URLs `%s`", strings.Join(invalid, ",")) // screen words: another service's (Slack's manifest error)
	}
	for kind, scopes := range map[string][]string{"bot": manifest.OAuth.Scopes.Bot, "user": manifest.OAuth.Scopes.User} {
		if len(scopes) > MostScopes {
			wrong("/oauth_config/scopes/"+kind, "At most %d", MostScopes)
		}
		for at, scope := range scopes {
			if !known(kind, scope) {
				wrong(fmt.Sprintf("/oauth_config/scopes/%s/%d", kind, at), "Illegal %s scope found `%s`", kind, scope)
			}
		}
	}
	events := manifest.Settings.Events
	for kind, list := range map[string][]string{"bot_events": events.Bot, "user_events": events.User} {
		if len(list) > MostEvents {
			wrong("/settings/event_subscriptions/"+kind, "At most %d", MostEvents)
		}
	}
	manifest.checkEventScopes(wrong)
	// Standardized sign-in needs both its events, as Slack won't save it without.
	if connections := manifest.Features.UserConnections; connections != nil && connections.Enabled &&
		(!slices.Contains(events.Bot, "user_connection") || !slices.Contains(events.Bot, "user_connection_status_requested")) {
		wrong("/features/user_connections", "user_connection and user_connection_status_requested must be in /settings/event_subscriptions/bot_events")
	}
	if agent := manifest.Features.Agent; agent != nil {
		// It is an agent from the moment its switch is on, as Slack saves it:
		// what it says of itself may come later.
		if utf8.RuneCountInString(agent.Description) > 300 {
			wrong("/features/agent_view/agent_description", "Must be 300 characters or fewer")
		}
		if len(agent.Prompts) > 4 {
			wrong("/features/agent_view/suggested_prompts", "At most 4")
		}
		if manifest.Features.Assistant != nil {
			wrong("/features/assistant_view", "An app with agent_view can't also have assistant_view")
		}
	}
	if code := manifest.Features.CodeChannels; code != nil {
		address("/features/code_channels/slash_command_url", code.CommandsURL)
	}
	if len(events.Bot)+len(events.User) > 0 && events.URL == "" && !manifest.Settings.Socket {
		wrong("/settings/event_subscriptions", "Event Subscription requires either Request URL or Socket Mode Enabled")
	}
	address("/settings/event_subscriptions/request_url", events.URL)
	if manifest.Settings.Interactivity.Enabled && manifest.Settings.Interactivity.URL == "" && !manifest.Settings.Socket {
		wrong("/settings/interactivity", "Interactivity requires either Request URL or Socket Mode Enabled")
	}
	address("/settings/interactivity/request_url", manifest.Settings.Interactivity.URL)
	address("/settings/interactivity/message_menu_options_url", manifest.Settings.Interactivity.Options)
	manifest.checkFunctions(wrong)
	manifest.checkDatastores(wrong)
	manifest.checkWorkflows(wrong, func(pointer, format string, args ...any) {
		// Said once for a workflow's steps of the same function.
		if one := (Problem{Message: fmt.Sprintf(format, args...), Pointer: pointer, Code: MissingBuiltinScopes}); !slices.Contains(problems, one) {
			problems = append(problems, one)
		}
	})
	manifest.checkExternalAuth(wrong)
	return problems
}

// BotName is what its bot is called: its own name, else the app's.
func (manifest Manifest) BotName() string {
	if manifest.Features.Bot.Name != "" {
		return manifest.Features.Bot.Name
	}
	return manifest.Display.Name
}

// Hears says whether the app is told of an event: by its bot, or for the
// people it acts for.
func (manifest Manifest) Hears(event string) (bot, user bool) {
	return slices.Contains(manifest.Settings.Events.Bot, event), slices.Contains(manifest.Settings.Events.User, event)
}
