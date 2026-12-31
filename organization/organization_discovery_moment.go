package organization

import (
	"encoding/json"
	"slices"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An evidence export reads the organization at one moment, however long it
// takes and whatever people write meanwhile (leafen.ExportMomentAt): what is
// deleted as it is made is in it still, nothing is in it twice, and the file
// says when that was (asOf). It used to stop at the first letter anyone in the
// organization wrote, so one people were at work in never had its evidence
// made. Its turns read without the write connection, and hold it for as long as
// keeping what they read takes.
//
// Whether its maker still may is read as things are now, each turn: a role
// taken away as it is made ends it. The moment is this process's, so an export
// taken up again after the server started, or begun by an earlier version,
// starts over at a new one.

// organizationDiscoveryMoment is the moment an export reads at, with what it
// keeps beside it.
type organizationDiscoveryMoment struct {
	*leafen.ExportMoment
	// began says the parts the export has were read at this moment.
	began bool
	found organizationDiscoveryFound
}

func organizationDiscoveryMomentAt(app core.App, exportID string) (*organizationDiscoveryMoment, error) {
	opened, err := leafen.ExportMomentAt(app, exportID)
	if err != nil {
		return nil, err
	}
	// Read as it went on, a file would be of no one time.
	if opened == nil {
		return nil, errOrganizationDiscoveryUnavailable
	}
	moment, kept := opened.Kept.(*organizationDiscoveryMoment)
	if !kept {
		moment = &organizationDiscoveryMoment{ExportMoment: opened, found: organizationDiscoveryFound{pages: map[string]bool{}}}
		opened.Kept = moment
	}
	return moment, nil
}

// fromTheStart is the export's payload before its first window at a moment, in
// the form this version captures. Its revision goes on: who waits for the
// export takes one that went back for another export's.
func (payload organizationDiscoveryExportJobPayload) fromTheStart(moment *organizationDiscoveryMoment) (organizationDiscoveryExportJobPayload, error) {
	revision, err := loadOrganizationDiscoveryRevision(moment.App(), payload.OrganizationID)
	filter := payload.Filter
	// One asked for before there was a choice.
	if filter.Query != "" && filter.Extent == "" {
		filter.Extent = leafen.OrganizationDiscoveryExtentPage
	}
	return organizationDiscoveryExportJobPayload{
		FormatVersion:  organizationDiscoveryExportPayloadFormat,
		OrganizationID: payload.OrganizationID, MutationID: payload.MutationID, RequestHash: payload.RequestHash,
		Format: payload.Format, Filter: filter, SourceRevision: revision, AsOf: moment.Taken().UnixMilli(),
		Revision: payload.Revision, Phase: leafen.OrganizationDiscoveryExportPhaseCapture,
		Entity:  organizationDiscoveryEntityPages,
		Finding: filter.Extent == leafen.OrganizationDiscoveryExtentPage, Korean: payload.Korean,
	}, err
}

// organizationDiscoveryFound is the pages a search by page has found. They
// stay with the moment they were found at, which reads nothing written since.
type organizationDiscoveryFound struct {
	pages map[string]bool
	// sorted and encoded are of all of them, from when they are taken whole.
	sorted  []string
	encoded string
}

// note keeps the pages a window's items were found on. Each is an item of the
// file at least, so more of them than a file holds is told at once.
func (found *organizationDiscoveryFound) note(items []discoveryItem) error {
	for _, item := range items {
		if item.PageID != "" {
			found.pages[item.PageID] = true
		}
	}
	if len(found.pages) > leafen.OrganizationDiscoveryMaximumItems {
		return errOrganizationDiscoveryTooLarge
	}
	return nil
}

func (found *organizationDiscoveryFound) all() []string {
	if found.sorted == nil {
		found.sorted = make([]string, 0, len(found.pages))
		for page := range found.pages {
			found.sorted = append(found.sorted, page)
		}
		slices.Sort(found.sorted)
	}
	return found.sorted
}

// among is all of them for an SQL statement to read.
func (found *organizationDiscoveryFound) among() string {
	if found.encoded == "" {
		found.encoded = organizationDiscoveryIDs(found.all())
	}
	return found.encoded
}

// after is the next of them after a page, at most so many.
func (found *organizationDiscoveryFound) after(page string, most int) []string {
	all := found.all()
	at, there := slices.BinarySearch(all, page)
	if there {
		at++
	}
	return all[at:min(at+most, len(all))]
}

func organizationDiscoveryIDs(ids []string) string {
	// dropped error: a list of texts is always written
	encoded, _ := json.Marshal(ids)
	return string(encoded)
}

// organizationDiscoveryPagesRead is how many pages a read of the next one goes
// through at a time where some are passed over.
const organizationDiscoveryPagesRead = 100

// nextPage is the workspace's next page after one that stands a test, SQL on
// [[page]]: of pages taken whole the next one found; and, where known pages are
// passed over, the first time over the next not found yet.
func (now organizationDiscoveryNow) nextPage(
	app core.App, workspaceID, after, test string, params dbx.Params, passKnown bool,
) (string, bool, error) {
	passKnown = passKnown && now.finding
	limit, among := 1, ""
	if passKnown {
		limit = organizationDiscoveryPagesRead
	}
	if now.whole {
		among = ` AND [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:among}))`
	}
	for {
		next := []string{}
		params["workspaceId"], params["after"], params["limit"] = workspaceID, after, limit
		if now.whole {
			if next = now.moment.found.after(after, organizationDiscoveryPagesRead); len(next) == 0 {
				return "", false, nil
			}
			params["among"], after = organizationDiscoveryIDs(next), next[len(next)-1]
			next = []string{}
		}
		if err := app.DB().NewQuery(`
			SELECT [[page]].[[id]] FROM {{leafen_pages}} [[page]]
			WHERE [[page]].[[workspace]]={:workspaceId} AND [[page]].[[id]]>{:after} AND ` + test + among + `
			ORDER BY [[page]].[[id]] LIMIT {:limit}
		`).Bind(params).Column(&next); err != nil {
			return "", false, err
		}
		for _, page := range next {
			if !passKnown || !now.moment.found.pages[page] {
				return page, true, nil
			}
		}
		if !now.whole {
			if len(next) < limit {
				return "", false, nil
			}
			after = next[len(next)-1]
		}
	}
}
