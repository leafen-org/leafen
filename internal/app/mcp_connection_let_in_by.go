package app

import (
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How what a call makes comes in: by an agent's connection, whose key it
// came with — it ends with that connection (mcp_connection_children.go) — or
// on the screen of a login an agent allowed. A person makes the latter
// themself, so it stays as that agent is disconnected; but who sat at that
// screen the server can't know, so whose login it was is kept beside it
// (leafen_made_through_agents), and told as the agent is disconnected.
type letInBy struct {
	Connection string
	Login      string
}

// errLetInByEnded is a connection disconnected as its call was on its way:
// what it would have let in isn't.
var errLetInByEnded = errors.New("the agent's connection that asked for this was disconnected")

// letInByEndedAnswer refuses such a call as one with a key no longer good.
func letInByEndedAnswer(event *core.RequestEvent) error {
	return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "This connection was disconnected.")
}

// letInByOf says how what the call makes comes in; neither, for a person on
// a login of their own.
func letInByOf(event *core.RequestEvent) (letInBy, error) {
	if key, keyed := userKeyOf(event); keyed {
		return letInBy{Connection: key.ConnectionID}, nil
	}
	session := currentBrowserSessionID(event)
	if session == "" {
		return letInBy{}, nil
	}
	by := []string{}
	err := event.App.DB().NewQuery(`SELECT [[created_by_connection]] FROM {{leafen_auth_sessions}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": session}).Column(&by)
	if err != nil || len(by) == 0 {
		return letInBy{}, err
	}
	return letInBy{Login: by[0]}, nil
}

// note records it on what was made: madeID, of ownerID's, a row of table.
func (by letInBy) note(app core.App, table, madeID, ownerID string) error {
	if by.Connection != "" {
		if holds, err := connectionLineageHolds(app, by.Connection); err != nil {
			return err
		} else if !holds {
			return errLetInByEnded
		}
		return noteLetInBy(app, table, madeID, by.Connection)
	}
	return by.noteLogin(app, madeID, ownerID)
}

// noteLogin records the agent whose login something was made in.
func (by letInBy) noteLogin(app core.App, madeID, ownerID string) error {
	if by.Login == "" || madeID == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_made_through_agents}}
			([[made_id]], [[owner_id]], [[connection_id]], [[agent_name]], [[through]], [[created_at]])
		SELECT {:made}, {:owner}, [[id]], [[client_name]], '` + madeThroughLogin + `', {:now} FROM {{leafen_mcp_connections}} WHERE [[id]] = {:by}`).
		Bind(dbx.Params{"made": madeID, "owner": ownerID, "by": by.Login, "now": time.Now().UnixMilli()}).Execute()
	return err
}

// passMadeInLogin carries what is known of a code, or of a request to
// connect or to log in, to what came of it.
func passMadeInLogin(app core.App, from, to string) error {
	if from == "" || to == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_made_through_agents}}
			([[made_id]], [[owner_id]], [[connection_id]], [[agent_name]], [[through]], [[created_at]])
		SELECT {:to}, [[owner_id]], [[connection_id]], [[agent_name]], [[through]], [[created_at]] FROM {{leafen_made_through_agents}} WHERE [[made_id]] = {:from}`).
		Bind(dbx.Params{"from": from, "to": to}).Execute()
	return err
}
