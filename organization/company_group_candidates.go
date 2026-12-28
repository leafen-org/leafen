package organization

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whom a company group its administrators keep can hold, found by name: an
// account may have no email — someone who came by a guest link or an
// invitation gives a name alone — so a list its people are only written on
// by email could never have them. One found is named by the account's ID
// where it has no email.
//
// Each says whether they are a guest of the server (account.Account.Guest).
// A list is no permission, so a guest may be on it, and gets by it what a
// group gives a guest: what the drive has shared with the group opens to
// them, but no service takes anyone for one of the company's by a group. The
// messenger brings no guest into a workspace the group is connected to, and
// the documents know a workspace's people alone.

// companyGroupCandidatesPerFind is how many people a find gives, by name.
const companyGroupCandidatesPerFind = 20

// companyGroupCandidatesFindRunes is the longest words a find takes, as the
// administrators' list of accounts does.
const companyGroupCandidatesFindRunes = 200

// accountIDShape is an account's ID, as a list's line may name one.
var accountIDShape = regexp.MustCompile(`^[a-z0-9]{15}$`)

// connectionPersonSQL is true of an account, the expression of its ID, that
// is one of the people of the connection bound as connectionId: one with an
// address on its verified domains, or one its directory sent.
func connectionPersonSQL(user string) string {
	return `(EXISTS (` + connectionManagedDomainSQL("{:connectionId}", user) + `)
		OR EXISTS (SELECT 1 FROM {{leafen_sso_people}} WHERE [[connection_id]] = {:connectionId} AND [[user_id]] = ` + user + `))`
}

