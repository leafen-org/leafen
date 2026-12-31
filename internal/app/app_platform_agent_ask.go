//go:build !leafen_noapps

package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent's call to an app's tool that needs approval asks its person
// inside their conversation with the agent (person_ask.go), never through a
// Leafen page: the agent asks them and passes
// the yes on with the request's id. The question says which tool of which
// app, the input as the app's fields, and whether it changes things outside
// Leafen. Where the administrator oversees the organization's apps every
// tool asks, answered the same way (the setting that
// took only the program's own form answer went with the forms).

// appApprovalRequests are one call's requests in leafen_action_approvals,
// as the asking boundary keeps them (personAskRequests): bound to the
// connection, the person, the app, the tool and that input.
type appApprovalRequests struct {
	app       core.App
	usable    usableApp
	action    appManifestAction
	authority mcpAuthority
	inputHash string
	input     []byte
}

func (requests appApprovalRequests) params(extra dbx.Params) dbx.Params {
	params := dbx.Params{"install": requests.usable.Install.ID, "action": requests.action.Key, "person": requests.authority.owner(),
		"connection": requests.authority.ConnectionID, "input": requests.inputHash, "now": time.Now().UnixMilli()}
	for key, value := range extra {
		params[key] = value
	}
	return params
}

const appApprovalRequestMatch = `[[install_id]] = {:install} AND [[action]] = {:action} AND [[person_id]] = {:person}
	AND [[connection_id]] = {:connection} AND [[input_hash]] = {:input}`

func (requests appApprovalRequests) waiting() (string, int64, error) {
	found := struct {
		ID        string `db:"id"`
		ExpiresAt int64  `db:"expires_at"`
	}{}
	err := requests.app.DB().NewQuery(`SELECT [[id]], [[expires_at]] FROM {{leafen_action_approvals}}
		WHERE ` + appApprovalRequestMatch + ` AND [[status]] = 'pending' AND [[expires_at]] > {:now}
		ORDER BY [[created]] DESC LIMIT 1`).Bind(requests.params(nil)).One(&found)
	if err == nil {
		return found.ID, found.ExpiresAt, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", 0, err
	}
	pending, err := requestAgentApproval(requests.app, requests.usable, requests.action, requests.authority, requests.inputHash, requests.input)
	return pending.ApprovalID, pending.ExpiresAt, err
}

func (requests appApprovalRequests) status(id string) string {
	found := struct {
		Status    string `db:"status"`
		ExpiresAt int64  `db:"expires_at"`
	}{}
	// dropped read: words of a status only; unread, none is told
	if err := requests.app.DB().NewQuery(`SELECT [[status]], [[expires_at]] FROM {{leafen_action_approvals}}
		WHERE [[id]] = {:id} AND ` + appApprovalRequestMatch).Bind(requests.params(dbx.Params{"id": id})).One(&found); err != nil {
		return ""
	}
	switch found.Status {
	case "declined", "used":
		return found.Status
	case "pending", "approved":
		// A yes not spent within the day runs out with the request.
		if found.ExpiresAt > time.Now().UnixMilli() {
			return found.Status
		}
	}
	return ""
}

// decide keeps the yes the agent passed on from the conversation.
func (requests appApprovalRequests) decide(id string, yes, forHour, _ bool) error {
	_, err := decideAgentApproval(requests.app, id, requests.authority.owner(), yes, forHour, "conversation")
	if errors.Is(err, errAgentApprovalNotWaiting) {
		return fmt.Errorf("%w: the request ran out; call without approval to ask again", errMCPToolInvalid)
	}
	return err
}

func (requests appApprovalRequests) spend(id string) error {
	result, err := requests.app.DB().NewQuery(`UPDATE {{leafen_action_approvals}} SET [[status]] = 'used', [[used_at]] = {:now}
		WHERE [[id]] = {:id} AND [[status]] = 'approved' AND ` + appApprovalRequestMatch).Bind(requests.params(dbx.Params{"id": id})).Execute()
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return fmt.Errorf("%w: this yes was used; call without approval to ask again", errMCPToolInvalid)
	}
	return nil
}

// askAppAgentAction asks the agent's person before an action that asks
// (asksBeforeOthersRun, or any action where the administrator oversees the
// organization), however the agent runs it: nil means it may run — it doesn't
// ask, their hour for this connection still runs, or approval is their yes,
// now spent — else the call's answer, declined or the question still waiting.
// passOn tells the agent how to pass a yes on, naming the request's id.
func askAppAgentAction(ctx context.Context, app core.App, usable usableApp, action appManifestAction, authority mcpAuthority, input []byte,
	approval, passOn string) (*appAgentCallOutput, error) {
	if goings, err := appActionGoes(app, usable.Install, usable.Manifest, action, input); err != nil {
		return nil, err
	} else if err := toolGoesOutside(ctx, app, authority, goings...); err != nil {
		return nil, err
	}
	action.RequiresApproval = action.asksBeforeOthersRun()
	required, err := appApprovalRequired(app, usable.Install, action, authority.owner(), authority.ConnectionID, usable.TenancyKey)
	if err != nil || !required {
		return nil, err
	}
	digest := sha256.Sum256(input)
	ask := appAgentAsk(app, usable, action, authority, input)
	outcome, err := askPerson(appApprovalRequests{app: app, usable: usable, action: action, authority: authority,
		inputHash: hex.EncodeToString(digest[:]), input: input}, personAskCall{PassedOn: approval}, ask)
	switch {
	case err != nil:
		return nil, err
	case outcome.Declined:
		return &appAgentCallOutput{Status: "declined"}, nil
	case outcome.Proceed:
		return nil, nil
	}
	message := personAskConversation(ask, fmt.Sprintf(passOn, outcome.ID))
	return &appAgentCallOutput{Status: "approval_pending",
		Approval: &appAgentPending{ApprovalID: outcome.ID, ExpiresAt: outcome.ExpiresAt, Ask: ask, Message: message}}, nil
}

