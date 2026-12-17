package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The bar over a workspace's landing page (workspace_landing_page.go) tells
// its owners that the people they invite see that page first. Its "×" puts
// it away for the person alone, the landing page staying as it is: their
// account keeps which page's bar they closed, one a workspace, beside its
// display preferences (account_display_preferences.go carries them as
// landingBandsClosed), so it is closed on every device of theirs at once.
// Another page chosen as the landing page shows its bar again.
//
// One kept says something only while its page is the workspace's landing page:
// that of a workspace or a page that is gone, or of a landing page let go, is
// read as none and leaves as the next one is kept. The newest
// maxClosedLandingBands are kept.

const maxClosedLandingBands = 200

type closedLandingBand struct {
	WorkspaceID string `json:"workspaceId"`
	PageID      string `json:"pageId"`
}

func ensureNativeAccountLandingBandsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_account_display_preferences}}
		ADD COLUMN [[landing_bands_closed]] TEXT NOT NULL DEFAULT '[]'`).Execute(); err != nil {
		return err
	}
	return validateNativeAccountLandingBandsSchema(app)
}

func validateNativeAccountLandingBandsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_account_display_preferences')
		WHERE [[name]] = 'landing_bands_closed' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// closedLandingBands is what an account keeps, as stored, without those that
// say nothing any more.
func closedLandingBands(app core.App, stored string) ([]closedLandingBand, error) {
	kept := []closedLandingBand{}
	if json.Unmarshal([]byte(stored), &kept) != nil || len(kept) == 0 {
		return []closedLandingBand{}, nil
	}
	return standingLandingBands(app, kept)
}

// standingLandingBands is those whose page is there and is its workspace's
// landing page now.
func standingLandingBands(app core.App, bands []closedLandingBand) ([]closedLandingBand, error) {
	ids := make([]any, 0, len(bands))
	for _, band := range bands {
		ids = append(ids, band.WorkspaceID)
	}
	rows := []struct {
		ID     string `db:"id"`
		PageID string `db:"landing_page_id"`
	}{}
	if err := app.DB().Select("workspace.id", "workspace.landing_page_id").From("leafen_workspaces workspace").
		InnerJoin("leafen_pages page", dbx.NewExp("[[page]].[[id]] = [[workspace]].[[landing_page_id]]")).
		Where(dbx.In("workspace.id", ids...)).All(&rows); err != nil {
		return nil, err
	}
	landing := make(map[string]string, len(rows))
	for _, row := range rows {
		landing[row.ID] = row.PageID
	}
	standing := []closedLandingBand{}
	for _, band := range bands {
		if band.PageID != "" && landing[band.WorkspaceID] == band.PageID {
			standing = append(standing, band)
		}
	}
	return standing, nil
}

// landingBandShown reports whether a person sees the bar a change closes: the
// page is the landing page, now, of a workspace they are in.
func landingBandShown(app core.App, userID string, band closedLandingBand) (bool, error) {
	if _, err := authorizeWorkspace(app, userID, band.WorkspaceID, permissionWorkspaceRead); isPermissionDenied(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	standing, err := standingLandingBands(app, []closedLandingBand{band})
	return len(standing) == 1, err
}

// keepClosedLandingBand adds a bar the person closed to those their account
// keeps, in place of the workspace's one before.
func keepClosedLandingBand(txApp core.App, userID string, kept []closedLandingBand, closed closedLandingBand) error {
	next := []closedLandingBand{}
	for _, band := range kept {
		if band.WorkspaceID != closed.WorkspaceID {
			next = append(next, band)
		}
	}
	next = append(next, closed)
	next = next[max(0, len(next)-maxClosedLandingBands):]
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}
	_, err = txApp.DB().NewQuery(`
		UPDATE {{leafen_account_display_preferences}} SET [[landing_bands_closed]] = {:closed} WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"closed": string(encoded), "ownerId": userID}).Execute()
	return err
}
