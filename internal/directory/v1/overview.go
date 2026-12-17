package v1

import (
	"context"
	"net/http"
	"sync"

	"leafen.org/leafen/internal/account"
)

// overview is how many people and groups the organization has, and how many
// people each unit holds itself: what the admin console's first page and
// its units say beside Google's API, which counts none. Counting goes
// through every account, so one count is kept until the organization or its
// accounts change (directory.Version).
type overview struct {
	Users     int `json:"users"`
	Suspended int `json:"suspendedUsers"`
	Groups    int `json:"groups"`
	// Units are the people in each unit, not those in the units below it,
	// by the unit's ID.
	Units map[string]int `json:"usersByOrgUnit"`
}

type countedOverview struct {
	sync.Mutex
	version string
	counted overview
}

func (api *API) getOverview(response http.ResponseWriter, request *http.Request) {
	counted, err := api.count(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, counted)
}

func (api *API) count(ctx context.Context) (overview, error) {
	version, err := api.directory.Version(ctx)
	if err != nil {
		return overview{}, err
	}
	api.overview.Lock()
	defer api.overview.Unlock()
	if api.overview.version == version {
		return api.overview.counted, nil
	}
	counted := overview{Units: map[string]int{}}
	for wanted := (account.AccountsWanted{Most: account.MostAccounts}); ; {
		people, err := api.accounts(ctx, wanted)
		if err != nil {
			return overview{}, err
		}
		for _, person := range people {
			unit, err := api.directory.UnitOfAccount(ctx, person)
			if err != nil {
				return overview{}, err
			}
			counted.Units[unit]++
			counted.Users++
			if person.Suspended {
				counted.Suspended++
			}
		}
		if len(people) < wanted.Most {
			break
		}
		wanted.After = people[len(people)-1].After()
	}
	groups, err := api.groups(ctx)
	if err != nil {
		return overview{}, err
	}
	counted.Groups = len(groups)
	api.overview.version, api.overview.counted = version, counted
	return counted, nil
}
