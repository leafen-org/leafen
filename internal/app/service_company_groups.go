package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The company's groups as a service beside the documents reads them
// (account.Checks): each group not deleted, and whom it lists now — the
// members of its active generation, as the documents read an
// organization's groups (organization/company_groups.go).

func serviceCompanyGroups(ctx context.Context, app core.App) ([]account.CompanyGroup, error) {
	return readServiceCompanyGroups(app.DB().NewQuery(`SELECT [[group]].[[id]], [[group]].[[display_name]] AS [[own]],
			` + companyGroupCalledSQL("[[group]]", everyCompanyGroup) + ` AS [[name]],
			(SELECT COUNT(*) FROM {{leafen_company_group_members}} [[member]] WHERE [[member]].[[group_id]] = [[group]].[[id]]
				AND ` + companyGroupMemberNowSQL("[[member]]", "[[group]]") + `) AS [[members]]
		FROM {{leafen_company_groups}} [[group]]
		WHERE [[group]].[[deleted_at]] = 0 ORDER BY [[group]].[[normalized_name]], [[group]].[[id]]`).WithContext(ctx))
}

// serviceCompanyGroupsAmong are the groups at least one of the people named
// is in, each with how many of them are: what an organization of those people
// may show (account.Checks.CompanyGroupsAmong). It starts from the people and
// looks each up in the groups' index by person, so it costs what the people's
// own groups do, not what the server's do.
func serviceCompanyGroupsAmong(ctx context.Context, app core.App, people []string) ([]account.CompanyGroup, error) {
	if len(people) == 0 {
		return []account.CompanyGroup{}, nil
	}
	named, err := json.Marshal(people)
	if err != nil {
		return nil, err
	}
	among := func(id string) string {
		return `EXISTS (SELECT 1 FROM {{leafen_company_group_members}} [[seat]]
			JOIN {{leafen_company_groups}} [[seated]] ON [[seated]].[[id]] = [[seat]].[[group_id]] AND ` + companyGroupMemberNowSQL("[[seat]]", "[[seated]]") + `
			WHERE [[seat]].[[group_id]] = ` + id + ` AND [[seat]].[[user_id]] IN (SELECT [[value]] FROM json_each({:people})))`
	}
	return readServiceCompanyGroups(app.DB().NewQuery(`SELECT [[group]].[[id]], [[group]].[[display_name]] AS [[own]],
			` + companyGroupCalledSQL("[[group]]", among) + ` AS [[name]], COUNT(*) AS [[members]]
		FROM (SELECT DISTINCT [[value]] AS [[user_id]] FROM json_each({:people})) [[person]]
		CROSS JOIN {{leafen_company_group_members}} [[member]] ON [[member]].[[user_id]] = [[person]].[[user_id]]
		JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[member]].[[group_id]]
			AND [[group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL("[[member]]", "[[group]]") + `
		GROUP BY [[group]].[[id]] ORDER BY [[group]].[[normalized_name]], [[group]].[[id]]`).
		Bind(dbx.Params{"people": string(named)}).WithContext(ctx))
}

func readServiceCompanyGroups(query *dbx.Query) ([]account.CompanyGroup, error) {
	rows := []struct {
		ID      string `db:"id"`
		Name    string `db:"name"`
		Own     string `db:"own"`
		Members int    `db:"members"`
	}{}
	if err := query.All(&rows); err != nil {
		return nil, err
	}
	groups := make([]account.CompanyGroup, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, account.CompanyGroup{ID: row.ID, Name: row.Name, Own: row.Own, Members: row.Members})
	}
	return groups, nil
}

func serviceInCompanyGroups(ctx context.Context, app core.App, userID string) ([]string, error) {
	ids := []string{}
	err := app.DB().NewQuery(`SELECT [[group]].[[id]] FROM {{leafen_company_groups}} [[group]]
		JOIN {{leafen_company_group_members}} [[member]] ON [[member]].[[group_id]] = [[group]].[[id]]
			AND ` + companyGroupMemberNowSQL("[[member]]", "[[group]]") + `
		WHERE [[group]].[[deleted_at]] = 0 AND [[member]].[[user_id]] = {:userId}`).
		Bind(dbx.Params{"userId": userID}).WithContext(ctx).Column(&ids)
	return ids, err
}
