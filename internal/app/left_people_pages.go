package app

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an update found open by page rules to people who had left a workspace
// (left_people_update.go), as its owner sees it where imported people wait
// for them (people_rule_wait_choices.go): whom it closed how many pages to,
// to open again just as they were, and to whom pages are open still, to
// close or to leave. The owner can change either later, in the same place.
// The one who left isn't told.

const (
	leftPeoplePagesPath = "/workspaces/{workspaceId}/left-people/pages"

	leftPersonPagesClosedAction = "database.page_rule.left_closed"
	leftPersonPagesOpenedAction = "database.page_rule.left_opened"
	leftPersonPagesKeptAction   = "database.page_rule.left_kept"

	leftPersonPagesOpen  = "open"
	leftPersonPagesClose = "close"
	leftPersonPagesKeep  = "keep"
)

// leftPersonPagesWire is someone who left and the pages page rules opened to
// them.
type leftPersonPagesWire struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar"`
	// Way is how they left: "removed", "left" by themselves, "demoted" to a
	// guest, or "" where nothing says; "moved" says they didn't, and the pages
	// weren't open to them where the workspace moved from either; "rows" says
	// so too, of pages open by a rule of a database they aren't in any more
	// (page_rule_strays.go).
	Way string `json:"way"`
	// Closed says the pages are closed to them, false that they open them.
	Closed bool `json:"closed"`
	Pages  int  `json:"pages"`
	// Chosen says the owner has chosen.
	Chosen bool `json:"chosen"`
	// brought says a move brought the question.
	brought bool
}

type leftPersonPagesInput struct {
	UserID string `json:"userId"`
	// Action opens the pages again, closes them, or keeps them as they are.
	Action string `json:"action"`
	// Pages is the count the owner was shown and chose by.
	Pages *int `json:"pages"`
	// Way is the line's, for one of someone who hasn't left.
	Way string `json:"way,omitempty"`
}

type storedLeftMember struct {
	UserID   string `db:"user_id"`
	LeftAt   int64  `db:"left_at"`
	Way      string `db:"way"`
	Asks     string `db:"asks"`
	ChosenAt int64  `db:"chosen_at"`
	Brought  bool   `db:"brought"`
}

func registerLeftPeoplePagesRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+leftPeoplePagesPath, chooseLeftPersonPagesRoute).Bind(requestBodyLimit(importedPeopleMappingMaxBodyBytes))
}

