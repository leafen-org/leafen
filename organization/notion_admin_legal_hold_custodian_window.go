package organization

import (
	"encoding/json"
	"fmt"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// contentCustodianPageIDChunk is how many custodians one statement reads:
// seven terms each (contentCustodianWindowPageTerms) of a compound SELECT,
// of which SQLite takes 500.
const contentCustodianPageIDChunk = 71

// contentCustodianHold is the hold a window reads for.
type contentCustodianHold struct{ organizationID, legalHoldID string }

// legalHoldKeptPageIDs is how a window finds the pages a hold on people or
// pages keeps in the workspace (legalHoldPageIDsAfter): the pages it keeps
// of its custodians, as a deletion judges them and its list of pages names
// them — for one made through the Admin API, those they made, edited or
// viewed of the kinds it chose within its dates — and the pages it was set
// on there with those under them, as those it kept before they were moved
// there (moved). Each page's blocks are its body, whoever made them
// (listLegalHoldHeldPagesWindow): a block of a page the hold doesn't keep
// is not the hold's, even one a custodian made.
func legalHoldKeptPageIDs(
	app core.App, organizationID, legalHoldID, workspaceID string, custodianIDs, pageIDs []string, moved bool,
) (legalHoldPageIDsAfter, error) {
	if workspaceID == "" || len(custodianIDs)+len(pageIDs) == 0 && !moved {
		return nil, leafen.ErrLegalHoldUnavailable
	}
	custodians, err := normalizeLegalHoldIDs(custodianIDs)
	if err != nil || len(custodians) != len(custodianIDs) {
		return nil, leafen.ErrLegalHoldUnavailable
	}
	heldPages, err := normalizeLegalHoldIDs(pageIDs)
	if err != nil || len(heldPages) != len(pageIDs) {
		return nil, leafen.ErrLegalHoldUnavailable
	}
	hold := contentCustodianHold{organizationID: organizationID, legalHoldID: legalHoldID}
	return func(after string, limit int) ([]string, error) {
		ids := []string{}
		if len(custodians) > 0 {
			if ids, err = contentCustodianWindowPageIDs(app, hold, workspaceID, custodians, after, limit); err != nil {
				return nil, err
			}
		}
		if len(heldPages) > 0 || moved {
			held, err := legalHoldPageScopeWindowIDs(app, legalHoldID, workspaceID, heldPages, after, limit)
			if err != nil {
				return nil, err
			}
			ids = append(ids, held...)
		}
		return firstUniqueLegalHoldIDs(ids, limit), nil
	}, nil
}

// contentCustodianWindowPageIDs is the first limit IDs after the cursor, in
// ID order, of the pages in the workspace the hold keeps of one of the
// custodians: the first limit of each custodian's own, of which the first
// limit are the answer.
func contentCustodianWindowPageIDs(
	app core.App, hold contentCustodianHold, workspaceID string, custodianIDs []string, after string, limit int,
) ([]string, error) {
	ids := []string{}
	for start := 0; start < len(custodianIDs); start += contentCustodianPageIDChunk {
		chunk := custodianIDs[start:min(start+contentCustodianPageIDChunk, len(custodianIDs))]
		params := dbx.Params{"workspaceId": workspaceID, "after": after, "limit": limit,
			"organizationId": hold.organizationID, "holdId": hold.legalHoldID}
		terms := make([]string, 0, 6*len(chunk))
		for index, custodianID := range chunk {
			key := fmt.Sprintf("custodian%d", index)
			params[key] = custodianID
			terms = append(terms, contentCustodianWindowPageTerms("{:"+key+"}")...)
		}
		found := []string{}
		if err := app.DB().NewQuery(`SELECT [[id]] FROM (` + strings.Join(terms, " UNION ") + `) ORDER BY [[id]] LIMIT {:limit}`).
			Bind(params).Column(&found); err != nil {
			return nil, err
		}
		ids = append(ids, found...)
	}
	// Custodians read by different statements share pages: the same ID
	// once, and the first limit of them all.
	return firstUniqueLegalHoldIDs(ids, limit), nil
}

// contentCustodianWindowPageTerms is the pages the window's hold keeps of
// one custodian (custodian, an SQL value) after the cursor, the first
// limit of each way it keeps them, as a deletion judges them
// (leafen.LegalHoldCustodianPageTermsSQL): for a hold made in Leafen a page
// they made or edited, earlier too, or one holding a block they made or
// last edited, a database's page among them.
func contentCustodianWindowPageTerms(custodian string) []string {
	return leafen.LegalHoldCustodianPageTermsSQL(`FROM {{leafen_organization_legal_holds}} AS [[custodian_hold]]`,
		`[[custodian_hold]].[[id]] = {:holdId} AND [[custodian_hold]].[[organization_id]] = {:organizationId}`,
		"[[custodian_hold]]", custodian, "{:workspaceId}", "{:after}", "{:limit}")
}

// legalHoldPageScopeWindowIDs is the first limit IDs after the cursor, in
// ID order, of the held pages (pageIDs, sorted) in the workspace, those the
// hold kept before they were moved there and the pages under them, which a
// deletion judges held with them
// (leafen.LegalHoldPageTreeSQL).
func legalHoldPageScopeWindowIDs(
	app core.App, legalHoldID, workspaceID string, pageIDs []string, after string, limit int,
) ([]string, error) {
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	found := []string{}
	err = app.DB().NewQuery(leafen.LegalHoldPageTreeSQL(`SELECT [[id]] FROM {{leafen_pages}}
			WHERE [[workspace]] = {:workspaceId} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			UNION `+leafen.LegalHoldMovedPagesInSQL("{:legalHoldId}", "{:workspaceId}"), "{:workspaceId}") + `
		SELECT [[id]] FROM [[held_tree]] WHERE [[id]] > {:after} ORDER BY [[id]] LIMIT {:limit}`).
		Bind(dbx.Params{"legalHoldId": legalHoldID, "workspaceId": workspaceID, "ids": string(encoded), "after": after, "limit": limit}).Column(&found)
	return found, err
}
