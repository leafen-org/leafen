package app

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The keys an agent makes, or is given, beside its own connection's. After it
// read what came from outside, making one waits for its person's yes, as
// sending does: a new way in may be what someone else's words asked for. A
// key made before that is held by who has it (outside_made_ways.go), so what
// a key made by an agent is with is kept beside it: on the key's own row for
// what one agent alone makes, and here, a row for each, for a key several may
// have — an internal connection's token, another connection's key, an
// administrator's.

// The words for a new way in as its person reads them.
var (
	outsideSaysKey = mcpWords{"이 계정으로 들어오는 새 길을 만듭니다: %s", "Makes a new way in to this account: %s"}

	keySaysLogin     = mcpWords{"브라우저 로그인 (%s)", "a browser’s login (%s)"}
	keySaysPersonal  = mcpWords{"개인 토큰 ‘%s’", "the personal token “%s”"}
	keySaysInternal  = mcpWords{"연결 ‘%s’의 토큰", "a token of the connection “%s”"}
	keySaysPassword  = mcpWords{"앱 비밀번호 ‘%s’", "the app password “%s”"}
	keySaysApp       = mcpWords{"앱 ‘%s’의 액세스 허용", "access for the app “%s”"}
	keySaysAdmin     = mcpWords{"조직 관리 토큰 ‘%s’", "the organization’s admin token “%s”"}
	keySaysDirectory = mcpWords{"사용자 디렉토리 토큰 ‘%s’", "the user directory’s token “%s”"}
	keySaysAccount   = mcpWords{"계정 비밀번호 (%s)", "the account’s password (%s)"}
)

const outsideKey = "key"

// goesToKey is a new way in to an account that a call would have made and
// answer with: words says what it is, and name which.
func goesToKey(words mcpWords, id, name string) outsideGoing {
	name = saidWhole(name)
	return outsideGoing{Kind: outsideKey, Tool: words[1], Places: []string{id + "/" + name},
		Says: mcpWords{fmt.Sprintf(outsideSaysKey[0], fmt.Sprintf(words[0], name)), fmt.Sprintf(outsideSaysKey[1], fmt.Sprintf(words[1], name))}}
}

// heldBeforeKey stops a request that would make a new way in to an account and
// answer with it, where its agent read what came from outside: what is made by
// such words is a way out nobody is asked about again. true once answered.
func heldBeforeKey(event *core.RequestEvent, words mcpWords, id, name string) (bool, error) {
	return heldBeforeOutside(event, goesToKey(words, id, name))
}

// A link that lets in whoever has it is as much a way out as a guest asked in:
// what is made by it opens to anyone it is passed to.
var (
	outsideSaysLink = mcpWords{"링크를 가진 사람은 누구나 들어올 수 있게 합니다: %s", "Lets anyone who has the link in: %s"}

	outsideSaysDomain = mcpWords{"이 메일 도메인을 쓰는 사람은 누구나 워크스페이스 ‘%s’에 들어올 수 있게 합니다: %s", "Lets anyone with a mail at this domain into the workspace “%s”: %s"}

	linkSaysWorkspace = mcpWords{"워크스페이스 ‘%s’", "the workspace “%s”"}
	linkSaysApp       = mcpWords{"앱 ‘%s’의 방 ‘%s’", "the room “%[2]s” of the app “%[1]s”"}
	linkSaysPerson    = mcpWords{"워크스페이스 ‘%s’, ‘%s’ 이름으로 보낸 초대", "the workspace “%s”, by an invitation for “%s”"}
)

// goesToWhoeverHasLink is such a link being made, which a call answers with.
func goesToWhoeverHasLink(app core.App, words mcpWords, workspaceID string, names ...string) (outsideGoing, error) {
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return outsideGoing{}, err
	}
	return goesByLink(words, workspaceID, workspace.GetString("name"), names...), nil
}

// goesByLink is a link to what id is, called name, and what of it.
func goesByLink(words mcpWords, id, name string, more ...string) outsideGoing {
	said, place := []any{saidWhole(name)}, id
	for _, name := range more {
		said, place = append(said, saidWhole(name)), place+"/"+name
	}
	return outsideGoing{Kind: outsideKey, Tool: words[1], Places: []string{place},
		Says: mcpWords{fmt.Sprintf(outsideSaysLink[0], fmt.Sprintf(words[0], said...)), fmt.Sprintf(outsideSaysLink[1], fmt.Sprintf(words[1], said...))}}
}

// refuseLinkForAnyone is an agent's making one, asked about first where it
// read what came from outside.
func refuseLinkForAnyone(app core.App, words mcpWords, workspaceID string, names ...string) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	going, err := goesToWhoeverHasLink(app, words, workspaceID, names...)
	if err != nil {
		return err
	}
	return goesOutside(app, going)
}

