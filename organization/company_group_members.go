package organization

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A company group's people, read a window at a time by name to the last one,
// and the lists named by email — a group's people, a connection's
// administrators — checked line by line. A directory's group has no size of
// its own, so a read gives a window and where the next starts rather than
// its first people as if they were all; a list given whole is refused for
// the lines that can't be on it, each named by its place, and for nothing
// else: no count of people is too many (a company's everyone group holds
// everyone).

// companyGroupMembersPerWindow is how many of a group's people one read
// gives; the answer says where the next window starts.
const companyGroupMembersPerWindow = 500

// companyGroupMember is one of a group's people, with the name as the window
// orders it for its cursor.
type companyGroupMember struct {
	UserID   string `db:"user_id"`
	Name     string `db:"name"`
	Email    string `db:"email"`
	SortName string `db:"sort_name"`
}

// companyGroupMembersWindow fills a group's read with a window of its people
// by name, from the cursor on (the managed users' list's, a name and an ID),
// and where the next window starts.
func companyGroupMembersWindow(app core.App, group storedCompanyGroup, cursor string, response *leafen.CompanyGroupResponse) error {
	after, err := decodeManagedUsersCursor(cursor)
	if err != nil {
		return err
	}
	rows := []companyGroupMember{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], [[user]].[[email]],
			lower([[user]].[[name]]) AS [[sort_name]]
		FROM {{leafen_company_group_members}} [[member]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[member]].[[user_id]]
		WHERE [[member]].[[group_id]] = {:id} AND [[member]].[[generation]] = {:generation} AND ` + leafen.CompanyGroupMemberKeptSQL("[[member]]") + `
			AND ({:afterId} = '' OR lower([[user]].[[name]]) > {:afterName}
				OR (lower([[user]].[[name]]) = {:afterName} AND [[user]].[[id]] > {:afterId}))
		ORDER BY lower([[user]].[[name]]), [[user]].[[id]] LIMIT {:limit}`).Bind(dbx.Params{
		"id": group.ID, "generation": group.ActiveGeneration,
		"afterName": after.Name, "afterId": after.ID, "limit": companyGroupMembersPerWindow + 1,
	}).All(&rows); err != nil {
		return err
	}
	if len(rows) > companyGroupMembersPerWindow {
		rows = rows[:companyGroupMembersPerWindow]
		last := rows[len(rows)-1]
		response.HasMore, response.NextCursor = true, encodeManagedUsersCursor(last.SortName, last.UserID)
	}
	response.Members = make([]leafen.SSOConnectionAdministratorResponse, 0, len(rows))
	for _, row := range rows {
		response.Members = append(response.Members, leafen.SSOConnectionAdministratorResponse{
			UserID: row.UserID, Name: row.Name, Email: row.Email,
		})
	}
	return nil
}

// companyGroupMembersChange is what makes a list of accounts a group's: who
// comes on it and who goes, as the group was at Version.
type companyGroupMembersChange struct {
	Version        int64
	Added, Removed []string
}

// readCompanyGroupVersion is the group's version: when it last changed.
func readCompanyGroupVersion(app core.App, groupID string) (version int64, err error) {
	err = app.DB().NewQuery(`SELECT [[updated_at]] FROM {{leafen_company_groups}} WHERE [[id]] = {:id} AND [[deleted_at]] = 0`).
		Bind(dbx.Params{"id": groupID}).Row(&version)
	if errors.Is(err, sql.ErrNoRows) {
		err = errCompanyGroupNotFound
	}
	return version, err
}

func readCompanyGroupMembersChange(app core.App, groupID string, wanted map[string]bool) (companyGroupMembersChange, error) {
	// The version first: a list saved after it is read again under the write.
	version, err := readCompanyGroupVersion(app, groupID)
	if err != nil {
		return companyGroupMembersChange{}, err
	}
	listed := []string{}
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_company_group_members}} WHERE [[group_id]] = {:id}`).
		Bind(dbx.Params{"id": groupID}).Column(&listed); err != nil {
		return companyGroupMembersChange{}, err
	}
	change := companyGroupMembersChange{Version: version, Added: []string{}, Removed: []string{}}
	here := make(map[string]bool, len(listed))
	for _, id := range listed {
		here[id] = true
		if !wanted[id] {
			change.Removed = append(change.Removed, id)
		}
	}
	for id := range wanted {
		if !here[id] {
			change.Added = append(change.Added, id)
		}
	}
	return change, nil
}

