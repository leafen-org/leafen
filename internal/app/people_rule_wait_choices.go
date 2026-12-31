package app

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What waits for a workspace's owner (people_rule_waits.go), as the imported
// people setting lists it, and the owner's choice: name them there, which
// opens to them what the database's rules share with whom a page names or
// who made it, or leave the database as it is. Left so, it can be named
// there later, in the same place. The setting asks the same before someone
// is matched by hand (peopleRuleOpeningsOfMappings).

const (
	peopleRuleWaitsPath    = "/workspaces/{workspaceId}/imported-people/waits"
	peopleRuleOpeningsPath = "/workspaces/{workspaceId}/imported-people/openings"
)

// peopleRuleOpeningWire is what naming someone would open in a database.
type peopleRuleOpeningWire struct {
	// SourceID is the imported person asked about; "" for what waits.
	SourceID      string `json:"sourceId,omitempty"`
	UserID        string `json:"userId"`
	Name          string `json:"name"`
	Email         string `json:"email"`
	Avatar        string `json:"avatar"`
	DataSourceID  string `json:"dataSourceId"`
	DatabaseTitle string `json:"databaseTitle"`
	PageID        string `json:"pageId"`
	Pages         int    `json:"pages"`
	Writers       int    `json:"writers"`
	Copies        bool   `json:"copies"`
	Kept          bool   `json:"kept"`
	// PutBack says they are named there as who they are already, by rules an
	// update put back on the database (page_rules_put_back.go).
	PutBack bool `json:"putBack,omitzero"`
}

type peopleRuleWaitsResponse struct {
	Waits []peopleRuleOpeningWire `json:"waits"`
	// Waiting is how many the owner hasn't chosen for, and PutBackWaiting how
	// many of them wait over rules put back alone.
	Waiting        int `json:"waiting"`
	PutBackWaiting int `json:"putBackWaiting"`
	// Left are the people who left with pages open by page rules, closed by an
	// update or to be chosen about (left_people_pages.go), and LeftWaiting how
	// many of them the owner hasn't chosen for.
	Left        []leftPersonPagesWire `json:"left"`
	LeftWaiting int                   `json:"leftWaiting"`
	// MovedWaiting is how many of LeftWaiting a move brought here, and
	// RowsWaiting how many have pages open that went to another database.
	MovedWaiting int `json:"movedWaiting"`
	RowsWaiting  int `json:"rowsWaiting"`
}

type peopleRuleOpeningsResponse struct {
	Openings []peopleRuleOpeningWire `json:"openings"`
}

type peopleRuleWaitChoiceInput struct {
	UserID       string `json:"userId"`
	DataSourceID string `json:"dataSourceId"`
	// Open names them there; false leaves the database as it is.
	Open *bool `json:"open"`
	// Pages and Writers are the counts the owner was shown and chose by.
	Pages   *int `json:"pages"`
	Writers *int `json:"writers"`
}

func registerPeopleRuleWaitRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+peopleRuleWaitsPath, readPeopleRuleWaitsRoute)
	event.Router.POST(apiRoot+peopleRuleWaitsPath, choosePeopleRuleWaitRoute).Bind(requestBodyLimit(importedPeopleMappingMaxBodyBytes))
	event.Router.POST(apiRoot+peopleRuleOpeningsPath, readPeopleRuleOpeningsRoute).Bind(requestBodyLimit(importedPeopleMappingMaxBodyBytes))
	registerLeftPeoplePagesRoutes(event)
}

func readPeopleRuleWaitsRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	if _, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceOwner); err != nil {
		return importedPeopleMappingAPIError(event, err, "waits-authorize")
	}
	if event.Request.URL.Query().Get("brief") != "" {
		// Whether there is something to choose, without counting it again.
		waiting, putBack, err := countPeopleRuleWaits(event.App, workspaceID)
		if err != nil {
			return importedPeopleMappingAPIError(event, err, "waits-brief")
		}
		left, moved, err := countLeftPeopleToChoose(event.App, workspaceID)
		if err != nil {
			return importedPeopleMappingAPIError(event, err, "left-brief")
		}
		rows, err := countPeopleWithStrayRuleShares(event.App, workspaceID)
		if err != nil {
			return importedPeopleMappingAPIError(event, err, "rows-brief")
		}
		return event.JSON(http.StatusOK, peopleRuleWaitsResponse{
			Waits: []peopleRuleOpeningWire{}, Waiting: waiting, PutBackWaiting: putBack,
			Left: []leftPersonPagesWire{}, LeftWaiting: left + rows, MovedWaiting: moved, RowsWaiting: rows,
		})
	}
	return answerPeopleRuleWaits(event, workspaceID)
}