var (
	appAgentAskRun  = mcpWords{"에이전트가 %s 플러그인의 “%s” 도구를 쓰려고 합니다.", "An agent wants to use “%[2]s” of the %[1]s plugin."}
	appAgentAskAsks = mcpWords{"이 도구는 실행하기 전에 묻도록 되어 있습니다.", "This tool asks before it runs."}
	// The marks a person reads in Leafen's own approval window for the same
	// action (appHost.approvalImportant and approvalExternal in the web app's
	// common words), said of a tool: one mark, the same words wherever it is
	// asked.
	appAgentAskHigh     = mcpWords{"플러그인이 중요하다고 표시한 도구입니다.", "The plugin marks this tool as important."}
	appAgentAskOutside  = mcpWords{"이 도구는 리펜 밖에 영향을 줄 수 있습니다(메일 보내기 등).", "This tool can affect things outside Leafen, such as sending mail."}
	appAgentAskOverseen = mcpWords{"이 조직의 관리자가 페이지 플러그인의 모든 작업을 사람이 허용하도록 했습니다.",
		"This organization’s administrator has a person allow every action of its page plugins."}
	appAgentAskForHour = mcpServiceAskForHour
)

// appAgentAsk is the question for an app's tool, in the person's language:
// which tool of which app, its input as the app's fields, and what a yes
// lets happen.
func appAgentAsk(app core.App, usable usableApp, action appManifestAction, authority mcpAuthority, input []byte) personAsk {
	overseen := appOverseen(app, usable.TenancyKey)
	language, err := serverTextLanguage(app, authority.owner(), nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	inLanguage := func(text map[string]string, fallback string) string {
		if value := strings.TrimSpace(text[language]); value != "" {
			return appOneLine(value, 80)
		}
		return appOneLine(fallback, 80)
	}
	lines := []string{fmt.Sprintf(appAgentAskRun.in(language), inLanguage(usable.Manifest.Name, appAgentName(usable.Manifest.Name, usable.Install.Slug)),
		inLanguage(action.Name, appAgentName(action.Name, action.Key)))}
	fields := appApprovalFields(app, usable.Install.ID, action, input, usable.TenancyKey, authority.owner())
	for _, field := range fields {
		value := field.Value
		if field.Kind == "page" {
			value = appApprovalPageWords(value, language)
		}
		lines = append(lines, inLanguage(field.Labels, field.Label)+": "+saidWhole(value))
	}
	effects := []string{}
	if overseen {
		effects = append(effects, appAgentAskOverseen.in(language))
	} else if action.Risk == "high" {
		effects = append(effects, appAgentAskHigh.in(language))
	}
	if action.ExternalEffect {
		effects = append(effects, appAgentAskOutside.in(language))
	}
	if len(effects) == 0 {
		effects = append(effects, appAgentAskAsks.in(language))
	}
	ask := personAsk{Question: strings.Join(lines, "\n"), Effect: strings.Join(effects, " "), Language: language}
	// The fields read the input; the input as sent goes only without them.
	if len(fields) == 0 {
		ask.Input = string(input)
	}
	if appApprovalHourAllowed(app, usable.TenancyKey, authority.ConnectionID) {
		ask.ForHour = appAgentAskForHour.in(language)
	}
	return ask
}

// appAgentName is an app's or an action's name for a person, in English
// where the maker gave it.
func appAgentName(name map[string]string, key string) string {
	if text := appEnglish(name); text != "" {
		return text
	}
	return key
}

// reachesOutside says whether the app's own work reaches anywhere outside.
func (manifest appManifest) reachesOutside() bool {
	return len(manifest.Network.Direct)+len(manifest.Network.Relay)+len(manifest.Network.Sockets)+len(manifest.Network.OAuth) > 0
}

// madePasswordHeld says whose agent's an app password is, and whether it is
// refused at an installed app that reaches outside: the agent's own call of it
// is asked about (askAppAgentAction).
func madePasswordHeld(app core.App, person appEndpointPerson, manifest appManifest) (madeWay, bool, error) {
	way, err := madeWayOfPassword(app, appPasswordsTable, person.PasswordID, person.UserID)
	if err != nil || way.Agent == "" || !manifest.reachesOutside() {
		return way, false, err
	}
	_, holds, err := outsideReadOf(app, way.Agent)
	return way, holds, err
}
