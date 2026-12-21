package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a connection's administrators check its setup by: when its directory
// last asked anything of the server over SCIM and when a sign-in last said
// its groups, and what of late couldn't be taken, each with why. Their
// identity provider says a request failed and seldom why; here it is, in the
// server's own words, for the week after.

const (
	ssoDirectorySourceSCIM  = "scim"
	ssoDirectorySourceClaim = "claim"

	// ssoDirectoryReceiptEvery is how close together two receipts are kept
	// as one: a first sync asks thousands of times a minute.
	ssoDirectoryReceiptEvery = 5 * time.Second
	// ssoDirectoryProblemsShown is how long a problem is shown after it last
	// happened, and ssoDirectoryProblemsMost how many a connection keeps of
	// each source.
	ssoDirectoryProblemsShown  = 7 * 24 * time.Hour
	ssoDirectoryProblemsMost   = 20
	ssoDirectoryProblemMostLen = 400
)

// noteDirectoryReceived keeps that a connection's directory, or a sign-in's
// claim, was heard now.
func noteDirectoryReceived(app core.App, connectionID, source string, at int64) error {
	last, err := directoryReceivedAt(app, connectionID, source)
	if err != nil || last > 0 && at-last < ssoDirectoryReceiptEvery.Milliseconds() {
		return err
	}
	_, err = app.DB().NewQuery(`INSERT INTO {{leafen_sso_directory_receipts}} ([[connection_id]], [[source]], [[received_at]])
		VALUES ({:connection}, {:source}, {:at})
		ON CONFLICT ([[connection_id]], [[source]]) DO UPDATE SET [[received_at]] = max([[received_at]], excluded.[[received_at]])`).
		Bind(dbx.Params{"connection": connectionID, "source": source, "at": at}).Execute()
	return err
}

// directoryReceivedAt is when a connection's source was last heard, 0 for never.
func directoryReceivedAt(app core.App, connectionID, source string) (int64, error) {
	var at int64
	err := app.DB().NewQuery(`SELECT [[received_at]] FROM {{leafen_sso_directory_receipts}}
		WHERE [[connection_id]] = {:connection} AND [[source]] = {:source}`).
		Bind(dbx.Params{"connection": connectionID, "source": source}).Row(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return at, err
}

// ssoDirectoryProblem is something of a connection's directory or of its
// sign-ins' claim that couldn't be taken.
type ssoDirectoryProblem struct {
	Code, Operation, Detail string
}

// noteDirectoryProblem keeps a problem of a connection's source: the same one
// again counts up, and the newest few stay.
func noteDirectoryProblem(app core.App, connectionID, source string, problem ssoDirectoryProblem, at int64) error {
	if detail := []rune(problem.Detail); len(detail) > ssoDirectoryProblemMostLen {
		problem.Detail = string(detail[:ssoDirectoryProblemMostLen])
	}
	params := dbx.Params{"connection": connectionID, "source": source, "code": problem.Code, "operation": problem.Operation,
		"detail": problem.Detail, "at": at, "most": ssoDirectoryProblemsMost}
	for _, statement := range []string{
		`INSERT INTO {{leafen_sso_directory_problems}} ([[connection_id]], [[source]], [[code]], [[operation]], [[detail]], [[first_at]], [[last_at]])
			VALUES ({:connection}, {:source}, {:code}, {:operation}, {:detail}, {:at}, {:at})
			ON CONFLICT ([[connection_id]], [[source]], [[code]], [[operation]], [[detail]])
				DO UPDATE SET [[times]] = [[times]] + 1, [[last_at]] = max([[last_at]], excluded.[[last_at]])`,
		`DELETE FROM {{leafen_sso_directory_problems}} WHERE [[connection_id]] = {:connection} AND [[source]] = {:source}
			AND [[id]] NOT IN (SELECT [[id]] FROM {{leafen_sso_directory_problems}}
				WHERE [[connection_id]] = {:connection} AND [[source]] = {:source} ORDER BY [[last_at]] DESC, [[id]] DESC LIMIT {:most})`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// recentDirectoryProblems are a connection's problems of a source in the last
// week, newest first.
func recentDirectoryProblems(app core.App, connectionID, source string, now time.Time) ([]ssoDirectoryProblemResponse, error) {
	rows := []struct {
		Code      string `db:"code"`
		Operation string `db:"operation"`
		Detail    string `db:"detail"`
		Times     int    `db:"times"`
		FirstAt   int64  `db:"first_at"`
		LastAt    int64  `db:"last_at"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[code]], [[operation]], [[detail]], [[times]], [[first_at]], [[last_at]]
		FROM {{leafen_sso_directory_problems}}
		WHERE [[connection_id]] = {:connection} AND [[source]] = {:source} AND [[last_at]] > {:since}
		ORDER BY [[last_at]] DESC, [[id]] DESC`).Bind(dbx.Params{
		"connection": connectionID, "source": source, "since": now.Add(-ssoDirectoryProblemsShown).UnixMilli(),
	}).All(&rows); err != nil {
		return nil, err
	}
	problems := make([]ssoDirectoryProblemResponse, 0, len(rows))
	for _, row := range rows {
		problems = append(problems, ssoDirectoryProblemResponse{Code: row.Code, Operation: row.Operation, Detail: row.Detail,
			Times: row.Times, FirstAt: row.FirstAt, LastAt: row.LastAt})
	}
	return problems, nil
}

// scimCheckOf is how a connection's SCIM directory stands: when it last
// asked, how many people it keeps and how many of them it turned off, its
// groups, and what it sent of late that was refused.
func scimCheckOf(app core.App, connectionID string) (scimCheckResponse, error) {
	check := scimCheckResponse{}
	var err error
	if check.LastReceivedAt, err = directoryReceivedAt(app, connectionID, ssoDirectorySourceSCIM); err != nil {
		return check, err
	}
	if err := app.DB().NewQuery(`SELECT
			(SELECT COUNT(*) FROM {{leafen_sso_people}} WHERE [[connection_id]] = {:connection}),
			(SELECT COUNT(*) FROM {{leafen_sso_people}} WHERE [[connection_id]] = {:connection} AND [[active]] = 0),
			(SELECT COUNT(*) FROM {{leafen_company_groups}} WHERE [[connection_id]] = {:connection} AND [[source]] = 'scim' AND [[deleted_at]] = 0)`).
		Bind(dbx.Params{"connection": connectionID}).Row(&check.People, &check.PeopleOff, &check.Groups); err != nil {
		return check, err
	}
	check.Problems, err = recentDirectoryProblems(app, connectionID, ssoDirectorySourceSCIM, time.Now())
	return check, err
}
