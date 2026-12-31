package organization

import (
	"context"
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
// administrators — checked line by line, where an account's ID names one
// that has no email. A directory's group has no size of
// its own, so a read gives a window and where the next starts rather than
// its first people as if they were all; a list is refused for the lines that
// can't be on it, each named by its place, and for nothing else: no count of
// people is too many (a company's everyone group holds everyone). A save
// names the whole list, or who to put on it and take off it, which leaves
// the rest as the list holds them when it is written (emailListEdit).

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
func companyGroupMembersWindow(ctx context.Context, app core.App, group storedCompanyGroup, cursor string, response *leafen.CompanyGroupResponse) error {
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
	response.Members, err = companyGroupMembersNamed(ctx, app, rows)
	return err
}

// emailListEdit is what a save of a list named by email asks for: the whole
// list (whole, nil unless given), or the accounts to put on it (put) and take
// off it (takeOff), which leaves everyone else as the list holds them when
// the save is written. Two administrators who opened the same list and each
// changed a line keep both lines, where a list saved whole put back what the
// other had just changed. One both put on and taken off stays on.
type emailListEdit struct {
	whole, put, takeOff map[string]bool
}

// joining are the accounts the edit has on the list: the whole list, or
// those it puts on.
func (edit emailListEdit) joining() map[string]bool {
	if edit.whole != nil {
		return edit.whole
	}
	return edit.put
}

// keeps says whether an account on the list now stays on it.
func (edit emailListEdit) keeps(id string) bool {
	if edit.whole != nil {
		return edit.whole[id]
	}
	return edit.put[id] || !edit.takeOff[id]
}

// leaving are the accounts the edit takes off, of those it names: none for a
// whole list, which takes off whoever it leaves out.
func (edit emailListEdit) leaving() []string {
	leaving := []string{}
	for id := range edit.takeOff {
		if !edit.put[id] {
			leaving = append(leaving, id)
		}
	}
	return leaving
}

// emailListEditInput is a save's body: emails, the whole list, or add and
// remove, who to put on it and take off it.
type emailListEditInput struct {
	Emails, Add, Remove []string
}

// emailListEditTakes is what a save without a list takes, as it is told.
func emailListEditTakes(whose string) string {
	return whose + " by email, or by account ID for one who has no email: emails, the whole list ([] for none), or add and remove, " +
		"who to put on it and take off it, which leave the rest as the list holds them when the save is written."
}

// refuseEmailListEditBoth refuses a save naming the whole list and lines to
// change at once.
func refuseEmailListEditBoth(event *core.RequestEvent, code string) error {
	leafen.APIErrorAboutOnly(event, nil, leafen.APIErrorField{Name: "emails", Problem: "given with add or remove"})
	return leafen.APIError(event, http.StatusBadRequest, code,
		"Check emails: give emails, the whole list, or add and remove, the emails to put on it and take off it — not both.")
}

// readEmailListEdit reads the accounts a save names, its lines checked as
// connectionEmailAccounts checks them (each refused line named by its place
// in emails or add). One taken off need only be an address: one no account
// has is on no list, and one no longer of the connection still goes.
func readEmailListEdit(app core.App, input emailListEditInput, connectionID, code, rule string) (emailListEdit, error) {
	if input.Emails != nil {
		whole, err := connectionEmailAccounts(app, input.Emails, "emails", connectionID, code, rule)
		return emailListEdit{whole: whole}, err
	}
	put, err := connectionEmailAccounts(app, input.Add, "add", connectionID, code, rule)
	if err != nil {
		return emailListEdit{}, err
	}
	takeOff, err := emailAccountsTakenOff(app, input.Remove, code, rule)
	return emailListEdit{put: put, takeOff: takeOff}, err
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

func readCompanyGroupMembersChange(app core.App, groupID string, edit emailListEdit) (companyGroupMembersChange, error) {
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
		if !edit.keeps(id) {
			change.Removed = append(change.Removed, id)
		}
	}
	for id := range edit.joining() {
		if !here[id] {
			change.Added = append(change.Added, id)
		}
	}
	return change, nil
}

// saveCompanyGroupMembers makes the group's list what the edit asks. Who
// comes on it and who goes is read before the write, which holds the
// server's one write for those people alone, however many stay: one more
// person saved on a list of everyone wrote everyone again. A list saved
// meanwhile is read again under the write, so an edit of some lines keeps
// what the other save changed. It answers who came and went, and keeps
// each in the group's record with the administrator who saved it.
func saveCompanyGroupMembers(app core.App, access ssoConnectionAccess, group storedCompanyGroup, edit emailListEdit) (companyGroupMembersChange, error) {
	change, err := readCompanyGroupMembersChange(app, group.ID, edit)
	if err != nil || len(change.Added)+len(change.Removed) == 0 {
		return change, err
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		version, err := readCompanyGroupVersion(txApp, group.ID)
		if err == nil && version != change.Version {
			change, err = readCompanyGroupMembersChange(txApp, group.ID, edit)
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
	return change, err
}

// Why a line of a list named by email can't be on it, as its refusal names it.
const (
	emailLineNotAnEmail    = "not an email address, nor an account's ID"
	emailLineNoAccount     = "no account on this server has this email"
	emailLineNoSuchID      = "no person's account on this server has this ID"
	emailLineNotConnection = "not one of the connection's people: an account with an address on its verified domains, or one its directory sent"
	emailLineNotOnList     = "not one of the connection's administrators, so there is no one to take off"
)

// emailLineProblem is a line of a list that can't be on it: its place, what
// it held and why.
type emailLineProblem struct {
	Index   int
	Email   string
	Problem string
}

// emailListRefusal refuses a list for the lines that can't be on it, each
// named by its place in the body's field (emails, add or remove).
type emailListRefusal struct {
	code     string
	rule     string
	field    string
	problems []emailLineProblem
}

func (refusal *emailListRefusal) Error() string { return refusal.code }

// emailListLinesNamed caps the lines a refusal names in its words, the rest
// counted; its fields name every one, so one change fixes them all.
const emailListLinesNamed = 3

// answer writes the refusal: each line by its place in its field, and in
// its words the first few with why, then the rule every line goes by.
func (refusal *emailListRefusal) answer(event *core.RequestEvent, stage string) error {
	fields := make([]leafen.APIErrorField, 0, len(refusal.problems))
	said := []string{}
	for _, problem := range refusal.problems {
		fields = append(fields, leafen.APIErrorField{Name: refusal.field + "[" + strconv.Itoa(problem.Index) + "]", Problem: problem.Problem})
		if len(said) < emailListLinesNamed {
			email := problem.Email
			if strings.TrimSpace(email) == "" {
				email = "an empty line"
			}
			said = append(said, fmt.Sprintf("%s[%d] %s: %s", refusal.field, problem.Index, email, problem.Problem))
		}
	}
	message := "Check " + refusal.field + ": " + strings.Join(said, "; ")
	if more := len(refusal.problems) - len(said); more > 0 {
		message += fmt.Sprintf("; and %d more", more)
	}
	message += ". " + refusal.rule
	leafen.APIErrorAboutOnly(event, nil, fields...)
	return leafen.APIErrorWithCause(event, http.StatusBadRequest, refusal.code, message, "sso_connections", stage, refusal.code, refusal)
}

// connectionEmailAccounts reads the accounts the emails of a body's field
// name — or for one with no email, their account's ID —, every line checked:
// each must be an account on the server, and with
// connectionID one of that connection's people — on its verified domains, or
// sent by its directory. The lines that can't be on the list refuse it
// together, each named, so one change fixes them all. The whole list is asked
// at once, and before its write opens, which a list of everyone would hold a
// line at a time.
func connectionEmailAccounts(app core.App, emails []string, field, connectionID, code, rule string) (map[string]bool, error) {
	return emailLinesAccounts(app, emails, field, connectionID, code, rule, true)
}

// emailAccountsTakenOff reads the accounts the emails of remove name: each
// line must be an address, and one no account has names no one to take off.
func emailAccountsTakenOff(app core.App, emails []string, code, rule string) (map[string]bool, error) {
	return emailLinesAccounts(app, emails, "remove", "", code, rule, false)
}

// refuseNotSSOAdministrators refuses to take off a connection's
// administrators someone who isn't one, each named by its line: a person
// asked about it would be asked for nothing.
func refuseNotSSOAdministrators(app core.App, connectionID string, remove []string) error {
	administrators := []string{}
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_sso_connection_administrators}} WHERE [[connection_id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Column(&administrators); err != nil {
		return err
	}
	refusal := &emailListRefusal{code: leafen.ErrorCodeSSOAdministratorInvalid, rule: administratorsRule, field: "remove"}
	for index, raw := range remove {
		accounts, err := emailAccountsTakenOff(app, []string{raw}, leafen.ErrorCodeSSOAdministratorInvalid, administratorsRule)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(administrators, func(id string) bool { return accounts[id] }) {
			refusal.problems = append(refusal.problems, emailLineProblem{Index: index, Email: strings.TrimSpace(raw), Problem: emailLineNotOnList})
		}
	}
	if len(refusal.problems) > 0 {
		return refusal
	}
	return nil
}

// emailLinesAccounts reads the accounts a field's lines name by an address or
// an account's ID, refusing the lines that are neither, and with onList those
// no account has or not of the connection.
func emailLinesAccounts(app core.App, emails []string, field, connectionID, code, rule string, onList bool) (map[string]bool, error) {
	addresses, named := make([]string, len(emails)), make([]string, len(emails))
	given, givenIDs := make([]string, 0, len(emails)), []string{}
	for index, raw := range emails {
		if email, ok := leafen.NormalizeEmailIdentity(raw); ok {
			addresses[index] = email
			given = append(given, email)
		} else if id := strings.TrimSpace(raw); accountIDShape.MatchString(id) {
			named[index] = id
			givenIDs = append(givenIDs, id)
		}
	}
	accounts, err := accountsOfEmails(app, given, connectionID)
	if err != nil {
		return nil, err
	}
	byID, err := accountsOfIDs(app, givenIDs, connectionID)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(accounts))
	refusal := &emailListRefusal{code: code, rule: rule, field: field}
	for index, raw := range emails {
		account, found := accounts[addresses[index]]
		if named[index] != "" {
			account, found = byID[named[index]]
		}
		problem := ""
		switch {
		case addresses[index] == "" && named[index] == "":
			problem = emailLineNotAnEmail
		case !found && !onList:
			continue
		case !found && named[index] != "":
			problem = emailLineNoSuchID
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

// emailAccount is an account an email, or its ID, names, and whether it is one of the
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
		connected = connectionPersonSQL("[[user]].[[id]]")
	}
	found := []emailAccount{}
	if err := app.DB().NewQuery(`SELECT [[address]].[[email]], [[user]].[[id]], ` + connected + ` AS [[connected]]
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

// The rules the lists go by, said after the lines that broke them.
const (
	companyGroupMembersRule = "Each must be one of the connection's people: an account with an address on its verified domains, or one its directory sent."
	serverGroupMembersRule  = "Each must be the email of an account on this server, or the ID of one that has no email."
	administratorsRule      = "Each administrator must be the email of an account on this server, or the ID of one that has no email."
)
