package v3

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory"
)

// peopleNamedMost is how many people and groups people.list is asked to name at once.
const peopleNamedMost = 200

// people answers people.list (contracts/drive-people-wire.json): the people
// a person may share with, by the beginning of a word of their name or of an
// address: a resource of Leafen's own, for the share dialog — those of the
// organization the person finds (directory.Visible), whether or not they have
// opened the drive. Before anything is typed they are those people by name,
// after whom the person shares with often (peopleSuggested). Asked by IDs, it
// names those (peopleNamed).
func (api *API) people(response http.ResponseWriter, request *http.Request, person member) {
	if asked := request.URL.Query(); asked.Has("id") || asked.Has("groupId") {
		api.peopleNamed(response, request, person)
		return
	}
	ctx := request.Context()
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	text := strings.TrimSpace(request.URL.Query().Get("query"))
	often := []directory.Person{}
	if text == "" {
		if often, err = api.peopleSuggested(ctx, sight, person); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	// More than are shown, as the person themselves and those shared with often may be among them.
	found, err := sight.Find(ctx, text, peopleShown+1+len(often))
	if err != nil {
		writeBackendError(response, err)
		return
	}
	list, listed := []personWire{}, map[string]bool{person.UserID: true}
	for _, each := range append(often, found...) {
		// Someone with no address is picked by their account, as anyone is.
		if listed[each.ID] || len(list) == peopleShown {
			continue
		}
		listed[each.ID] = true
		list = append(list, personOf(each))
	}
	// The company's groups come beside them, by name, once something is
	// typed: a share with one names it by its ID.
	named := []groupWire{}
	if text != "" {
		groups, err := sight.Groups(ctx, text, 5)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		for _, group := range groups {
			named = append(named, groupOf(group))
		}
	}
	writeFields(response, "*", personListWire{Kind: "drive#personList", People: list, Groups: named})
}

// peopleNamed answers people.list for accounts and groups named by their IDs
// (id, groupId): those of them the person finds, as the directory shows them,
// for a screen that holds IDs alone — a search opened from its address — to
// call them by name. One they don't find is left out, as one who isn't there.
func (api *API) peopleNamed(response http.ResponseWriter, request *http.Request, person member) {
	ctx, query := request.Context(), request.URL.Query()
	if len(query["id"])+len(query["groupId"]) > peopleNamedMost {
		writeInvalid(response, "At most "+itoa(peopleNamedMost)+" people and groups are named at once.")
		return
	}
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	found, err := sight.ByID(ctx, query["id"]...)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	groups, err := sight.GroupsByID(ctx, query["groupId"]...)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	list, named := []personWire{}, []groupWire{}
	for _, id := range slices.Sorted(maps.Keys(found)) {
		list = append(list, personOf(found[id]))
	}
	for _, group := range groups {
		named = append(named, groupOf(group))
	}
	writeFields(response, "*", personListWire{Kind: "drive#personList", People: list, Groups: named})
}

// personOf is someone of the organization as the directory shows them.
func personOf(found directory.Person) personWire {
	return personWire{Kind: "drive#person", PermissionID: found.ID, DisplayName: found.Name, EmailAddress: found.Email, PhotoLink: found.Photo}
}

// groupOf is one of the company's groups the person finds.
func groupOf(found directory.Group) groupWire {
	return groupWire{Kind: "drive#group", GroupID: found.ID, DisplayName: found.Name, MemberCount: found.Members}
}
