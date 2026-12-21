package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What changed a company group, kept as it changes: the group made, renamed
// or gone, one way of filling it taking it over from another, and each person
// who came on its list or went, with what did it — the connection's
// directory, a sign-in's groups claim, an administrator, or a place running
// out. It is kept as the server's audit log is, which has a line for the
// whole change with how many came and went (recordCompanyGroupAudit), and a
// connection's administrators read it group by group.
//
// A directory's change of a large group goes in turns, and its lines with
// them, a turn's people at a time: those who come are noted under the
// operation as its new list is put together, and shown once that list is the
// group's (companyGroupChangesWindow); an operation given up takes its lines
// along.

// companyGroupChange is one change of a group; UserID is whom it was of, for
// a change of its people.
type companyGroupChange struct {
	GroupID, ConnectionID string
	Change, Source        string
	ActorID               string
	// Detail is a renamed group's new name, and a made one's.
	Detail string
	// OperationID is the directory's operation the change is a part of.
	OperationID string
}

func (change companyGroupChange) params(at int64) dbx.Params {
	return dbx.Params{"group": change.GroupID, "connection": change.ConnectionID, "change": change.Change, "source": change.Source,
		"actor": change.ActorID, "detail": change.Detail, "operation": change.OperationID, "at": at}
}

// recordCompanyGroupChange keeps a change of the group itself.
func recordCompanyGroupChange(app core.App, change companyGroupChange, at int64) error {
	_, err := app.DB().NewQuery(`INSERT INTO {{leafen_company_group_changes}}
			([[group_id]], [[connection_id]], [[change]], [[source]], [[actor_id]], [[detail]], [[operation_id]], [[created_at]])
		VALUES ({:group}, {:connection}, {:change}, {:source}, {:actor}, {:detail}, {:operation}, {:at})`).Bind(change.params(at)).Execute()
	return err
}

// recordCompanyGroupPeople keeps a line for each of the people who came on
// the group's list or went, in one statement.
func recordCompanyGroupPeople(app core.App, change companyGroupChange, userIDs []string, at int64) error {
	if len(userIDs) == 0 {
		return nil
	}
	people, err := json.Marshal(userIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`INSERT INTO {{leafen_company_group_changes}}
			([[group_id]], [[connection_id]], [[change]], [[source]], [[user_id]], [[actor_id]], [[detail]], [[operation_id]], [[created_at]])
		SELECT {:group}, {:connection}, {:change}, {:source}, [[value]], {:actor}, {:detail}, {:operation}, {:at} FROM json_each({:people})`).
		Bind(change.params(at)).Bind(dbx.Params{"people": string(people)}).Execute()
	return err
}

// recordCompanyGroupAudit keeps the server audit log's line of a group's
// change: which group, by its id and name, and how many came and went.
func recordCompanyGroupAudit(app core.App, actorID, action, connectionID, groupID, name string, came, went int) error {
	target := "company_group:" + groupID + " " + name
	if came > 0 || went > 0 {
		target += fmt.Sprintf(" (+%d -%d)", came, went)
	}
	return insertServerAuditLine(app, actorID, "sso."+action, connectionID, target)
}

// errCompanyGroupChangesCursor refuses a cursor no read gave.
var errCompanyGroupChangesCursor = errors.New("company group changes cursor invalid")

// companyGroupChangesPerWindow is how many changes one read gives.
const companyGroupChangesPerWindow = 100

// companyGroupChangesWindow is a window of a group's changes, newest first,
// from the cursor (the last one's id) on. A change a directory's operation
// is still putting together isn't one yet.
func companyGroupChangesWindow(app core.App, groupID, cursor string) (companyGroupChangeListResponse, error) {
	response := companyGroupChangeListResponse{Changes: []companyGroupChangeResponse{}}
	before := int64(0)
	if cursor = strings.TrimSpace(cursor); cursor != "" {
		parsed, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || parsed < 1 {
			return response, errCompanyGroupChangesCursor
		}
		before = parsed
	}
	rows := []struct {
		ID         int64  `db:"id"`
		Change     string `db:"change"`
		Source     string `db:"source"`
		UserID     string `db:"user_id"`
		UserName   string `db:"user_name"`
		UserEmail  string `db:"user_email"`
		ActorID    string `db:"actor_id"`
		ActorName  string `db:"actor_name"`
		ActorEmail string `db:"actor_email"`
		Detail     string `db:"detail"`
		CreatedAt  int64  `db:"created_at"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[each]].[[id]], [[each]].[[change]], [[each]].[[source]], [[each]].[[user_id]],
			COALESCE([[person]].[[name]], '') AS [[user_name]], COALESCE([[person]].[[email]], '') AS [[user_email]],
			[[each]].[[actor_id]], COALESCE([[actor]].[[name]], '') AS [[actor_name]], COALESCE([[actor]].[[email]], '') AS [[actor_email]],
			[[each]].[[detail]], [[each]].[[created_at]]
		FROM {{leafen_company_group_changes}} [[each]]
		LEFT JOIN {{users}} [[person]] ON [[person]].[[id]] = [[each]].[[user_id]]
		LEFT JOIN {{users}} [[actor]] ON [[actor]].[[id]] = [[each]].[[actor_id]]
		WHERE [[each]].[[group_id]] = {:group} AND ({:before} = 0 OR [[each]].[[id]] < {:before})
			AND NOT ([[each]].[[operation_id]] <> '' AND EXISTS (SELECT 1 FROM {{leafen_scim_operations}} [[operation]]
				WHERE [[operation]].[[id]] = [[each]].[[operation_id]] AND [[operation]].[[status]] = 'pending' AND [[operation]].[[phase]] = 'apply'))
		ORDER BY [[each]].[[id]] DESC LIMIT {:limit}`).
		Bind(dbx.Params{"group": groupID, "before": before, "limit": companyGroupChangesPerWindow + 1}).All(&rows); err != nil {
		return response, err
	}
	if len(rows) > companyGroupChangesPerWindow {
		rows = rows[:companyGroupChangesPerWindow]
		response.NextCursor = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	for _, row := range rows {
		response.Changes = append(response.Changes, companyGroupChangeResponse{
			ID: strconv.FormatInt(row.ID, 10), Change: row.Change, Source: row.Source,
			UserID: row.UserID, UserName: row.UserName, UserEmail: visibleAccountEmail(row.UserEmail),
			ActorID: row.ActorID, ActorName: row.ActorName, ActorEmail: visibleAccountEmail(row.ActorEmail),
			Detail: row.Detail, CreatedAt: row.CreatedAt,
		})
	}
	return response, nil
}
