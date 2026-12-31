package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// readPageButtonsRefused is which buttons of a page its reader can't run, and
// what they lack for each, for the page to show those faded with why before
// one is pressed: its button blocks, and its databases' button properties for
// a row they edit — or, of ?rowId= alone, that row's, for its own page, which
// may be all they have of the database. It is judged as their run is
// (interactive_automation_press_rights.go); a button not named runs, or has
// steps to be set up, or that name what isn't there, which its own screen
// says to whoever may set it up, and a button property closed to them by its
// access rule isn't named at all.
func readPageButtonsRefused(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID, rowID := strings.TrimSpace(event.Request.PathValue("pageId")), strings.TrimSpace(event.Request.URL.Query().Get("rowId"))
	if !boundedAutomationString(pageID, interactiveAutomationMaxIdentifierRunes) || len([]rune(rowID)) > interactiveAutomationMaxIdentifierRunes {
		return interactiveAutomationError(event, automationRefused("the page ID in the path, and rowId, are 1–%d characters each", interactiveAutomationMaxIdentifierRunes), "input")
	}
	app := withAccessMemo(event.App)
	asked, err := interactiveAutomationButtonsAskedOf(app, user.Id, pageID, rowID)
	if err != nil {
		return interactiveAutomationError(event, err, "authorize")
	}
	buttons, err := asked.buttons(app)
	if err != nil {
		return interactiveAutomationError(event, err, "read")
	}
	refused := interactiveAutomationButtonsRefused{Buttons: []interactiveAutomationButtonRefused{}}
	for _, button := range buttons {
		err := asked.refusal(app, button)
		if err != nil && !errors.Is(err, errInteractiveAutomationNotAllowed) && errors.Is(err, errInteractiveAutomationNotFound) {
			// Whoever may set the button up is told of it there.
			if setsUp := asked.setsUp(app, button); setsUp == nil || storageFailure(setsUp) {
				err = setsUp
			}
		}
		if storageFailure(err) {
			return interactiveAutomationError(event, err, "judge")
		}
		if lack, lacks := interactiveAutomationLackOf(err); lacks {
			refused.Buttons = append(refused.Buttons, interactiveAutomationButtonRefused{ID: button.ID, Reason: lack.Reason, Database: lack.Database})
		} else if errors.Is(err, errInteractiveAutomationNotFound) {
			refused.Buttons = append(refused.Buttons, interactiveAutomationButtonRefused{ID: button.ID, Reason: interactiveAutomationPressRefusedMissing})
		}
	}
	return event.JSON(http.StatusOK, refused)
}

// interactiveAutomationButtonsAsked is whose buttons are asked, and for whom.
type interactiveAutomationButtonsAsked struct {
	Page pageAuthorization
	// DatabaseID is the database of the one row asked, RowID, "" for a page's.
	DatabaseID, RowID string
	// Refused is what they lack for every button here.
	Refused error
}

func interactiveAutomationButtonsAskedOf(app core.App, principalID, pageID, rowID string) (interactiveAutomationButtonsAsked, error) {
	asked, locator := interactiveAutomationButtonsAsked{}, interactiveAutomationSourceLocator{Kind: interactiveAutomationSourcePageButton, PageID: pageID}
	if rowID != "" {
		authority, err := authorizeDatabaseRowPage(app, principalID, rowID, permissionWorkspaceRead)
		if errors.Is(err, errDatabaseRowPageNotFound) || err == nil && authority.ContainerPageID != pageID {
			return asked, errInteractiveAutomationNotFound
		}
		if err != nil {
			return asked, err
		}
		asked.DatabaseID, asked.RowID = authority.DataSourceID, rowID
		locator = interactiveAutomationSourceLocator{Kind: interactiveAutomationSourceDatabaseButton, PageID: pageID, DatabaseID: authority.DataSourceID, RowID: rowID}
	}
	page, err := authorizeInteractiveAutomationPress(app, principalID, locator)
	if _, lacks := interactiveAutomationLackOf(err); lacks {
		asked.Refused, err = err, nil
		if page.Page == nil {
			// The row is one they read: its buttons are listed by the page holding its database.
			_, page, err = databaseRowPageMutationAuthorization(app, principalID, rowID, permissionWorkspaceRead)
		}
	}
	if isPermissionDenied(err) && rowID == "" {
		// The page closed to them, a database of it may be theirs by its own share.
		shared, sharedErr := databasesEditableAlone(app, principalID, pageID)
		if sharedErr != nil {
			return asked, sharedErr
		}
		if len(shared) > 0 {
			page, err = authorizeInlineDatabase(app, principalID, pageID, shared[0], pageAccessRoleEdit)
		}
	}
	asked.Page = page
	return asked, err
}

// interactiveAutomationButton is a button of a page as its refusal is asked:
// a block's, a template block's, or a database property's (DatabaseID).
type interactiveAutomationButton struct {
	ID         string `db:"id"`
	Document   string `db:"document"`
	Template   bool   `db:"template"`
	DatabaseID string `db:"database_id"`
}

