package app

import (
	"context"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// An agent comes by more than its connection's key: a browser's login it
// allowed, a personal access token, an internal connection's token and an app
// password it made or was given, and what was made on the screen of such a
// login. It is the same agent, so the rule of what it read from outside
// (mcp_outside_words.go) is one whatever it comes by: what is read by one of
// these its connection has read, and for a day after its connection read what
// came from outside, one of these sends nothing outside. There is no one to
// ask by them — a program holds a token, and who sits at a browser an agent
// logged in the server can't know —, so the request is refused, and its
// answer says which two ways do it: the agent's own connection, where its
// person is asked, or a login or key of the person's own.
//
// Each door that lets one in says so once (comeByMadeWay); from there every
// place that asks before it sends finds it by the request's app and context,
// as it finds an agent's own call.

// madeWayKind is what an agent made to come by besides its connection's key.
type madeWayKind string

const (
	madeWayLogin    madeWayKind = "login"
	madeWayToken    madeWayKind = "token"
	madeWayPassword madeWayKind = "password"
	// madeWayApp is an installed app that acts for an agent (outside_app_acts.go).
	madeWayApp madeWayKind = "app"
)

// madeWay is what a request came by that an agent made: whose person's it is,
// and the connection its reading and sending are answered for by.
type madeWay struct {
	Agent, Owner string
	Kind         madeWayKind
}

type madeWayKey struct{}

const errorCodeMadeWayOutside = "LEAFEN_AGENT_WAY_OUTSIDE"

var madeWayRefusals = map[madeWayKind]string{
	madeWayLogin: "An agent logged this browser in, and it read what came from outside within the last day. Until that day is over nothing is sent " +
		"outside or opened to more people from here, as no one here can be asked. Have the agent do it on its own connection, where Leafen asks " +
		"its person first, or log in here yourself.",
	madeWayToken: "An agent made this token or was given it, and it read what came from outside within the last day. Until that day is over nothing is " +
		"sent outside with it, as no one can be asked. Have the agent do it on its own connection, where Leafen asks its person first, or use a " +
		"token its person made.",
	madeWayPassword: "An agent made this app password, and it read what came from outside within the last day. Until that day is over nothing is sent " +
		"outside with it, as no one can be asked. Have the agent do it on its own connection, where Leafen asks its person first, or use an app " +
		"password its person made.",
	madeWayApp: "An agent has this app act for it, and it read what came from outside within the last day. Until that day is over the app sends " +
		"nothing outside and opens nothing to more people for it, as no one can be asked here. Have the agent do it on its own connection, where " +
		"Leafen asks its person first, or use the app yourself.",
}

// refusesSending is what a request that came by one hears where it would have
// sent outside.
func (kind madeWayKind) refusesSending() error {
	return refusedFor(http.StatusForbidden, errorCodeMadeWayOutside, madeWayRefusals[kind])
}

// on is ctx for what comes by the way, and what it is held by where the agent
// read what came from outside.
func (way madeWay) on(ctx context.Context, app core.App) (context.Context, *outsideTurn, error) {
	turn := (*outsideTurn)(nil)
	if _, holds, err := outsideReadOf(app, way.Agent); err != nil {
		return ctx, nil, err
	} else if holds {
		turn = &outsideTurn{app: app, authority: mcpAuthority{ConnectionID: way.Agent, PrincipalID: way.Owner}, way: way.Kind}
	}
	return context.WithValue(context.WithValue(ctx, madeWayKey{}, way), outsideTurnKey{}, turn), turn, nil
}

// comeByMadeWay has a request that came by what an agent made act for that
// agent, from its door on; one that came by a person's own goes on as it was.
func comeByMadeWay(event *core.RequestEvent, way madeWay) error {
	if way.Agent == "" {
		return nil
	}
	ctx, turn, err := way.on(event.Request.Context(), event.App)
	if err != nil {
		return err
	}
	event.Request = event.Request.WithContext(ctx)
	event.App = connectionNamedApp{App: event.App, connection: pageHistoryConnection{agent: way.Agent, way: way.Kind, outside: turn}}
	noteRequestReads(event)
	if way, changes := requestDoorWay(event.Request); turn != nil && changes {
		goings, err := requestGoesWhereNamed(event.App, event.Request, turn.authority.owner(), way)
		if errors.Is(err, errTooManyPlaces) {
			return errGoesOutside
		} else if err != nil {
			return err
		}
		return goesOutside(event.App, goings...)
	}
	return nil
}

// madeWayHeld is what a request came by that sends nothing outside now.
func madeWayHeld(event *core.RequestEvent) (*outsideTurn, bool) {
	turn := outsideTurnOf(event.Request.Context())
	return turn, turn != nil && turn.way != ""
}

// madeByAgentSQL is the agent's connection a row, one of what agents make, is
// answered for by: the one that made it, or whose login it was made on; empty
// for what a person made.
func madeByAgentSQL(row string) string {
	return `COALESCE(NULLIF(` + row + `.[[created_by_connection]], ''),
		(SELECT [[connection_id]] FROM {{leafen_made_through_agents}} WHERE [[made_id]] = ` + row + `.[[id]]), '')`
}

// anAgents says whether a connection is an agent's: neither an app's, which
// is held to its own rules, nor gone.
func anAgents(app core.App, connectionID string) (bool, error) {
	row := struct {
		AppInstallID string `db:"app_install_id"`
		ClientID     string `db:"oauth_client_id"`
		Resource     string `db:"oauth_resource"`
	}{}
	if connectionID == "" {
		return false, nil
	}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[app_install_id]], [[oauth_client_id]], [[oauth_resource]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}), &row)
	return found && row.AppInstallID == "" && (row.ClientID == "" || oauthAgentConnection(row.ClientID, row.Resource)), err
}

