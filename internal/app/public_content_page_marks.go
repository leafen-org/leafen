package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// publicPageMarks is how a page a visitor is shown is marked wherever it is
// named, as a member's own page list marks it: a wiki draws a database's
// table (PageIcon.tsx), a verified page its blue mark
// (PageNameVerifiedMark.tsx), and a wiki's page stands under the page it
// sits under. Who verified it isn't among them.
type publicPageMarks struct {
	// WikiSource is the data source a wiki's page holds, "" for any other.
	WikiSource string
	// WikiParentID is the page a wiki's page sits under, "" for any other.
	WikiParentID string
	pageNameVerification
}

// publicPagesMarks reads the marks of pages a visitor is shown. A
// verification that has ended marks nothing, and one its database's
// Verification property keeps from visitors isn't told; nor is anything of a
// page only a database of which is published (public_database_root.go).
func publicPagesMarks(
	app core.App, authorization publicVisibilityAuthorization, pageIDs []string, now time.Time,
) (map[string]publicPageMarks, error) {
	marks := make(map[string]publicPageMarks, len(pageIDs))
	for start := 0; start < len(pageIDs); start += publicLinkedPageWindow {
		window := make([]string, 0, publicLinkedPageWindow)
		for _, id := range pageIDs[start:min(start+publicLinkedPageWindow, len(pageIDs))] {
			if authorization.databasesAlone(id) == nil {
				window = append(window, id)
			}
		}
		wikis, err := loadWikiPageMetadataSet(app, window)
		if err != nil {
			return nil, err
		}
		verified, err := publicPagesVerified(app, authorization, window, now)
		if err != nil {
			return nil, err
		}
		for _, id := range window {
			mark := publicPageMarks{WikiParentID: wikis[id].ParentID, pageNameVerification: verified[id]}
			if wikis[id].IsWiki {
				mark.WikiSource = wikis[id].DataSourceID
			}
			marks[id] = mark
		}
	}
	return marks, nil
}

func publicPagesVerified(
	app core.App, authorization publicVisibilityAuthorization, pageIDs []string, now time.Time,
) (map[string]pageNameVerification, error) {
	verified := map[string]pageNameVerification{}
	if len(pageIDs) == 0 {
		return verified, nil
	}
	ids := make([]any, len(pageIDs))
	for index, id := range pageIDs {
		ids[index] = id
	}
	rows := []struct {
		ID string `db:"id"`
		pageNameVerification
	}{}
	if err := app.DB().Select("id", "verified_at", "verification_expires_at").From(pagesCollection).
		Where(dbx.In("id", ids...)).AndWhere(dbx.Not(dbx.HashExp{"verified_at": ""})).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if until, err := time.Parse(time.RFC3339, row.VerificationExpiresAt); err == nil && !until.After(now) {
			continue
		}
		shown, err := publicVerificationShown(app, authorization, row.ID)
		if err != nil {
			return nil, err
		}
		if shown {
			verified[row.ID] = row.pageNameVerification
		}
	}
	return verified, nil
}

// publicVerificationShown reports whether a visitor may know a page is
// verified: always one verified on its own, and one its database's
// Verification property verifies where that property's value is shown them.
func publicVerificationShown(app core.App, authorization publicVisibilityAuthorization, pageID string) (bool, error) {
	var sourceID, propertyID string
	found, err := queryRow(app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[wiki_verification_property_id]]
		FROM {{leafen_pages}} [[page]] JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[page]].[[data_source_id]]
		WHERE [[page]].[[id]] = {:id} AND [[source]].[[wiki_verification_property_id]] != ''
	`).Bind(dbx.Params{"id": pageID}), &sourceID, &propertyID)
	if err != nil || !found {
		return err == nil, err
	}
	return publicPropertyShown(app, authorization, sourceID, pageID, propertyID)
}

// publicPageVerificationAsRead leaves a page's verification out of what is
// told of the page itself where a visitor may not know it.
func publicPageVerificationAsRead(app core.App, authorization publicVisibilityAuthorization, page *pageResponse) error {
	if page.VerifiedAt == "" {
		return nil
	}
	shown, err := publicVerificationShown(app, authorization, page.ID)
	if err == nil && !shown {
		page.VerifiedAt, page.VerifiedBy, page.VerificationExpiresAt = "", "", ""
	}
	return err
}

// publicSummariesMarked marks the pages a public read lists or finds.
func publicSummariesMarked(
	app core.App, authorization publicVisibilityAuthorization, pages []publicContentPageSummary, now time.Time,
) error {
	ids := make([]string, len(pages))
	for index, page := range pages {
		ids[index] = page.ID
	}
	marks, err := publicPagesMarks(app, authorization, ids, now)
	if err != nil {
		return err
	}
	for index := range pages {
		page, mark := &pages[index], marks[pages[index].ID]
		page.WikiDataSourceID, page.IsWiki = mark.WikiSource, mark.WikiSource != ""
		page.VerifiedAt, page.VerificationExpiresAt = mark.VerifiedAt, mark.VerificationExpiresAt
		if mark.WikiParentID != "" {
			page.ParentID = mark.WikiParentID
		}
	}
	return nil
}