func (asked interactiveAutomationButtonsAsked) refusal(app core.App, button interactiveAutomationButton) error {
	if asked.Refused != nil {
		return asked.Refused
	}
	if button.Template {
		return authorizeInteractiveAutomationBlocks(app, asked.Page)
	}
	// A row asked for was asked itself; the others are their database's.
	if button.DatabaseID != "" && asked.DatabaseID == "" {
		err := asked.setsUp(app, button)
		if errors.Is(err, errInteractiveAutomationNotFound) {
			return &interactiveAutomationLack{Reason: interactiveAutomationPressRefusedRow}
		}
		if err != nil {
			return err
		}
	}
	normalized, err := normalizeInteractiveAutomationDocument(json.RawMessage(button.Document))
	if err != nil {
		return nil //nolint:nilerr // steps not set up yet are the button's own to say
	}
	return refuseInteractiveAutomationSteps(app, asked.Page, normalized.Document.Actions, 0)
}

// setsUp refuses whoever may not change the button's page or its database,
// where a step naming what isn't there is mended.
func (asked interactiveAutomationButtonsAsked) setsUp(app core.App, button interactiveAutomationButton) error {
	if button.DatabaseID == "" {
		return authorizeInteractiveAutomationBlocks(app, asked.Page)
	}
	return authorizeInteractiveAutomationTargetDatabase(app, asked.Page, asked.Page.Page.Id, button.DatabaseID, false)
}

func (asked interactiveAutomationButtonsAsked) buttons(app core.App) ([]interactiveAutomationButton, error) {
	buttons, properties := []interactiveAutomationButton{}, []interactiveAutomationButton{}
	params := dbx.Params{"owner": asked.Page.Workspace.OwnerID, "pageId": asked.Page.Page.Id, "databaseId": asked.DatabaseID}
	if asked.DatabaseID == "" && asked.Page.DatabaseOnly == "" {
		if err := app.DB().NewQuery(`SELECT [[id]], COALESCE(json_extract([[content]], '$.buttonActionDocument'), '') AS [[document]],
				[[type]] = 'template' AS [[template]], '' AS [[database_id]]
			FROM {{leafen_blocks}} WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[type]] IN ('button', 'template')
				AND COALESCE(json_extract([[content]], '$.buttonDraft'), FALSE) = FALSE
		`).Bind(params).All(&buttons); err != nil {
			return nil, err
		}
	}
	err := app.DB().NewQuery(`SELECT [[id]], COALESCE(json_extract([[config]], '$.button'), '') AS [[document]], FALSE AS [[template]],
			[[data_source_id]] AS [[database_id]]
		FROM {{leafen_database_properties}} WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[type]] = 'button'
			AND ({:databaseId} = '' OR [[data_source_id]] = {:databaseId}) AND ` + databasePropertyNotTrashedSQL("[[id]]")).Bind(params).All(&properties)
	if err != nil {
		return nil, err
	}
	properties, err = buttonPropertiesOpenTo(app, asked.Page.Workspace.PrincipalID, asked.RowID, properties)
	return append(buttons, properties...), err
}

// buttonPropertiesOpenTo leaves out the button properties closed to the
// person by their access rules (database_property_access.go), which their
// reads don't show either: of a row by the row's own, whoever it names
// reading them there alone; of a page's databases (no rowID) those whose
// column shows for no row.
func buttonPropertiesOpenTo(app core.App, personID, rowID string, properties []interactiveAutomationButton) ([]interactiveAutomationButton, error) {
	sources, rows := []string{}, []string{}
	for _, property := range properties {
		if !slices.Contains(sources, property.DatabaseID) {
			sources = append(sources, property.DatabaseID)
		}
	}
	if rowID != "" {
		rows = append(rows, rowID)
	}
	if len(sources) == 0 {
		return properties, nil
	}
	reader, err := newDatabasePropertyAccessReaderOfRows(app, personID, sources, rows)
	if err != nil || reader == nil {
		return properties, err
	}
	if err := reader.readsRowsAlone(sources...); err != nil {
		return nil, err
	}
	var row *databasePropertyAccessRow
	open := []interactiveAutomationButton{}
	for _, property := range properties {
		if !reader.restricted(property.DatabaseID, property.ID) {
			open = append(open, property)
			continue
		}
		shown := false
		if rowID == "" {
			shown, err = reader.propertyShown(property.DatabaseID, property.ID)
		} else {
			if row == nil {
				if row, err = storedPropertyAccessRow(app, rowID); err != nil {
					return nil, err
				}
			}
			var level string
			level, err = reader.level(property.DatabaseID, property.ID, row)
			shown = propertyAccessHasProperty(level)
		}
		if err != nil {
			return nil, err
		}
		if shown {
			open = append(open, property)
		}
	}
	return open, nil
}