// madeWayBy is what an agent made to come by; none for a person's or an app's.
func madeWayBy(app core.App, connectionID, ownerID string, kind madeWayKind) (madeWay, error) {
	if agents, err := anAgents(app, connectionID); err != nil || !agents {
		return madeWay{}, err
	}
	return madeWay{Agent: connectionID, Owner: ownerID, Kind: kind}, nil
}

// madeWayOfLogin is whose agent's a browser's login is, by its token.
func madeWayOfLogin(app core.App, token, ownerID string) (madeWay, error) {
	_, state, err := admittedBrowserSession(app, token, ownerID)
	if err != nil {
		return madeWay{}, err
	}
	return madeWayBy(app, state.MadeBy, ownerID, madeWayLogin)
}

// loginMadeByAgent has a request on a login an agent allowed act for that
// agent; true once it is refused.
func loginMadeByAgent(event *core.RequestEvent, madeBy string) (bool, error) {
	if madeBy == "" {
		return false, nil
	}
	way, err := madeWayBy(event.App, madeBy, event.Auth.Id, madeWayLogin)
	if err == nil {
		err = comeByMadeWay(event, way)
	}
	if err != nil {
		return true, refuseUserKeyUnchecked(event, err)
	}
	return madeLoginKinds(event)
}

// madeLoginWrites says whether what the call writes on the page goes through:
// not on a login an agent allowed, where that agent would be asked first, so
// its screen shows the page as one to read, as its room takes it
// (evaluateRoomAccessOnLogin).
func madeLoginWrites(app core.App, workspaceID, pageID string) (bool, error) {
	connection := pageHistoryConnectionOf(app)
	if connection.way != madeWayLogin {
		return true, nil
	}
	held, err := roomWritesOutside(app, connection.agent, workspaceID, pageID)
	return !held, err
}

// madeWayOfPassword is whose agent's an app password is, a row of table.
func madeWayOfPassword(app core.App, table, id, ownerID string) (madeWay, error) {
	by := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT `+madeByAgentSQL("[[made]]")+` FROM {{`+table+`}} [[made]] WHERE [[made]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": id}), &by); err != nil {
		return madeWay{}, err
	}
	return madeWayBy(app, by, ownerID, madeWayPassword)
}

// madeWayOfNotionBearer is whose agent's a token of the compatible API is.
func madeWayOfNotionBearer(app core.App, identity notionOAuthBearerIdentity) (madeWay, error) {
	if identity.ClientID == "personal-access-token" {
		by := ""
		if _, err := queryRow(app.DB().NewQuery(`SELECT `+madeByAgentSQL("[[made]]")+` FROM {{leafen_notion_personal_access_tokens}} [[made]] WHERE [[made]].[[id]] = {:id}`).
			Bind(dbx.Params{"id": identity.GrantID}), &by); err != nil {
			return madeWay{}, err
		}
		return madeWayBy(app, by, identity.PrincipalID, madeWayToken)
	}
	return madeWayOfKey(app, identity.GrantID, identity.PrincipalID)
}

// madeLoginKinds has a request on a login an agent allowed refused where that
// agent's own would be asked for its kind — sharing, members, moving the
// server (outsideKinds) — by the route's own rule for a key and at the place
// its handler asks one (askBeforeActing, askBeforeOpening): true once it is
// answered here.
func madeLoginKinds(event *core.RequestEvent) (bool, error) {
	turn, held := madeWayHeld(event)
	if !held || serviceRoute(event.Request.URL.Path) {
		return false, nil
	}
	rule, known := userKeyRuleOfCall(event.Request)
	if !known || !rule.confirm && !rule.asksWhereItOpens {
		return false, nil
	}
	pending := &userKeyPendingAsk{authority: userKeyAuthority{ConnectionID: turn.authority.ConnectionID, OwnerID: turn.authority.PrincipalID, Agent: true, AllWorkspaces: true},
		rule: rule, way: turn.way, opening: rule.asksWhereItOpens}
	waits := pending.opening
	if rule.confirm && outsideKinds[mcpAskedKind(event.Request.Method+" "+rule.path)] {
		body, err := readUserKeyBody(event.Request)
		if err != nil {
			return true, refuseUserKeyUnchecked(event, err)
		}
		if rule.asksConfirmation(event.App, pending.authority, body) {
			if !rule.asksWhereItActs {
				return true, refuseMadeWay(event, turn.way)
			}
			pending.body, pending.opening, waits = body, false, true
		}
	}
	if waits {
		event.Request = event.Request.WithContext(context.WithValue(event.Request.Context(), userKeyPendingAskKey{}, pending))
	}
	return false, nil
}