func answerPeopleRuleWaits(event *core.RequestEvent, workspaceID string) error {
	response := peopleRuleWaitsResponse{}
	var err error
	if response.Waits, err = readPeopleRuleWaits(event.App, workspaceID); err != nil {
		return importedPeopleMappingAPIError(event, err, "waits-read")
	}
	response.Waiting, response.PutBackWaiting = waitsToChoose(response.Waits)
	if response.Left, err = readLeftPeoplePages(event.App, workspaceID); err != nil {
		return importedPeopleMappingAPIError(event, err, "left-read")
	}
	for _, person := range response.Left {
		if !person.Chosen {
			response.LeftWaiting++
			if person.brought {
				response.MovedWaiting++
			}
			if person.Way == leftPersonRowsMoved {
				response.RowsWaiting++
			}
		}
	}
	return event.JSON(http.StatusOK, response)
}

// waitsToChoose is how many of the lines the owner hasn't chosen for, and how
// many of those are over rules put back alone.
func waitsToChoose(lines []peopleRuleOpeningWire) (int, int) {
	waiting, putBack := 0, 0
	for _, line := range lines {
		if line.Kept {
			continue
		}
		if waiting++; line.PutBack {
			putBack++
		}
	}
	return waiting, putBack
}

// countPeopleRuleWaits is waitsToChoose of the workspace without counting
// what each opens: those over rules put back, but one whose rows are all in
// the trash, and the others.
func countPeopleRuleWaits(app core.App, workspaceID string) (int, int, error) {
	waits, err := loadPeopleRuleWaits(app, workspaceID)
	if err != nil {
		return 0, 0, err
	}
	waits = slices.DeleteFunc(waits, func(wait peopleRuleWait) bool { return wait.KeptAt > 0 })
	if len(waits) == 0 {
		return 0, 0, nil
	}
	asks, err := peopleRulesPutBackAsk(app, workspaceID)
	if err != nil {
		return 0, 0, err
	}
	waiting, putBack := 0, 0
	for _, wait := range waits {
		if out, back := asks[peopleRuleWaitKey{wait.DataSourceID, wait.AccountID}]; !back {
			waiting++
		} else if out {
			waiting++
			putBack++
		}
	}
	return waiting, putBack, nil
}

// readPeopleRuleWaits is what waits in the workspace, counted now. One that
// would open nothing any more isn't asked about: the runner ends it. Nor is
// one whose pages are in the trash, until they are out of it.
func readPeopleRuleWaits(app core.App, workspaceID string) ([]peopleRuleOpeningWire, error) {
	lines := []peopleRuleOpeningWire{}
	waits, err := loadPeopleRuleWaits(app, workspaceID)
	if err != nil || len(waits) == 0 {
		return lines, err
	}
	turned, err := peopleWhoWait(app, workspaceID, waits)
	if err != nil {
		return nil, err
	}
	openings, err := peopleRuleOpenings(app, workspaceID, turned)
	if err != nil {
		return nil, err
	}
	for _, wait := range waits {
		index := slices.IndexFunc(openings, func(opening peopleRuleOpening) bool {
			return opening.DataSourceID == wait.DataSourceID && opening.AccountID == wait.AccountID
		})
		if index < 0 {
			settlePeopleRuleWaitsSoon(app, workspaceID)
			continue
		}
		if !openings[index].asks() {
			continue
		}
		line, err := peopleRuleOpeningLine(app, openings[index])
		if err != nil {
			return nil, err
		}
		line.Kept = wait.KeptAt > 0
		lines = append(lines, line)
	}
	return lines, nil
}