// saveCompanyGroupMembers makes the accounts the group's list. Who comes on
// it and who goes is read before the write, which holds the server's one
// write for those people alone, however many stay: one more person saved on
// a list of everyone wrote everyone again. A list saved meanwhile is read
// again under the write. It answers how many came or went, and keeps each in
// the group's record with the administrator who saved it.
func saveCompanyGroupMembers(app core.App, access ssoConnectionAccess, group storedCompanyGroup, wanted map[string]bool) (int, error) {
	change, err := readCompanyGroupMembersChange(app, group.ID, wanted)
	if err != nil || len(change.Added)+len(change.Removed) == 0 {
		return 0, err
	}
	count := 0
	err = app.RunInTransaction(func(txApp core.App) error {
		version, err := readCompanyGroupVersion(txApp, group.ID)
		if err == nil && version != change.Version {
			change, err = readCompanyGroupMembersChange(txApp, group.ID, wanted)
		}
		changed := slices.Concat(change.Removed, change.Added)
		if err != nil || len(changed) == 0 {
			return err
		}
		now := max(time.Now().UTC().UnixMilli(), change.Version+1)
		removed, _ := json.Marshal(change.Removed)
		added, _ := json.Marshal(change.Added)
		params := dbx.Params{"id": group.ID, "generation": group.ActiveGeneration, "now": now, "removed": string(removed), "added": string(added)}
		for _, statement := range []string{
			`DELETE FROM {{leafen_company_group_members}}
				WHERE [[group_id]] = {:id} AND [[generation]] = {:generation} AND [[user_id]] IN (SELECT [[value]] FROM json_each({:removed}))`,
			`INSERT INTO {{leafen_company_group_members}} ([[group_id]], [[generation]], [[user_id]], [[created_at]])
				SELECT {:id}, {:generation}, [[user]].[[id]], {:now} FROM json_each({:added}) [[added]]
				CROSS JOIN {{users}} [[user]] ON [[user]].[[id]] = [[added]].[[value]]`,
			`UPDATE {{leafen_company_groups}} SET [[updated_at]] = {:now}, [[synced_at]] = {:now} WHERE [[id]] = {:id}`,
		} {
			if _, err := txApp.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return err
			}
		}
		count = len(changed)
		kept := leafen.CompanyGroupChange{GroupID: group.ID, ConnectionID: group.ConnectionID, Change: leafen.CompanyGroupLeft,
			Source: leafen.CompanyGroupChangeByAdmin, ActorID: access.PrincipalID}
		if err := leafen.RecordCompanyGroupPeople(txApp, kept, change.Removed, now); err != nil {
			return err
		}
		kept.Change = leafen.CompanyGroupJoined
		if err := leafen.RecordCompanyGroupPeople(txApp, kept, change.Added, now); err != nil {
			return err
		}
		if err := leafen.RecordCompanyGroupAudit(txApp, access.PrincipalID, "company_group.members", group.ConnectionID,
			group.ID, group.DisplayName, len(change.Added), len(change.Removed)); err != nil {
			return err
		}
		// The organizations of the people who came or went follow who is on
		// it now, and so do the apps given to it.
		return leafen.CompanyPeopleChanged(txApp, changed, []string{group.ID}, now)
	})
	return count, err
}

// Why a line of a list named by email can't be on it, as its refusal names it.
const (
	emailLineNotAnEmail    = "not an email address"
	emailLineNoAccount     = "no account on this server has this email"
	emailLineNotConnection = "not one of the connection's people: an account with an address on its verified domains, or one its directory sent"
)

// emailLineProblem is a line of a list that can't be on it: its place, what
// it held and why.
type emailLineProblem struct {
	Index   int
	Email   string
	Problem string
}

// emailListRefusal refuses a list for the lines that can't be on it.
type emailListRefusal struct {
	code     string
	rule     string
	problems []emailLineProblem
}

func (refusal *emailListRefusal) Error() string { return refusal.code }

// emailListLinesNamed caps the lines a refusal names in its words, the rest
// counted; its fields name every one, so one change fixes them all.
const emailListLinesNamed = 3

