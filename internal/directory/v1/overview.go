package v1

import (
	"context"
	"net/http"
	"sync"

	"leafen.org/leafen/internal/account"
)

// The overview is how many people and groups the organization has, and how
// many people each unit holds itself (contracts/directory-overview-wire.json).
// Counting goes through every account, so one count is kept until the
// organization or its accounts change (directory.Version).

type countedOverview struct {
	sync.Mutex
	version string
	counted overviewWire
}

func (api *API) getOverview(response http.ResponseWriter, request *http.Request) {
	counted, err := api.count(request.Context())
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, counted)
}

func (api *API) count(ctx context.Context) (overviewWire, error) {
	version, err := api.directory.Version(ctx)
	if err != nil {
		return overviewWire{}, err
	}
	api.overview.Lock()
	defer api.overview.Unlock()
	if api.overview.version == version {
		return api.overview.counted, nil
	}
	counted := overviewWire{Units: map[string]int{}}
	for wanted := (account.AccountsWanted{Most: account.MostAccounts}); ; {
		people, err := api.accounts(ctx, wanted)
		if err != nil {
			return overviewWire{}, err
		}
		for _, person := range people {
			unit, err := api.directory.UnitOfAccount(ctx, person)
			if err != nil {
				return overviewWire{}, err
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
		return overviewWire{}, err
	}
	counted.Groups = len(groups)
	api.overview.version, api.overview.counted = version, counted
	return counted, nil
}