func peopleRuleOpeningLine(app core.App, opening peopleRuleOpening) (peopleRuleOpeningWire, error) {
	line := peopleRuleOpeningWire{
		UserID: opening.AccountID, DataSourceID: opening.DataSourceID, Pages: opening.Pages, Writers: opening.Writers, Copies: opening.Everywhere,
		PutBack: opening.PutBack > 0 && opening.PutBack == opening.Pages && opening.Writers == 0 && !opening.Everywhere,
	}
	account, err := app.FindRecordById("users", opening.AccountID)
	if err != nil {
		return line, err
	}
	line.Name, line.Email, line.Avatar = strings.TrimSpace(account.GetString("name")), visibleAccountEmail(account.GetString("email")), account.GetString("profile_avatar")
	database := struct {
		Title  string `db:"title"`
		PageID string `db:"page_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[title]], [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": opening.DataSourceID}).One(&database); err != nil {
		return line, err
	}
	line.DatabaseTitle, line.PageID = database.Title, database.PageID
	return line, nil
}

// readPeopleRuleOpeningsRoute says what matching imported people so would
// open to them, before it is done.
func readPeopleRuleOpeningsRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	input := struct {
		Mappings map[string]string `json:"mappings"`
	}{}
	if err := event.BindBody(&input); err != nil || len(input.Mappings) > notionImportedPeopleItems {
		return importedPeopleMappingAPIError(event, refuse(errImportedPeopleMappingFailed, "%s", firstNonempty(
			requestBodyProblem("imported people's mapping", err), workspaceImportListProblem("mappings", len(input.Mappings), notionImportedPeopleItems))), "openings-validate")
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, importedPeopleMappingPermission)
	if err != nil {
		return importedPeopleMappingAPIError(event, err, "openings-authorize")
	}
	openings, err := peopleRuleOpeningsOfMappings(event.App, authorization, input.Mappings)
	if err != nil {
		return importedPeopleMappingAPIError(event, err, "openings-read")
	}
	return event.JSON(http.StatusOK, peopleRuleOpeningsResponse{Openings: openings})
}

// peopleRuleOpeningsOfMappings is what each mapping would open, one imported
// person at a time, in the databases the asker can open, with the addresses
// the asker is shown (peopleEmailShown).
func peopleRuleOpeningsOfMappings(app core.App, asker workspaceAuthorization, mappings map[string]string) ([]peopleRuleOpeningWire, error) {
	principalID, workspaceID := asker.PrincipalID, asker.WorkspaceID
	lines := []peopleRuleOpeningWire{}
	members, err := eligibleImportedPeopleTargets(app, workspaceID, accountsNamed(peopleNamedHere(mappings)))
	if err != nil {
		return nil, err
	}
	for _, source := range slices.Sorted(maps.Keys(mappings)) {
		target := mappings[source]
		if !members[target] || !validImportedPeopleSourceID(source) {
			continue
		}
		openings, err := peopleRuleOpenings(app, workspaceID, peopleTurnedHere{
			people: peopleNamedHere{source: target}, makers: map[string]string{source: target},
		})
		if err != nil {
			return nil, err
		}
		for _, opening := range openings {
			if opening.Pages+opening.Writers == 0 {
				continue
			}
			line, err := peopleRuleOpeningLine(app, opening)
			if err != nil {
				return nil, err
			}
			if _, err := authorizePage(app, principalID, line.PageID, permissionWorkspaceRead); isPermissionDenied(err) {
				line.DatabaseTitle, line.PageID = "", ""
			} else if err != nil {
				return nil, err
			}
			line.SourceID, line.Copies = source, false
			line.Email = peopleEmailShown(asker.Restricted, principalID, line.UserID, line.Email)
			lines = append(lines, line)
		}
	}
	return lines, nil
}

var errPeopleRuleWaitCountsChanged = errors.New("people rule wait counts changed")

func choosePeopleRuleWaitRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	input := peopleRuleWaitChoiceInput{}
	if err := event.BindBody(&input); err != nil {
		return importedPeopleMappingAPIError(event, bodyRefusal(errImportedPeopleMappingFailed, "choice", err), "waits-validate")
	}
	for _, needed := range []struct {
		field, says string
		missing     bool
	}{
		{"userId", "the person who waits, as the list of waits gives them.", strings.TrimSpace(input.UserID) == ""},
		{"dataSourceId", "the database that waits, as the list of waits gives it.", strings.TrimSpace(input.DataSourceID) == ""},
		{"open", "true to open the pages the list counts, naming them there where they aren't yet, or false to leave the database as it is.", input.Open == nil},
	} {
		if needed.missing {
			return refuseMissingInput(event, errorCodeImportedPeopleMappingFailed, needed.field, needed.says)
		}
	}
	err := event.App.RunInTransaction(func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceOwner)
		if err != nil {
			return err
		}
		return choosePeopleRuleWait(txApp, authorization, user.Id, input)
	})
	if errors.Is(err, errPeopleRuleWaitCountsChanged) {
		return apiError(event, http.StatusConflict, errorCodeImportedPeopleMappingFailed,
			"What it would open isn't what the choice was made by (pages, writers): read the waits again and choose by their counts now.")
	}
	if err != nil {
		return importedPeopleMappingAPIError(event, err, "waits-choose")
	}
	return answerPeopleRuleWaits(event, workspaceID)
}

func choosePeopleRuleWait(app core.App, authorization workspaceAuthorization, actorID string, input peopleRuleWaitChoiceInput) error {
	workspaceID := authorization.WorkspaceID
	waits, err := loadPeopleRuleWaits(app, workspaceID)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(waits, func(wait peopleRuleWait) bool {
		return wait.DataSourceID == strings.TrimSpace(input.DataSourceID) && wait.AccountID == strings.TrimSpace(input.UserID)
	})
	if index < 0 {
		return refuse(errImportedPeopleMappingFailed, "userId and dataSourceId name nothing that waits: the list of waits gives what does")
	}
	chosen := waits[index]
	turned, err := peopleWhoWait(app, workspaceID, []peopleRuleWait{chosen})
	if err != nil {
		return err
	}
	openings, err := peopleRuleOpenings(app, workspaceID, turned)
	if err != nil {
		return err
	}
	opening := peopleRuleOpening{DataSourceID: chosen.DataSourceID, AccountID: chosen.AccountID}
	for _, one := range openings {
		if one.DataSourceID == chosen.DataSourceID && one.AccountID == chosen.AccountID {
			opening = one
		}
	}
	action := "database.page_rule.people_kept"
	if *input.Open {
		if input.Pages == nil || *input.Pages != opening.Pages || input.Writers == nil || *input.Writers != opening.Writers {
			return errPeopleRuleWaitCountsChanged
		}
		action = "database.page_rule.people_named"
		if err := endPeopleRuleWaits(app, workspaceID, []peopleRuleWait{chosen}); err != nil {
			return err
		}
	} else if _, err := app.DB().NewQuery(`UPDATE {{leafen_people_rule_waits}} SET [[kept_by]] = {:actor}, [[kept_at]] = {:now}
		WHERE [[workspace_id]] = {:workspaceId} AND [[data_source_id]] = {:sourceId} AND [[account_id]] = {:account}`).Bind(dbx.Params{
		"actor": actorID, "now": time.Now().UTC().UnixMilli(), "workspaceId": workspaceID, "sourceId": chosen.DataSourceID, "account": chosen.AccountID,
	}).Execute(); err != nil {
		return err
	}
	return auditPeopleRuleWaitChoice(app, authorization, actorID, action, opening)
}

func auditPeopleRuleWaitChoice(app core.App, authorization workspaceAuthorization, actorID, action string, opening peopleRuleOpening) error {
	organizationID := authorization.Organization.OrganizationID
	if organizationID == "" {
		return nil
	}
	line, err := peopleRuleOpeningLine(app, opening)
	if err != nil {
		return err
	}
	return recordOrganizationAuditEvent(app, organizationAuditEvent{
		ID: core.GenerateDefaultRandomId(), OrganizationID: organizationID, WorkspaceID: authorization.WorkspaceID, ActorID: actorID,
		Action: action, TargetType: "page", TargetID: line.PageID, OccurredAt: time.Now().UTC().UnixMilli(),
		Metadata: map[string]any{"name": line.DatabaseTitle, "member": firstNonempty(line.Name, line.Email), "userId": line.UserID, "pages": line.Pages, "writers": line.Writers},
	})
}