// refuseMadeWay answers such a request, on a service's route in its own form.
func refuseMadeWay(event *core.RequestEvent, kind madeWayKind) error {
	return refuseUserKey(event, http.StatusForbidden, errorCodeMadeWayOutside, madeWayRefusals[kind])
}

// madeWayAtService holds a request to a service that came by what an agent
// made to the service's own questions, as its agent's key would be: refused
// where it would send outside (Service.AgentSends), or open something to more
// people (Service.AgentAsks). What it asks about as it can't be taken back is
// no sending, and goes on as a person's.
func madeWayAtService(event *core.RequestEvent, service Service, identity account.Identity) (bool, error) {
	turn, held := madeWayHeld(event)
	if !held {
		return false, nil
	}
	if answered, err := serviceGoesOutside(event, service, identity); answered {
		return true, err
	}
	if service.AgentAsks == nil || !service.AgentAsks(event.Request) {
		return false, nil
	}
	body, err := readUserKeyBody(event.Request)
	if err != nil {
		return true, refuseUserKeyUnchecked(event, err)
	}
	question, answered, err := serviceQuestion(event, service, identity, body)
	if answered || err != nil {
		return answered, err
	}
	if question == nil || question.Final {
		return false, nil
	}
	return true, refuseMadeWay(event, turn.way)
}

// signInMaySendOutside is whether a sign-in may send outside with no one
// asked (account.Checks.MaySendOutside): not an agent's, nor one it made,
// while what it read from outside is asked about.
func signInMaySendOutside(app core.App, identity account.Identity) (bool, error) {
	agent, err := signInAgent(app, identity)
	if err != nil || agent == "" {
		return err == nil, err
	}
	_, holds, err := outsideReadOf(app, agent)
	return err == nil && !holds, err
}

// signInAskedOutside is whether the person of a sign-in's agent said yes to a
// place a service named (account.Checks.AskedOutside).
func signInAskedOutside(ctx context.Context, app core.App, identity account.Identity, service, place string) (bool, error) {
	agent, err := signInAgent(app, identity)
	if err != nil || agent == "" {
		return err == nil, err
	}
	going := outsideGoing{Kind: outsideTalk, Tool: service, Places: []string{place}}
	if turn := outsideTurnOf(ctx); turn != nil && turn.authority.ConnectionID == agent && turn.toldOf(going) {
		return true, nil
	}
	reach, err := connectionReachName(app, agent)
	if err != nil {
		return false, err
	}
	return goingAllowed(app, agent, reach, going)
}

// signInAgent is the agent a sign-in is of, or that made it, by its
// connection: "" for a person's own.
func signInAgent(app core.App, identity account.Identity) (string, error) {
	way, err := madeWay{}, error(nil)
	switch {
	case identity.SessionID != "":
		state := authSessionTokenState{}
		if state, err = openAuthSessionState(app, identity.SessionID, identity.UserID); err == nil {
			way, err = madeWayBy(app, state.MadeBy, identity.UserID, madeWayLogin)
		}
	case identity.ConnectionID != "":
		way, err = madeWayBy(app, identity.ConnectionID, identity.UserID, madeWayToken)
	case identity.PasswordID != "":
		way, err = madeWayOfPassword(app, serviceAppPasswordsTable, identity.PasswordID, identity.UserID)
	}
	return way.Agent, err
}

// appSessionMade begins the row that says in which agent's browser an app
// session was opened, the rest of it the session's hash.
const appSessionMade = "app-session:"

// appSessionActsFor is the agent an app session acts for: the one whose key
// opened it, or that logged in the browser it was opened in.
func appSessionActsFor(app core.App, tokenHash, openedBy, userID string) (madeWay, error) {
	if openedBy != "" {
		return madeWayBy(app, openedBy, userID, madeWayApp)
	}
	browser := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[connection_id]] FROM {{leafen_made_through_agents}} WHERE [[made_id]] = {:id}`).
		Bind(dbx.Params{"id": appSessionMade + tokenHash}), &browser); err != nil {
		return madeWay{}, err
	}
	return madeWayBy(app, browser, userID, madeWayLogin)
}
