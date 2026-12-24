package v3

import (
	"context"

	"leafen.org/leafen/internal/directory"
)

// peopleShown is how many people people.list names at once.
const peopleShown = 8

// sharesLooked is how many of a person's last shares are looked through for
// whom they share with often.
const sharesLooked = 200

// peopleSuggested are whom a person shares with often, by their last shares,
// the most often first, the last shared with first of those as often: they
// lead the people the share dialog lists before anything is typed. None where
// the person, or their organization, has suggestions off; the list is there
// without them.
func (api *API) peopleSuggested(ctx context.Context, sight directory.Sight, person member) ([]directory.Person, error) {
	values, err := api.directory.SettingFor(ctx, person.UserID, sharingSuggestions)
	if err != nil || !values.Flag("enableSharingSuggestions") {
		return nil, err
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT who FROM (
			SELECT substr(json_extract(detail, '$.addedPermissions[0].user.knownUser.personName'), length('people/') + 1) AS who, id
			FROM activities INDEXED BY activities_shares_by WHERE actor_id = ?1 AND action = 'permissionChange' ORDER BY time DESC LIMIT ?2)
		WHERE who <> '' AND who <> ?1 AND NOT EXISTS (SELECT 1 FROM user_settings WHERE user_id = ?1 AND sharing_suggestions = 0)
		GROUP BY who ORDER BY COUNT(*) DESC, MAX(id) DESC LIMIT ?3`, person.UserID, sharesLooked, peopleShown)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Those the person still finds.
	found, err := sight.ByID(ctx, ids...)
	if err != nil {
		return nil, err
	}
	often := []directory.Person{}
	for _, id := range ids {
		if each, finds := found[id]; finds {
			often = append(often, each)
		}
	}
	return often, nil
}