// refuseDomainLetIn is an agent's letting in whoever has a mail at a domain
// they weren't let in by yet.
func refuseDomainLetIn(app core.App, workspaceID, domain string) error {
	if holds, err := readsOutsideHeld(app); err != nil || !holds {
		return err
	}
	there := false
	if _, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspace_allowed_email_domains}}
		WHERE [[workspace_id]] = {:workspace} AND [[domain]] = {:domain})`).Bind(dbx.Params{"workspace": workspaceID, "domain": domain}), &there); err != nil || there {
		return err
	}
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return err
	}
	name := firstNonempty(saidWhole(workspace.GetString("name")), workspaceID)
	return goesOutside(app, outsideGoing{Kind: outsideKey, Tool: "domain", Places: []string{workspaceID + "/" + domain},
		Says: mcpWords{fmt.Sprintf(outsideSaysDomain[0], name, domain), fmt.Sprintf(outsideSaysDomain[1], name, domain)}})
}

// connectionLineSQL is a connection, those that made it and those that have
// its key (noteKeyWith), up the line: each once.
const connectionLineSQL = `WITH RECURSIVE [[line]] ([[id]]) AS (
	SELECT {:id}
	UNION SELECT [[made]].[[created_by_connection]] FROM [[line]]
		JOIN {{leafen_mcp_connections}} [[made]] ON [[made]].[[id]] = [[line]].[[id]] WHERE [[made]].[[created_by_connection]] <> ''
	UNION SELECT [[through]].[[connection_id]] FROM [[line]]
		JOIN {{leafen_made_through_agents}} [[through]] ON [[through]].[[made_id]] = [[line]].[[id]]
	UNION SELECT [[with]].[[connection_id]] FROM [[line]]
		JOIN {{leafen_made_through_agents}} [[with]] ON [[with]].[[made_id]] > [[line]].[[id]] || '/' AND [[with]].[[made_id]] < [[line]].[[id]] || '0'
) SELECT [[id]] FROM [[line]]`

// connectionLine is a connection and those that made it, up the line, with
// those an agent's key to it went to.
func connectionLine(app core.App, connectionID string) ([]string, error) {
	line := []string{}
	err := queryColumn(app.DB().NewQuery(connectionLineSQL).Bind(dbx.Params{"id": connectionID}), &line)
	return line, err
}

// agent is the agent's connection what a call makes comes in by, or on whose
// login; "" for a person on a login of their own.
func (by letInBy) agent() string { return cmpOr(by.Connection, by.Login) }

// noteKeyWith keeps that an agent has the key of something its person has —
// an internal connection it made, or whose token it was given or made again,
// another connection's key — beside whatever let that in: from then on the
// two are up one line. Whether it ends as the agent is disconnected is that
// thing's own, and it is told nowhere: a row of its own, under both.
func (by letInBy) noteKeyWith(app core.App, keyID, ownerID string) error {
	if agents, err := anAgents(app, by.agent()); err != nil || !agents || by.agent() == keyID {
		return err
	}
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_made_through_agents}}
			([[made_id]], [[owner_id]], [[connection_id]], [[agent_name]], [[through]], [[created_at]])
		SELECT {:key} || '/' || [[id]], {:owner}, [[id]], [[client_name]], '` + madeThroughLogin + `', {:now} FROM {{leafen_mcp_connections}} WHERE [[id]] = {:by}`).
		Bind(dbx.Params{"key": keyID, "owner": ownerID, "by": by.agent(), "now": time.Now().UnixMilli()}).Execute()
	return err
}

// forgetKeyWith forgets who had a key that ended.
func forgetKeyWith(app core.App, keyID string) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_made_through_agents}} WHERE [[made_id]] > {:id} || '/' AND [[made_id]] < {:id} || '0'`).
		Bind(dbx.Params{"id": keyID}).Execute()
	return err
}

// noteKeyMade is noteKeyWith for a key this call made or was given, its own
// person's.
func noteKeyMade(event *core.RequestEvent, app core.App, keyID string) error {
	by, err := letInByOf(event)
	if err != nil {
		return err
	}
	return by.noteKeyWith(app, keyID, event.Auth.Id)
}

// keyWith are the agents a key is with.
func keyWith(app core.App, keyID string) ([]string, error) {
	with := []string{}
	err := queryColumn(app.DB().NewQuery(`SELECT [[connection_id]] FROM {{leafen_made_through_agents}} WHERE [[made_id]] > {:id} || '/' AND [[made_id]] < {:id} || '0'`).
		Bind(dbx.Params{"id": keyID}), &with)
	return with, err
}

// madeWayOfKey is whose agent's a key is that several may have: with one it
// is that one's, with more, what one of them read holds it for them all.
func madeWayOfKey(app core.App, keyID, ownerID string) (madeWay, error) {
	with, err := keyWith(app, keyID)
	if err != nil || len(with) == 0 {
		return madeWay{}, err
	}
	way := madeWay{Agent: with[0], Owner: ownerID, Kind: madeWayToken}
	if len(with) > 1 {
		way.Agent = keyID
	}
	return way, nil
}

// accountCalled is an account as the person asked about it reads it.
func accountCalled(app core.App, id string) string {
	email := ""
	// dropped read: the account's address in the words only; unread, its ID is
	_, _ = queryRow(app.DB().NewQuery(`SELECT [[email]] FROM {{users}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": id}), &email)
	return firstNonempty(email, id)
}

// directoryKeyGoesOutside is heldBeforeKey for a user directory's token, for
// the transaction that makes it to be taken back by. One made before goes on:
// the directory it was made for holds it, and sends nothing of what is here.
func directoryKeyGoesOutside(app core.App, connectionID, label string) error {
	return goesOutside(app, goesToKey(keySaysDirectory, connectionID, label))
}
