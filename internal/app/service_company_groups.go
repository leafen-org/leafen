package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The company's groups as a service beside the documents reads them
// (account.Checks): each group not deleted, and whom it lists now — the
// members of its active generation, as the documents read an
// organization's groups (organization/company_groups.go).

func serviceCompanyGroups(ctx context.Context, app core.App) ([]account.CompanyGroup, error) {
	rows := []struct {
		ID      string `db:"id"`
		Name    string `db:"display_name"`
		Members int    `db:"members"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[group]].[[id]], [[group]].[[display_name]],
			(SELECT COUNT(*) FROM {{leafen_company_group_members}} [[member]] WHERE [[member]].[[group_id]] = [[group]].[[id]]
				AND [[member]].[[generation]] = [[group]].[[active_generation]]) AS [[members]]
		FROM {{leafen_company_groups}} [[group]]
		WHERE [[group]].[[deleted_at]] = 0 ORDER BY [[group]].[[normalized_name]], [[group]].[[id]]`).WithContext(ctx).All(&rows); err != nil {
		return nil, err
	}
	groups := make([]account.CompanyGroup, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, account.CompanyGroup{ID: row.ID, Name: row.Name, Members: row.Members})
	}
	return groups, nil
}

func serviceInCompanyGroups(ctx context.Context, app core.App, userID string) ([]string, error) {
	ids := []string{}
	err := app.DB().NewQuery(`SELECT [[group]].[[id]] FROM {{leafen_company_groups}} [[group]]
		JOIN {{leafen_company_group_members}} [[member]] ON [[member]].[[group_id]] = [[group]].[[id]]
			AND [[member]].[[generation]] = [[group]].[[active_generation]]
		WHERE [[group]].[[deleted_at]] = 0 AND [[member]].[[user_id]] = {:userId}`).
		Bind(dbx.Params{"userId": userID}).WithContext(ctx).Column(&ids)
	return ids, err
}
