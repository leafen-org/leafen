package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// What another tool's bundle says it couldn't carry (docs/bundle.md "losses")
// names where each was: a page of the bundle, or a database's row, a block on
// it and what was there, such as the note a link names that isn't in it. The
// report folds them under their line, each opening the page or the block it
// became here, as it folds what a move from Notion didn't bring
// (notion_migration_report_groups.go), and an agent's status says the same.

// notionMigrationToolLoss is a line of a bundle's losses with its places here.
type notionMigrationToolLoss struct {
	workspaceBundleLoss
	Here []notionMigrationLossPlace
}

// notionMigrationLossPlace is where one was, once it is here: the page it is
// on, with its title now, the block, and its own name. A page that didn't
// move, or was deleted since, leaves the name alone.
type notionMigrationLossPlace struct {
	PageID, Title, BlockID, Name string
	// A cell's column, its property and the words there before
	// (notion_migration_overwritten.go).
	Column, PropertyID, Was string
	// One whose page fewer people read than the report, which names it alone.
	Shut bool
}

// notionMigrationToolLosses finds each place of a connection's losses among
// what the run made of its bundle.
func notionMigrationToolLosses(
	app core.App, job storedJob, payload notionImportJobPayload, connectionID string, losses []workspaceBundleLoss,
) ([]notionMigrationToolLoss, error) {
	found := make([]notionMigrationToolLoss, len(losses))
	placed := false
	for index, loss := range losses {
		found[index].workspaceBundleLoss = loss
		placed = placed || slices.ContainsFunc(loss.Places, func(place workspaceBundleLossPlace) bool { return place.HereID == "" })
	}
	if !placed {
		for index, loss := range losses {
			for _, place := range loss.Places {
				here, err := notionMigrationLossHere(app, place.HereID)
				if err != nil {
					return nil, err
				}
				if here.PageID != "" {
					here.Name = place.Name
					found[index].Here = append(found[index].Here, here)
				}
			}
		}
		return found, nil
	}
	staging, err := notionBundleStagingID(app, connectionID)
	if err != nil {
		return nil, err
	}
	pageIDs := false
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[page_ids]] FROM {{leafen_bundle_import_sources}} WHERE [[connection_id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}), &pageIDs); err != nil {
		return nil, err
	}
	salt := workspaceImportArchiveIDSalt(job.ID, workspaceImportJobPayload{BundleConnectionID: connectionID, PageIDs: pageIDs})
	names, err := newNotionBundleNames(app, job, payload, notionBundleIDs{app: app, connectionID: connectionID, stagingID: staging})
	if err != nil {
		return nil, err
	}
	defer names.close()
	pages := map[string]notionMigrationLossPlace{}
	for index, loss := range losses {
		for _, place := range loss.Places {
			here, err := notionMigrationLossPage(names, salt, place, pages)
			if err != nil {
				return nil, err
			}
			here.Name = strings.TrimSpace(place.Name)
			if here.PageID != "" && place.BlockID != "" {
				if here.BlockID, err = notionMigrationLossBlock(names, salt, place, here.PageID); err != nil {
					return nil, err
				}
			}
			// One a run named by its page here is told while the page stands.
			if here.PageID != "" || here.Name != "" && place.HereID == "" {
				found[index].Here = append(found[index].Here, here)
			}
		}
	}
	return found, nil
}

// notionMigrationLossPage is the page here that a bundle's page, or its row,
// became, read once.
func notionMigrationLossPage(
	names *notionBundleNames, salt string, place workspaceBundleLossPlace, pages map[string]notionMigrationLossPlace,
) (notionMigrationLossPlace, error) {
	if place.HereID != "" {
		return notionMigrationLossHere(names.app, place.HereID)
	}
	kind, id := workspaceExportItemPage, place.PageID
	if place.RowID != "" {
		kind, id = workspaceExportItemRow, place.RowID
	}
	if id == "" {
		return notionMigrationLossPlace{}, nil
	}
	key := kind + "\x00" + id
	if known, read := pages[key]; read {
		return known, nil
	}
	staged, native := workspaceImportArchiveMappedID(salt, kind, id), ""
	var err error
	if kind == workspaceExportItemRow {
		native, _, err = names.became("row", staged, "")
	} else {
		native, err = names.page(staged)
	}
	if err != nil {
		return notionMigrationLossPlace{}, err
	}
	here, err := notionMigrationLossHere(names.app, native)
	if err != nil {
		return here, err
	}
	pages[key] = here
	return here, nil
}