// answer writes the refusal: each line by its place in emails, and in its
// words the first few with why, then the rule every line goes by.
func (refusal *emailListRefusal) answer(event *core.RequestEvent, stage string) error {
	fields := make([]leafen.APIErrorField, 0, len(refusal.problems))
	said := []string{}
	for _, problem := range refusal.problems {
		fields = append(fields, leafen.APIErrorField{Name: "emails[" + strconv.Itoa(problem.Index) + "]", Problem: problem.Problem})
		if len(said) < emailListLinesNamed {
			email := problem.Email
			if strings.TrimSpace(email) == "" {
				email = "an empty line"
			}
			said = append(said, fmt.Sprintf("emails[%d] %s: %s", problem.Index, email, problem.Problem))
		}
	}
	message := "Check emails: " + strings.Join(said, "; ")
	if more := len(refusal.problems) - len(said); more > 0 {
		message += fmt.Sprintf("; and %d more", more)
	}
	message += ". " + refusal.rule
	leafen.APIErrorAboutOnly(event, nil, fields...)
	return leafen.APIErrorWithCause(event, http.StatusBadRequest, refusal.code, message, "sso_connections", stage, refusal.code, refusal)
}

// connectionEmailAccounts reads the accounts the emails name, every line
// checked: each must be an account on the server, and with connectionID one
// of that connection's people — on its verified domains, or sent by its
// directory. The lines that can't be on the list refuse it together, each
// named, so one change fixes them all. The whole list is asked at once, and
// before its write opens, which a list of everyone would hold a line at a time.
func connectionEmailAccounts(app core.App, emails []string, connectionID, code, rule string) (map[string]bool, error) {
	addresses := make([]string, len(emails))
	given := make([]string, 0, len(emails))
	for index, raw := range emails {
		if email, ok := leafen.NormalizeEmailIdentity(raw); ok {
			addresses[index] = email
			given = append(given, email)
		}
	}
	accounts, err := accountsOfEmails(app, given, connectionID)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(accounts))
	refusal := &emailListRefusal{code: code, rule: rule}
	for index, raw := range emails {
		account, found := accounts[addresses[index]]
		problem := ""
		switch {
		case addresses[index] == "":
			problem = emailLineNotAnEmail
		case !found:
			problem = emailLineNoAccount
		case !account.Connected:
			problem = emailLineNotConnection
		}
		if problem != "" {
			refusal.problems = append(refusal.problems, emailLineProblem{Index: index, Email: strings.TrimSpace(raw), Problem: problem})
			continue
		}
		ids[account.ID] = true
	}
	if len(refusal.problems) > 0 {
		return nil, refusal
	}
	return ids, nil
}

// emailAccount is an account an email names, and whether it is one of the
// connection's people; every account is of no connection named.
type emailAccount struct {
	Email     string `db:"email"`
	ID        string `db:"id"`
	Connected bool   `db:"connected"`
}

// accountsOfEmails reads, by email, the accounts the emails name (as
// FindAccountByEmail finds each), and whether each is of the connection.
func accountsOfEmails(app core.App, emails []string, connectionID string) (map[string]emailAccount, error) {
	encoded, err := json.Marshal(emails)
	if err != nil {
		return nil, err
	}
	connected := `TRUE`
	if connectionID != "" {
		connected = `EXISTS (` + connectionManagedDomainSQL("{:connectionId}", "[[user]].[[id]]") + `)
			OR EXISTS (SELECT 1 FROM {{leafen_sso_people}} WHERE [[connection_id]] = {:connectionId} AND [[user_id]] = [[user]].[[id]])`
	}
	found := []emailAccount{}
	if err := app.DB().NewQuery(`SELECT [[address]].[[email]], [[user]].[[id]], (` + connected + `) AS [[connected]]
		FROM (SELECT DISTINCT [[value]] AS [[email]] FROM json_each({:emails})) [[given]]
		CROSS JOIN {{leafen_account_emails}} [[address]] ON [[address]].[[email]] = [[given]].[[email]]
		CROSS JOIN {{users}} [[user]] ON [[user]].[[id]] = [[address]].[[user_id]]`).
		Bind(dbx.Params{"emails": string(encoded), "connectionId": connectionID}).All(&found); err != nil {
		return nil, err
	}
	accounts := make(map[string]emailAccount, len(found))
	for _, account := range found {
		accounts[account.Email] = account
	}
	return accounts, nil
}

// The rules the two lists go by, said after the lines that broke them.
const (
	companyGroupMembersRule = "Each must be one of the connection's people: an account with an address on its verified domains, or one its directory sent."
	administratorsRule      = "Each administrator must be the email of an account on this server."
)
