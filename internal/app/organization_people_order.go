package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The organization's people come, wherever they are found or listed by name
// — a people search and its pickers, a guest's, the people an app may name —
// in the order a reader of a language reads names (peopleNameOrder): the
// order the members table sorts by on a screen in that language, numbers by
// their value. Read by the bytes of their lowered names, "Person 991" stood
// between "Person 9909" and "Person 9910" (2026-12-13). Only the reader's
// language can order names, so each read orders all who answer it and
// gives those it shows.

// organizationPersonPlace is where a person stands in that order: by the
// name they are shown by, then by their account.
type organizationPersonPlace struct {
	name   peopleNameKey
	userID string
}

func compareOrganizationPersonPlaces(left, right organizationPersonPlace) int {
	if byName := comparePeopleNameKeys(left.name, right.name); byName != 0 {
		return byName
	}
	return strings.Compare(left.userID, right.userID)
}

// organizationPeopleOrder is how a read orders people: by names as a
// reader of Locale reads them (a language tag; empty reads Unicode's root
// order), a person without a name by their email where EmailShown — as a
// list that shows addresses names them — and otherwise ahead of the names,
// as a list without addresses shows them nameless. EmailShown is also
// whether the words asked find people by their addresses: where others'
// aren't shown, ReaderID, who is shown their own, is found by it alone
// (findsByAddress).
type organizationPeopleOrder struct {
	Locale     string
	EmailShown bool
	ReaderID   string
}

// organizationPersonLabel is what a person is ordered by: their name, else
// their email where it is shown.
func organizationPersonLabel(person storedOrganizationPerson, emailShown bool) string {
	if strings.TrimSpace(person.DisplayName) == "" && emailShown {
		return person.Email
	}
	return person.DisplayName
}

// readOrganizationPeopleInNameOrder reads the organization's active people
// who answer query (everyone when there is none: whose name or a proven
// address of theirs the reader is shown holds it, organizationPersonHolds),
// only those among ids when given and without the accounts installed apps act as with
// peopleOnly, in order (organizationPeopleOrder), each with its place. It reads
// what orders and finds them only — their account, name, email and role —
// and fillOrganizationPeople the rest of those a list shows.
func readOrganizationPeopleInNameOrder(
	app core.App, organizationID, query string, ids []string, peopleOnly bool, order organizationPeopleOrder,
) ([]storedOrganizationPerson, error) {
	among := ""
	typed := peopleSearchTyped(query)
	params := dbx.Params{"organizationId": organizationID, "query": typed, "wide": peopleSearchWide}
	if peopleOnly {
		among = ` AND NOT ` + integrationAccountSQL("[[membership]].[[user]]")
	}
	if ids != nil {
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		among += ` AND [[membership]].[[user]] IN (SELECT [[value]] FROM json_each({:ids}))`
		params["ids"] = string(encoded)
	}
	// With a query, those who may answer it: whose name or a proven address
	// holds it as lower() lowers them, or holds a letter past ASCII
	// (peopleSearchWide); organizationPeopleHolding keeps those who do.
	read, err := app.DB().NewQuery(`
		SELECT [[membership]].[[user]], [[user]].[[name]], [[user]].[[email]], [[membership]].[[role]]
		FROM {{leafen_organization_memberships}} [[membership]]
			INDEXED BY [[idx_leafen_organization_memberships_org_user]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user]]
		JOIN {{leafen_account_profile_state}} [[profile]] ON [[profile]].[[user_id]]=[[membership]].[[user]]
		WHERE [[membership]].[[organization]]={:organizationId}
			AND [[membership]].[[status]]='active'
			AND ({:query}='' OR instr(lower([[user]].[[name]]), {:query})>0 OR [[user]].[[name]] GLOB {:wide}
				OR ` + findsByAddressSQL("[[user]].[[id]]", params, order.EmailShown, order.ReaderID) + ` AND EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[address]]
					WHERE [[address]].[[user_id]] = [[user]].[[id]] AND ` + provenAccountEmailSQL("[[address]].") + `
					AND (instr(lower([[address]].[[email]]), {:query})>0 OR [[address]].[[email]] GLOB {:wide})))` + among,
	).Bind(params).Rows()
	if err != nil {
		return nil, err
	}
	// Scanned by hand: an organization of 10,000 is read whole for each
	// search, and a struct mapped by its tags for each row took longer than
	// ordering them.
	rows := []storedOrganizationPerson{}
	for read.Next() {
		person := storedOrganizationPerson{Status: organizationMemberStatusActive}
		if err := read.Scan(&person.UserID, &person.DisplayName, &person.Email, &person.OrganizationRole); err != nil {
			read.Close()
			return nil, err
		}
		rows = append(rows, person)
	}
	if err := read.Close(); err != nil {
		return nil, err
	}
	if err := read.Err(); err != nil {
		return nil, err
	}
	if typed != "" {
		if rows, err = organizationPeopleHolding(app, rows, query, order); err != nil {
			return nil, err
		}
	}
	names := newPeopleNameOrder(order.Locale)
	for index := range rows {
		rows[index].place = organizationPersonPlace{name: names.key(organizationPersonLabel(rows[index], order.EmailShown)), userID: rows[index].UserID}
	}
	slices.SortFunc(rows, func(left, right storedOrganizationPerson) int {
		return compareOrganizationPersonPlaces(left.place, right.place)
	})
	return rows, nil
}

