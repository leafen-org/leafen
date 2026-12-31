package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/koreanparticles"
	"leafen.org/leafen/internal/meant"
)

// What else ends as a key's call disconnects an agent's connection, said to
// its person as they are asked: the same lines as the screen's question
// (web/src/components/settings/connectionLetIn.tsx).

// connectionEndingSaid is a connection about to be disconnected, by its
// name, and what it let in; the zero value says nothing.
type connectionEndingSaid struct {
	Name  string
	LetIn *mcpConnectionLetIn
}

// sayConnectionEnds has a key's call that still asks its person say what
// ends with the connection (askBeforeActing), and answers whether anything does.
func sayConnectionEnds(event *core.RequestEvent, connectionID, workspaceID string) (bool, error) {
	pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk)
	if !ok || pending.asked {
		return false, nil
	}
	letIn, err := connectionsLetIn(event.App, []string{connectionID}, "", workspaceID)
	if err != nil || letIn[connectionID] == nil {
		return false, err
	}
	name := ""
	if err := event.App.DB().NewQuery(`SELECT [[client_name]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Row(&name); err != nil {
		return false, err
	}
	pending.connectionEnds = connectionEndingSaid{Name: name, LetIn: letIn[connectionID]}
	return true, nil
}

// connectionEndsSaid is what the call still to be asked about says so.
func connectionEndsSaid(event *core.RequestEvent) connectionEndingSaid {
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok {
		return pending.connectionEnds
	}
	return connectionEndingSaid{}
}

// told is what the yes is to: with anything let in or gone since, the person
// is asked again.
func (said connectionEndingSaid) told() (string, error) {
	encoded, err := json.Marshal(said.LetIn)
	return string(encoded), err
}

var (
	letInAgentsAndLogins = mcpWords{"‘%s’이(가) 연결한 에이전트 %d개%s와 로그인 %d개도 함께 끊깁니다.", "This also ends %[2]s ‘%[1]s’ connected%[3]s and %[4]s."}
	letInAgentsAlone     = mcpWords{"‘%s’이(가) 연결한 에이전트 %d개%s도 함께 끊깁니다.", "This also ends %[2]s ‘%[1]s’ connected%[3]s."}
	letInLoginsAlone     = mcpWords{"‘%s’이(가) 허용한 로그인 %d개도 함께 끝납니다.", "This also ends %[2]s ‘%[1]s’ allowed."}
	letInTokens          = mcpWords{"‘%s’이(가) 만든 토큰과 앱 비밀번호 %d개도 함께 끊깁니다.", "It also ends %[2]s ‘%[1]s’ made."}
	letInStaying         = mcpWords{"‘%s’이(가) 허용한 로그인에서 연결한 에이전트 %d개%s는 남습니다. 모르는 것이면 따로 연결 해제하세요.",
		"%[2]s connected from a login ‘%[1]s’ allowed%[3]s %[4]s. If you don’t recognize %[5]s, disconnect it too."}
	letInStayingOthers = mcpWords{"‘%s’이(가) 허용한 로그인에서 만든 토큰, 앱 비밀번호, 로그인 %d개는 남습니다. 모르는 것이면 따로 지우세요.",
		"%[2]s made in a login ‘%[1]s’ allowed %[3]s. If you don’t recognize %[4]s, remove it too."}
)

// lines says it in the language.
func (said connectionEndingSaid) lines(language string) []string {
	if said.LetIn == nil {
		return nil
	}
	letIn, name, lines := said.LetIn, meant.Name(said.Name).In(language), []string{}
	agents, staying := letInNames(letIn.Agents, letIn.AgentCount, language), letInNames(letIn.StayingAgents, letIn.StayingAgentCount, language)
	if language == accountLanguageKo {
		switch {
		case letIn.AgentCount > 0 && letIn.Logins > 0:
			lines = append(lines, fmt.Sprintf(koreanparticles.After(name, letInAgentsAndLogins[0]), name, letIn.AgentCount, agents, letIn.Logins))
		case letIn.AgentCount > 0:
			lines = append(lines, fmt.Sprintf(koreanparticles.After(name, letInAgentsAlone[0]), name, letIn.AgentCount, agents))
		case letIn.Logins > 0:
			lines = append(lines, fmt.Sprintf(koreanparticles.After(name, letInLoginsAlone[0]), name, letIn.Logins))
		}
		if letIn.Tokens > 0 {
			lines = append(lines, fmt.Sprintf(koreanparticles.After(name, letInTokens[0]), name, letIn.Tokens))
		}
		if letIn.StayingAgentCount > 0 {
			lines = append(lines, fmt.Sprintf(koreanparticles.After(name, letInStaying[0]), name, letIn.StayingAgentCount, staying))
		}
		if letIn.StayingOthers > 0 {
			lines = append(lines, fmt.Sprintf(koreanparticles.After(name, letInStayingOthers[0]), name, letIn.StayingOthers))
		}
		return lines
	}
	stays := func(count int) (string, string) {
		if count == 1 {
			return "stays", "it"
		}
		return "stay", "one"
	}
	switch {
	case letIn.AgentCount > 0 && letIn.Logins > 0:
		lines = append(lines, fmt.Sprintf(letInAgentsAndLogins[1], name, letInCounted(letIn.AgentCount, "agent", "agents"), agents, letInCounted(letIn.Logins, "login", "logins")))
	case letIn.AgentCount > 0:
		lines = append(lines, fmt.Sprintf(letInAgentsAlone[1], name, letInCounted(letIn.AgentCount, "agent", "agents"), agents))
	case letIn.Logins > 0:
		lines = append(lines, fmt.Sprintf(letInLoginsAlone[1], name, letInCounted(letIn.Logins, "login", "logins")))
	}
	if letIn.Tokens > 0 {
		lines = append(lines, fmt.Sprintf(letInTokens[1], name, letInCounted(letIn.Tokens, "token or app password", "tokens or app passwords")))
	}
	if count := letIn.StayingAgentCount; count > 0 {
		stay, which := stays(count)
		lines = append(lines, fmt.Sprintf(letInStaying[1], name, letInCounted(count, "agent", "agents"), staying, stay, which))
	}
	if count := letIn.StayingOthers; count > 0 {
		stay, which := stays(count)
		lines = append(lines, fmt.Sprintf(letInStayingOthers[1], name, letInCounted(count, "token, app password, or login", "tokens, app passwords, and logins"), stay, which))
	}
	return lines
}

// letInNames is the agents named in brackets and how many more there are.
func letInNames(names []string, count int, language string) string {
	if len(names) == 0 {
		return ""
	}
	shown := make([]string, 0, len(names))
	for _, name := range names {
		shown = append(shown, meant.Name(name).In(language))
	}
	listed, more := strings.Join(shown, ", "), count-len(names)
	switch {
	case language == accountLanguageKo && more > 0:
		return fmt.Sprintf("(%s 외 %d개)", listed, more)
	case language == accountLanguageKo:
		return "(" + listed + ")"
	case more > 0:
		return fmt.Sprintf(" (%s, and %d more)", listed, more)
	}
	return " (" + listed + ")"
}

func letInCounted(count int, one, several string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, several)
}