// notionMigrationLossHere is a page here as a place, none for one no longer here.
func notionMigrationLossHere(app core.App, pageID string) (notionMigrationLossPlace, error) {
	here := notionMigrationLossPlace{}
	if pageID == "" {
		return here, nil
	}
	stands, err := queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}), &here.Title)
	if stands {
		here.PageID = pageID
	}
	return here, err
}

// notionMigrationLossBlock is the block a bundle's block became, while it is
// still on its page.
func notionMigrationLossBlock(names *notionBundleNames, salt string, place workspaceBundleLossPlace, pageID string) (string, error) {
	kind, identity := workspaceExportItemBlock, notionObjectIdentityBlock
	if place.RowID != "" {
		kind, identity = workspaceExportItemRowPageBlock, notionObjectIdentityRowBlock
	}
	staged := workspaceImportArchiveMappedID(salt, kind, place.BlockID)
	shown, err := names.shown(identity, staged)
	if err != nil && !errors.Is(err, errInvalidNotionObjectIdentity) {
		return "", err
	}
	for _, id := range []string{staged, shown} {
		if id == "" {
			continue
		}
		native, err := names.moved.mapped(id, "block")
		if err != nil {
			return "", err
		}
		if native == "" {
			continue
		}
		block, stands, err := pageMentionAnchorBlock(names.app, pageID, native)
		if err != nil {
			return "", err
		}
		if stands {
			return block.ID, nil
		}
	}
	return "", nil
}

// notionMigrationToolLossGroups are the losses as the report's groups: a line
// for each with how many and why, its places folded under it.
func notionMigrationToolLossGroups(text map[string]string, losses []notionMigrationToolLoss) []notionMigrationReportGroup {
	groups := make([]notionMigrationReportGroup, 0, len(losses))
	for _, loss := range losses {
		group := notionMigrationReportGroup{
			Key: loss.What, Count: loss.Count, Total: max(loss.Count, len(loss.Here)),
			Say: countwords.Sprintf(text["toolLoss"], notionMigrationReportWords(loss.What), loss.Count,
				notionMigrationReportWords(cmpOr(loss.Why, "—"))),
		}
		// A place a run named holds several of what it counts.
		if len(loss.Places) > 0 && loss.Places[0].HereID != "" {
			group.Total = len(loss.Places)
		}
		for _, place := range loss.Here {
			group.Items = append(group.Items, notionMigrationLossPlaceLine(text, place))
		}
		switch {
		case len(group.Items) == 0:
			group.One = group.Say
		case len(group.Items) == 1 && group.Total == 1:
			group.One = group.Say + " (" + group.Items[0] + ")"
		}
		groups = append(groups, group)
	}
	return groups
}

// notionMigrationLossPlaceLine is a place as the report lists it: its page,
// named and opening at the block, and what was there.
func notionMigrationLossPlaceLine(text map[string]string, place notionMigrationLossPlace) string {
	said := ""
	switch {
	case place.PageID == "":
	case place.Shut:
		return notionMigrationReportPlace(place.PageID, "", "")
	case place.BlockID != "":
		said = fmt.Sprintf("[%s](%s%s#block-%s)", notionMigrationReportWords(cmpOr(place.Title, text["untitledPage"])),
			pagePathPrefix, place.PageID, place.BlockID)
	default:
		said = notionMigrationReportPlace(place.PageID, "", "")
	}
	if place.Name == "" {
		return said
	}
	return strings.TrimPrefix(said+" — "+notionMigrationReportWords(place.Name), " — ")
}

// notionMigrationToolLossesSaid are a done move's losses as an agent's status
// says them: a line for each, their places in the report page alone.
func notionMigrationToolLossesSaid(app core.App, ownerID string, migration notionMigration, language string) []leafenMCPNotionReportGroup {
	if migration.Source == "" {
		return nil
	}
	source, err := loadBundleSource(app, ownerID, migration.WorkspaceID, migration.ConnectionID)
	losses := []workspaceBundleLoss{}
	// dropped read: a status's lines only; unread, the report page says them
	if err != nil || json.Unmarshal([]byte(source.Losses), &losses) != nil {
		return nil
	}
	said := make([]leafenMCPNotionReportGroup, 0, len(losses))
	for _, loss := range losses {
		said = append(said, leafenMCPNotionReportGroup{Count: loss.Count,
			Say: countwords.Sprintf(notionMigrationReportText[language]["toolLoss"], loss.What, loss.Count, cmpOr(loss.Why, "—"))})
	}
	return said
}