// fillOrganizationPeople reads the picture and profile revision of the
// people a list shows, in place.
func fillOrganizationPeople(app core.App, people []storedOrganizationPerson) error {
	if len(people) == 0 {
		return nil
	}
	ids := make([]string, 0, len(people))
	for _, person := range people {
		ids = append(ids, person.UserID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	found := []struct {
		UserID   string `db:"user_id"`
		Avatar   string `db:"avatar"`
		Revision int    `db:"revision"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[profile_avatar]] AS [[avatar]], [[profile]].[[revision]]
		FROM {{users}} [[user]]
		JOIN {{leafen_account_profile_state}} [[profile]] ON [[profile]].[[user_id]]=[[user]].[[id]]
		WHERE [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(dbx.Params{"ids": string(encoded)}).All(&found); err != nil {
		return err
	}
	byID := make(map[string]int, len(people))
	for index, person := range people {
		byID[person.UserID] = index
	}
	for _, row := range found {
		if index, ok := byID[row.UserID]; ok {
			people[index].Avatar, people[index].Revision = row.Avatar, row.Revision
		}
	}
	return nil
}

// organizationPeopleHolding keeps, of the people read for a query, those who
// answer it: whose name holds it, or else a proven address of theirs the
// reader is shown, read in one go for those whose name doesn't.
func organizationPeopleHolding(app core.App, rows []storedOrganizationPerson, query string, order organizationPeopleOrder) ([]storedOrganizationPerson, error) {
	kept := make([]storedOrganizationPerson, 0, len(rows))
	rest := []string{}
	for _, row := range rows {
		if personNameHolds(row.DisplayName, query) {
			kept = append(kept, row)
		} else if findsByAddress(order.EmailShown, order.ReaderID, row.UserID) {
			rest = append(rest, row.UserID)
		}
	}
	if len(rest) == 0 {
		return kept, nil
	}
	encoded, err := json.Marshal(rest)
	if err != nil {
		return nil, err
	}
	found := []struct {
		UserID string `db:"user_id"`
		Email  string `db:"email"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[address]].[[user_id]], [[address]].[[email]]
		FROM {{leafen_account_emails}} [[address]]
		WHERE [[address]].[[user_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND ` + provenAccountEmailSQL("[[address]].") + `
			AND (instr(lower([[address]].[[email]]), {:query})>0 OR [[address]].[[email]] GLOB {:wide})`).Bind(dbx.Params{
		"ids": string(encoded), "query": peopleSearchTyped(query), "wide": peopleSearchWide,
	}).All(&found); err != nil {
		return nil, err
	}
	addresses := map[string][]string{}
	for _, address := range found {
		addresses[address.UserID] = append(addresses[address.UserID], address.Email)
	}
	for _, row := range rows {
		if held := addresses[row.UserID]; len(held) > 0 {
			row.ProvenEmails = strings.Join(held, "\n")
			if organizationPersonHolds(row, query) {
				kept = append(kept, row)
			}
		}
	}
	return kept, nil
}

// organizationPeopleAfter is where, in people as
// readOrganizationPeopleInNameOrder orders them, those past after start.
func organizationPeopleAfter(people []storedOrganizationPerson, after organizationPersonPlace) int {
	start, _ := slices.BinarySearchFunc(people, after, func(person storedOrganizationPerson, place organizationPersonPlace) int {
		return compareOrganizationPersonPlaces(person.place, place)
	})
	for start < len(people) && compareOrganizationPersonPlaces(people[start].place, after) <= 0 {
		start++
	}
	return start
}
