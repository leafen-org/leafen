package v3

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory"
)

// Who had the imported items at the source, and sharing them so again. An
// import never shares anything by itself, nor tells anyone: it lists whom
// the items were shared with there — by their address there, with the person
// of this organization's drive who has the same one, if any — and shares
// them with those the person says, each address with whom it is here, and no
// notice of it. An address that is no one's here is told and left.

// sourcePerson is someone items were shared with at the source.
type sourcePerson struct {
	Type  string `json:"type"`
	At    string `json:"address,omitempty"`
	Name  string `json:"name,omitempty"`
	Items int64  `json:"items"`
	// Roles is how many items they had in each role.
	Roles map[string]int64 `json:"roles"`
	// Match is the member of the drive here who has the address.
	Match map[string]any `json:"match,omitempty"`
}

// eachShared reads the items of a place that are here and were shared at the
// source, folders before what they hold, a page at a time.
func (run *importRun) eachShared(ctx context.Context, q querier, after string, most int, each func(target, id string, facts *itemFacts) error) (string, int, error) {
	rows, err := q.QueryContext(ctx, `SELECT l.target, i.file_id, l.facts FROM import_listed l INDEXED BY import_listed_target
		JOIN import_items i ON i.place = l.place AND i.origin = l.target
		WHERE l.place = ? AND l.target > ? AND l.facts LIKE '%"shares":%' ORDER BY l.target LIMIT ?`, run.place, after, most)
	if err != nil {
		return after, 0, err
	}
	type shared struct{ target, id, facts string }
	var page []shared
	for rows.Next() {
		var one shared
		if err := rows.Scan(&one.target, &one.id, &one.facts); err != nil {
			rows.Close()
			return after, 0, err
		}
		page = append(page, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return after, 0, err
	}
	for _, one := range page {
		var facts itemFacts
		if json.Unmarshal([]byte(one.facts), &facts) == nil {
			if err := each(one.target, one.id, &facts); err != nil {
				return after, 0, err
			}
		}
		after = one.target
	}
	return after, len(page), nil
}

// importShares answers whom an import's items were shared with at the
// source, and who of them is here. With ready=true it refuses while they
// can't be shared again yet, for what asks its person first (drive-import-share).
func (api *API) importShares(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	one, err := api.importOf(ctx, api.store.DB(), person, request.PathValue("importId"))
	if err != nil {
		writeFailure(response, err)
		return
	}
	if one.state != "done" && request.URL.Query().Get("ready") == "true" {
		writeForbidden(response, "forbidden", "The import isn't done yet: share its items again once it is.")
		return
	}
	run := &importRun{api: api, id: one.id, userID: one.userID, person: person, source: one.source, place: one.folderID}
	found := map[string]*sourcePerson{}
	for after, count := "", 1; count > 0; {
		after, count, err = run.eachShared(ctx, api.store.DB(), after, 1000, func(_, _ string, facts *itemFacts) error {
			for _, share := range facts.Shares {
				key := share.Type + " " + share.Address + " " + share.Domain
				if found[key] == nil {
					found[key] = &sourcePerson{Type: share.Type, At: share.Address, Name: share.Name, Roles: map[string]int64{}}
					if share.Type == "domain" {
						found[key].At = share.Domain
					}
				}
				found[key].Items++
				found[key].Roles[share.Role]++
			}
			return nil
		})
		if err != nil {
			writeBackendError(response)
			return
		}
	}
	list := make([]*sourcePerson, 0, len(found))
	for _, each := range found {
		if each.Type == "user" {
			if each.Match, err = api.hereBy(ctx, person, each.At); err != nil {
				writeBackendError(response)
				return
			}
		}
		list = append(list, each)
	}
	slices.SortFunc(list, func(a, b *sourcePerson) int {
		if a.Items != b.Items {
			return int(b.Items - a.Items)
		}
		return strings.Compare(a.Type+a.At, b.Type+b.At)
	})
	writeJSON(response, http.StatusOK, map[string]any{"kind": "drive#importShareList", "importId": one.id, "people": list, "shared": one.shared})
}

// hereBy is the person of the organization who has an address, as the share
// dialog shows them to whoever asks: one the server has proven it theirs, or,
// with proven false, one who only gave it — on a server that sends no mail
// nobody's is proven —, for the person to say whether it is them. Whether a
// guest has an account with the address isn't said.
func (api *API) hereBy(ctx context.Context, person member, address string) (map[string]any, error) {
	if address == "" {
		return nil, nil
	}
	sight, err := api.directory.Visible(ctx, person.UserID)
	if err != nil {
		return nil, err
	}
	id, proven, err := api.accountOf(ctx, address)
	if err != nil {
		return nil, err
	}
	var match directory.Person
	if proven {
		outside, err := api.isOutside(ctx, id)
		if err != nil || outside {
			return nil, err
		}
		found, err := sight.ByID(ctx, id)
		if err != nil {
			return nil, err
		}
		match = found[id]
	} else {
		found, err := sight.Find(ctx, address, 8)
		if err != nil {
			return nil, err
		}
		for _, each := range found {
			if strings.EqualFold(each.Email, address) {
				match = each
			}
		}
	}
	if match.ID == "" {
		return nil, nil
	}
	return map[string]any{"permissionId": match.ID, "displayName": match.Name, "emailAddress": match.Email, "me": match.ID == person.UserID, "proven": proven}, nil
}

// whoHere is a share with whom a person names here for someone at the
// source: by an address, or by the ID of an account or of one of the
// company's groups they find.
func (api *API) whoHere(ctx context.Context, person member, here string) (permissionInput, error) {
	given := permissionInput{Type: "user", EmailAddress: here}
	if strings.Contains(here, "@") {
		return given, nil
	}
	_, found, err := api.personFor(ctx, person, here)
	if err != nil || found && here != "" {
		return given, err
	}
	group, err := api.groupFor(ctx, person, here)
	if failed := notRefused(err); failed != nil {
		return given, failed
	}
	if err != nil || group.ID != here {
		return given, invalid("Not an address, nor the ID of an account or a group: " + here + ".")
	}
	return permissionInput{Type: "group", GroupID: here}, nil
}

// notRefused is an error that is the drive's own failure, nil for a refusal.
func notRefused(err error) error {
	var refused *apiError
	if errors.As(err, &refused) {
		return nil
	}
	return err
}

// sharesWanted is the sharing a person asked an import to make again.
type sharesWanted struct {
	// People are the addresses at the source to share with, each with whom
	// it is here: an address, or the ID of an account or a group (whoHere).
	People map[string]string `json:"people"`
	// Links shares by link what was, Organization with the organization what
	// was shared with a domain.
	Links        bool `json:"links"`
	Organization bool `json:"organization"`
}

// makeShares has an import share its items again as asked, on the server's
// own: the answer is the import, which goes on until it is done.
func (api *API) makeShares(response http.ResponseWriter, request *http.Request, person member) {
	var wanted sharesWanted
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if len(wanted.People) == 0 && !wanted.Links && !wanted.Organization {
		writeInvalid(response, "Say whom to share with: people, each address at the source with the address here, links or organization.")
		return
	}
	people := map[string]string{}
	ctx := request.Context()
	for at, here := range wanted.People {
		here = strings.TrimSpace(here)
		if _, err := api.whoHere(ctx, person, here); err != nil {
			writeFailure(response, err)
			return
		}
		people[strings.ToLower(strings.TrimSpace(at))] = here
	}
	wanted.People = people
	id := request.PathValue("importId")
	one, err := api.importOf(ctx, api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if one.state != "done" {
		writeFailure(response, &apiError{status: http.StatusConflict, reason: "conflict", message: "The import isn't done yet."})
		return
	}
	asked, _ := json.Marshal(wanted)
	if _, err := api.store.DB().ExecContext(ctx, `UPDATE imports SET state = 'waiting', reason = '', shares_wanted = ?, shares_after = '', dismissed = 0,
		finished_time = NULL, updated_time = ? WHERE id = ? AND state = 'done'`, string(asked), Now(), id); err != nil {
		writeBackendError(response)
		return
	}
	api.importSoon()
	api.answerImport(response, request, person, id)
}

// share makes the sharing the person asked for again, folders first, so
// what is in one shared isn't shared once more for each file.
func (run *importRun) share(ctx context.Context) error {
	var asked, after string
	if err := run.api.store.DB().QueryRowContext(ctx, `SELECT shares_wanted, shares_after FROM imports WHERE id = ?`, run.id).Scan(&asked, &after); err != nil {
		return err
	}
	if asked == "" {
		return nil
	}
	var wanted sharesWanted
	if err := json.Unmarshal([]byte(asked), &wanted); err != nil {
		return err
	}
	people := map[string]permissionInput{}
	for at, here := range wanted.People {
		// One who can't be named any more is refused as they are shared with, and told.
		given, err := run.api.whoHere(ctx, run.person, here)
		if notRefused(err) != nil {
			return err
		}
		people[at] = given
	}
	for {
		count := 0
		err := run.commit(ctx, func(q querier, tally *importTally) error {
			var err error
			after, count, err = run.eachShared(ctx, q, after, run.turns.size(), func(target, id string, facts *itemFacts) error {
				return run.shareItem(ctx, q, strings.TrimSuffix(target, "/"), id, facts, people, wanted, tally)
			})
			if err == nil && count > 0 {
				_, err = q.ExecContext(ctx, `UPDATE imports SET shares_after = ? WHERE id = ?`, after, run.id)
			} else if err == nil {
				_, err = q.ExecContext(ctx, `UPDATE imports SET shares_wanted = '', shares_after = '' WHERE id = ?`, run.id)
			}
			return err
		})
		if err != nil || count == 0 {
			return err
		}
		if err := run.turns.next(ctx); err != nil {
			return err
		}
	}
}

// shareItem shares one item as it was at the source, with those asked for;
// what can't be is told.
func (run *importRun) shareItem(ctx context.Context, q querier, at, id string, facts *itemFacts, people map[string]permissionInput, wanted sharesWanted,
	tally *importTally) error {
	for _, share := range facts.Shares {
		input := permissionInput{Type: share.Type, Role: share.Role, unlisted: true}
		switch share.Type {
		case "user", "group":
			here, asked := people[share.Address]
			if !asked && share.Type == "user" && run.settings.Unmapped != "" {
				var err error
				if here, asked, err = run.unnamed(ctx, people, share.Address); err != nil {
					return err
				}
			}
			if !asked {
				continue
			}
			input.Type, input.EmailAddress, input.GroupID = here.Type, here.EmailAddress, here.GroupID
		case "anyone":
			if !wanted.Links {
				continue
			}
		case "domain":
			if !wanted.Organization {
				continue
			}
		default:
			continue
		}
		item, role, err := run.api.find(ctx, q, run.person, id, "reader")
		if errors.Is(err, errNotFound) || err == nil && item.Trashed {
			return nil
		}
		if err != nil {
			return err
		}
		held, err := run.api.heldAlready(ctx, q, run.person, item, input)
		if err != nil {
			return err
		}
		if held {
			continue
		}
		if _, err := q.ExecContext(ctx, `SAVEPOINT import_share`); err != nil {
			return err
		}
		if _, err = run.api.grant(ctx, q, run.person, item, role, input, false, false); err == nil {
			tally.shared++
			if _, err := q.ExecContext(ctx, `RELEASE import_share`); err != nil {
				return err
			}
			continue
		}
		if _, undone := q.ExecContext(ctx, `ROLLBACK TO import_share; RELEASE import_share`); undone != nil {
			return errors.Join(err, undone)
		}
		var refused *apiError
		if !errors.As(err, &refused) {
			return err
		}
		whom := input.EmailAddress
		if whom == "" {
			whom = input.Type
		}
		tally.left(at, "notShared", whom+": "+refused.message, 1)
	}
	return nil
}

// heldAlready says whether whom an item would be shared with has it already
// in that role or a higher one: its own sharing's, or a folder's above it.
func (api *API) heldAlready(ctx context.Context, q querier, person member, item *file, input permissionInput) (bool, error) {
	if input.Type == "user" {
		id, found, err := api.personFor(ctx, person, input.EmailAddress)
		if err != nil || !found {
			return false, err
		}
		if item.Owner.Valid && item.Owner.String == id {
			return true, nil
		}
		other := member{organizationID: person.organizationID}
		other.UserID = id
		held, _, err := api.heldRole(ctx, q, other, item.ID, item.Parent, item.InheritedOff, true)
		return roleRank[held] >= roleRank[input.Role], err
	}
	perms, err := api.permissionsOf(ctx, q, item)
	for _, perm := range perms {
		if perm.kind == input.Type && perm.groupID == input.GroupID && roleRank[perm.role] >= roleRank[input.Role] {
			return true, nil
		}
	}
	return false, err
}