func loadLeftMembersAsked(app core.App, workspaceID string) ([]storedLeftMember, error) {
	left := []storedLeftMember{}
	err := app.DB().NewQuery(`SELECT [[user_id]], [[left_at]], [[way]], [[asks]], [[chosen_at]], [[brought]] FROM {{leafen_workspace_left_members}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[asks]] != '' ORDER BY [[left_at]] DESC, [[user_id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID}).All(&left)
	return left, err
}

// countLeftPeopleToChoose is how many the owner hasn't chosen for, and how
// many of them a move brought (workspace_move_rules_in.go), without counting
// their pages.
func countLeftPeopleToChoose(app core.App, workspaceID string) (int, int, error) {
	count, moved := 0, 0
	err := app.DB().NewQuery(`SELECT COUNT(*), COALESCE(SUM([[left]].[[brought]]), 0) FROM {{leafen_workspace_left_members}} [[left]]
		WHERE [[left]].[[workspace_id]] = {:workspaceId} AND [[left]].[[asks]] != '' AND [[left]].[[chosen_at]] = 0
			AND (EXISTS (SELECT 1 FROM {{leafen_page_rule_closings}} [[closing]] WHERE [[left]].[[asks]] = 'closed'
					AND [[closing]].[[person_id]] = [[left]].[[user_id]] AND [[closing]].[[workspace_id]] = {:workspaceId} AND [[closing]].[[role]] != '')
				OR EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[share]] WHERE [[left]].[[asks]] = 'open'
					AND [[share]].[[workspace_id]] = {:workspaceId} AND [[share]].[[principal_type]] = 'user'
					AND [[share]].[[principal_id]] = [[left]].[[user_id]] AND [[share]].[[rule_id]] != ''))`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Row(&count, &moved)
	return count, moved, err
}

// readLeftPeoplePages are the people the owner is shown, counted now. One
// with no page left to choose about isn't shown.
func readLeftPeoplePages(app core.App, workspaceID string) ([]leftPersonPagesWire, error) {
	lines := []leftPersonPagesWire{}
	left, err := loadLeftMembersAsked(app, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, person := range left {
		pages, err := person.countPages(app, workspaceID)
		if err != nil {
			return nil, err
		}
		if pages == 0 {
			continue
		}
		account, err := app.FindRecordById("users", person.UserID)
		if err != nil {
			return nil, err
		}
		lines = append(lines, leftPersonPagesWire{
			UserID: person.UserID, Name: strings.TrimSpace(account.GetString("name")), Email: account.GetString("email"),
			Avatar: account.GetString("profile_avatar"), Way: person.Way, Closed: person.Asks == workspaceLeftAsksClosed,
			Pages: pages, Chosen: person.ChosenAt > 0, brought: person.Brought,
		})
	}
	strays, err := strayPageRuleShareCounts(app, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, person := range strays {
		account, found, err := findRecordByID(app, "users", person.UserID)
		if err != nil {
			return nil, err
		}
		if found {
			lines = append(lines, leftPersonPagesWire{
				UserID: person.UserID, Name: strings.TrimSpace(account.GetString("name")), Email: account.GetString("email"),
				Avatar: account.GetString("profile_avatar"), Way: leftPersonRowsMoved, Pages: person.Pages,
			})
		}
	}
	return lines, nil
}

// countPages is how many pages opening again would open to them, or closing
// close.
func (person storedLeftMember) countPages(app core.App, workspaceID string) (int, error) {
	if person.Asks == workspaceLeftAsksClosed {
		return openPageRuleRowsAgain(app, workspaceID, person.UserID, person.closesUntil(), true)
	}
	shares, err := loadPageRuleShares(app, workspaceID, []string{person.UserID})
	if err != nil {
		return 0, err
	}
	return len(slices.DeleteFunc(shares, func(share pageRuleShare) bool { return share.CreatedAt > person.closesUntil() })), nil
}

// closesUntil is the last moment a share is closed from: what someone named
// them on after they left stays, where it is known when that was.
func (person storedLeftMember) closesUntil() int64 {
	if person.LeftAt > 0 {
		return person.LeftAt
	}
	return time.Now().UTC().UnixMilli()
}

var errLeftPersonPagesChanged = errors.New("left person's pages changed")

func chooseLeftPersonPagesRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	input := leftPersonPagesInput{}
	if err := event.BindBody(&input); err != nil {
		return importedPeopleMappingAPIError(event, bodyRefusal(errImportedPeopleMappingFailed, "choice", err), "left-validate")
	}
	input.UserID, input.Action = strings.TrimSpace(input.UserID), strings.TrimSpace(input.Action)
	if input.UserID == "" {
		return refuseMissingInput(event, errorCodeImportedPeopleMappingFailed, "userId", "who left, as the list of waits gives them under left.")
	}
	if !slices.Contains([]string{leftPersonPagesOpen, leftPersonPagesClose, leftPersonPagesKeep}, input.Action) {
		return refuseMissingInput(event, errorCodeImportedPeopleMappingFailed, "action",
			"open to open the pages to them again, close to close them, or keep to leave them as they are.")
	}
	err := event.App.RunInTransaction(func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceOwner)
		if err != nil {
			return err
		}
		return chooseLeftPersonPages(txApp, authorization, user.Id, input)
	})
	if errors.Is(err, errLeftPersonPagesChanged) {
		return apiError(event, http.StatusConflict, errorCodeImportedPeopleMappingFailed,
			"The number of pages isn't what the choice was made by: read the waits again and choose by the count now.")
	}
	if err != nil {
		return importedPeopleMappingAPIError(event, err, "left-choose")
	}
	return answerPeopleRuleWaits(event, workspaceID)
}

func chooseLeftPersonPages(app core.App, authorization workspaceAuthorization, actorID string, input leftPersonPagesInput) error {
	workspaceID, now := authorization.WorkspaceID, time.Now().UTC().UnixMilli()
	left, err := loadLeftMembersAsked(app, workspaceID)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(left, func(person storedLeftMember) bool { return person.UserID == input.UserID })
	if index < 0 || input.Way == leftPersonRowsMoved {
		if input.Action == leftPersonPagesOpen {
			return refuse(errImportedPeopleMappingFailed, "action open changes nothing: the pages are so for them already")
		}
		pages, err := chooseStrayPageRuleShares(app, workspaceID, input.UserID, input.Action, input.Pages)
		if err != nil {
			return err
		}
		action := strayPageRuleSharesKeptAction
		if input.Action == leftPersonPagesClose {
			action = strayPageRuleSharesClosedAction
		}
		return auditLeftPersonPages(app, authorization.Organization.OrganizationID, workspaceID, actorID, action, input.UserID, pages)
	}
	person := left[index]
	pages, err := person.countPages(app, workspaceID)
	if err != nil {
		return err
	}
	asks, action := person.Asks, leftPersonPagesKeptAction
	if input.Action != leftPersonPagesKeep {
		if input.Pages == nil || *input.Pages != pages {
			return errLeftPersonPagesChanged
		}
		opens := input.Action == leftPersonPagesOpen
		if opens != (person.Asks == workspaceLeftAsksClosed) {
			return refuse(errImportedPeopleMappingFailed, "action %s changes nothing: the pages are so for them already", input.Action)
		}
		if opens {
			asks, action = workspaceLeftAsksOpen, leftPersonPagesOpenedAction
			pages, err = openPageRuleRowsAgain(app, workspaceID, person.UserID, person.closesUntil(), false)
		} else {
			asks, action = workspaceLeftAsksClosed, leftPersonPagesClosedAction
			err = closePageRuleRows(app, workspaceID, map[string]int64{person.UserID: person.closesUntil()}, now)
			notePageSharingChangedAfterCommit(app, workspaceID)
		}
		if err != nil {
			return err
		}
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_workspace_left_members}} SET [[asks]] = {:asks}, [[chosen_by]] = {:actor}, [[chosen_at]] = {:now}
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId}`).Bind(dbx.Params{
		"asks": asks, "actor": actorID, "now": now, "workspaceId": workspaceID, "userId": person.UserID,
	}).Execute(); err != nil {
		return err
	}
	return auditLeftPersonPages(app, authorization.Organization.OrganizationID, workspaceID, actorID, action, person.UserID, pages)
}

// auditLeftPersonPages keeps on the organization's audit log whose pages of
// a workspace closed or opened again, and how many.
func auditLeftPersonPages(app core.App, organizationID, workspaceID, actorID, action, userID string, pages int) error {
	if organizationID == "" {
		return nil
	}
	account, err := app.FindRecordById("users", userID)
	if err != nil {
		return err
	}
	return recordOrganizationAuditEvent(app, organizationAuditEvent{
		ID: core.GenerateDefaultRandomId(), OrganizationID: organizationID, WorkspaceID: workspaceID, ActorID: actorID,
		Action: action, TargetType: "workspace_member", TargetID: userID, OccurredAt: time.Now().UTC().UnixMilli(),
		Metadata: map[string]any{"member": firstNonempty(strings.TrimSpace(account.GetString("name")), account.GetString("email")), "userId": userID, "pages": pages},
	})
}