// accountsOfIDs reads, by ID, the people's accounts some lines name so, and
// whether each is of the connection, as accountsOfEmails does by email.
func accountsOfIDs(app core.App, ids []string, connectionID string) (map[string]emailAccount, error) {
	accounts := map[string]emailAccount{}
	if len(ids) == 0 {
		return accounts, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	connected := `TRUE`
	if connectionID != "" {
		connected = connectionPersonSQL("[[user]].[[id]]")
	}
	found := []emailAccount{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]], [[user]].[[email]], ` + connected + ` AS [[connected]]
		FROM (SELECT DISTINCT [[value]] AS [[id]] FROM json_each({:ids})) [[given]]
		CROSS JOIN {{users}} [[user]] ON [[user]].[[id]] = [[given]].[[id]]
		JOIN {{leafen_administrator_account_states}} [[state]] ON [[state]].[[user_id]] = [[user]].[[id]]
		WHERE ` + leafen.PersonAccountSQL("[[user]]", "[[state]]")).
		Bind(dbx.Params{"ids": string(encoded), "connectionId": connectionID}).All(&found); err != nil {
		return nil, err
	}
	for _, account := range found {
		accounts[account.ID] = account
	}
	return accounts, nil
}

// listCompanyGroupCandidatesRoute finds the people a group its
// administrators keep can hold — any of the server's accounts for its own
// groups, the connection's people for a connection's — by the beginning of a
// word of their name or of an address (?query=), the first by name without
// it; listed says who is on the group already.
func listCompanyGroupCandidatesRoute(event *core.RequestEvent) error {
	group, access, err := administeredGroup(event, false)
	if err != nil {
		return companyGroupError(event, err, "group-candidates-group")
	}
	words := strings.TrimSpace(event.Request.URL.Query().Get("query"))
	if utf8.RuneCountInString(words) > companyGroupCandidatesFindRunes {
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeInvalidInput,
			fmt.Sprintf("Check query: it has at most %d characters.", companyGroupCandidatesFindRunes))
	}
	found, err := companyGroupCandidates(event.Request.Context(), event.App, group, access.ConnectionID, words)
	if err != nil {
		return ssoAPIError(event, err, "group-candidates")
	}
	return event.JSON(http.StatusOK, found)
}

func companyGroupCandidates(
	ctx context.Context, app core.App, group storedCompanyGroup, connectionID, words string,
) (leafen.CompanyGroupCandidatesResponse, error) {
	people, _ := companyGroupMembersOf(connectionID)
	params := dbx.Params{"groupId": group.ID, "generation": group.ActiveGeneration, "connectionId": people, "limit": companyGroupCandidatesPerFind + 1}
	filter := leafen.PersonAccountSQL("[[user]]", "[[state]]")
	if people != "" {
		filter += ` AND ` + connectionPersonSQL("[[user]].[[id]]")
	}
	if words != "" {
		filter += ` AND ` + leafen.AccountFoundSQL("[[user]]", words, params)
	}
	rows := []struct {
		companyGroupMember
		Listed bool `db:"listed"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], [[user]].[[email]],
			EXISTS (SELECT 1 FROM {{leafen_company_group_members}} [[member]]
				WHERE [[member]].[[group_id]] = {:groupId} AND [[member]].[[generation]] = {:generation} AND [[member]].[[user_id]] = [[user]].[[id]]
					AND ` + leafen.CompanyGroupMemberKeptSQL("[[member]]") + `) AS [[listed]]
		FROM {{users}} [[user]]
		JOIN {{leafen_administrator_account_states}} [[state]] ON [[state]].[[user_id]] = [[user]].[[id]]
		WHERE ` + filter + `
		ORDER BY lower([[user]].[[name]]), [[user]].[[id]] LIMIT {:limit}`).Bind(params).WithContext(ctx).All(&rows); err != nil {
		return leafen.CompanyGroupCandidatesResponse{}, err
	}
	response := leafen.CompanyGroupCandidatesResponse{People: []leafen.CompanyGroupCandidateResponse{}, HasMore: len(rows) > companyGroupCandidatesPerFind}
	rows = rows[:min(len(rows), companyGroupCandidatesPerFind)]
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	guests, err := leafen.GuestsOfServer(ctx, app, ids)
	if err != nil {
		return leafen.CompanyGroupCandidatesResponse{}, err
	}
	for _, row := range rows {
		response.People = append(response.People, leafen.CompanyGroupCandidateResponse{
			UserID: row.UserID, Name: row.Name, Email: row.Email, Guest: guests[row.UserID], Listed: row.Listed,
		})
	}
	return response, nil
}

// companyGroupMembersNamed are some of a group's people as its reads give
// them, each with whether they are a guest of the server.
func companyGroupMembersNamed(ctx context.Context, app core.App, rows []companyGroupMember) ([]leafen.CompanyGroupMemberResponse, error) {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	guests, err := leafen.GuestsOfServer(ctx, app, ids)
	if err != nil {
		return nil, err
	}
	members := make([]leafen.CompanyGroupMemberResponse, 0, len(rows))
	for _, row := range rows {
		members = append(members, leafen.CompanyGroupMemberResponse{UserID: row.UserID, Name: row.Name, Email: row.Email, Guest: guests[row.UserID]})
	}
	return members, nil
}

// companyGroupGuestsAdded are the guests of the server among the people a
// save put on a group, by name: who saved it hears what the group gives them
// as it is saved, those pasted by email too.
func companyGroupGuestsAdded(ctx context.Context, app core.App, added []string) ([]leafen.CompanyGroupMemberResponse, error) {
	guests, err := leafen.GuestsOfServer(ctx, app, added)
	if err != nil || len(guests) == 0 {
		return nil, err
	}
	encoded, err := json.Marshal(guests)
	if err != nil {
		return nil, err
	}
	rows := []companyGroupMember{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], [[user]].[[email]]
		FROM json_each({:guests}) [[guest]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[guest]].[[key]]
		ORDER BY lower([[user]].[[name]]), [[user]].[[id]]`).Bind(dbx.Params{"guests": string(encoded)}).WithContext(ctx).All(&rows); err != nil {
		return nil, err
	}
	named := make([]leafen.CompanyGroupMemberResponse, 0, len(rows))
	for _, row := range rows {
		named = append(named, leafen.CompanyGroupMemberResponse{UserID: row.UserID, Name: row.Name, Email: row.Email, Guest: true})
	}
	return named, nil
}
