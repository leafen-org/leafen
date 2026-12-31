package v1

import (
	"cmp"
	"maps"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// The organization's own domains, as Google's domains.list answers them:
// those its people's addresses are at — each one's sign-in address and the
// others the server has proven theirs —, a guest's left out. They are where
// an address of the organization's own can be, so where a setting that names
// one of them, as a data import's domain for the addresses nobody named,
// finds its people. The server keeps addresses, not domains (sign-in and its
// domains are the server's), so none is said to be verified; the primary is
// the domain of the most people, the first by name among as many, and comes
// first, the others after it by name.

func (api *API) listOwnDomains(response http.ResponseWriter, request *http.Request) {
	if _, ok := api.organization(response, request, request.PathValue("customer")); !ok {
		return
	}
	people := map[string]int{}
	wanted := account.AccountsWanted{Most: account.MostAccounts}
	for {
		page, err := api.accounts(request.Context(), wanted)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		for _, person := range page {
			if person.Guest {
				continue
			}
			counted := map[string]bool{}
			for _, address := range append([]string{person.Email}, person.Addresses...) {
				_, domain, found := strings.Cut(strings.ToLower(strings.TrimSpace(address)), "@")
				if found && domain != "" && !counted[domain] {
					counted[domain] = true
					people[domain]++
				}
			}
		}
		if len(page) < wanted.Most {
			break
		}
		wanted.After = page[len(page)-1].After()
	}
	names := slices.Sorted(maps.Keys(people))
	if len(names) > 1 {
		primary := slices.MaxFunc(names, func(one, other string) int {
			return cmp.Or(cmp.Compare(people[one], people[other]), strings.Compare(other, one))
		})
		names = append([]string{primary}, slices.DeleteFunc(names, func(name string) bool { return name == primary })...)
	}
	domains := make([]domainWire, 0, len(names))
	for at, name := range names {
		domains = append(domains, domainWire{DomainName: name, IsPrimary: at == 0, Kind: "admin#directory#domain"})
	}
	writeJSON(response, http.StatusOK, domainsWire{Domains: domains, Kind: "admin#directory#domains"})
}
