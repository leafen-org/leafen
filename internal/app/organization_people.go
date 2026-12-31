package app

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var errOrganizationPeopleQueryInvalid = errors.New(errorCodeOrganizationPeopleQueryInvalid)

type storedOrganizationPerson struct {
	UserID           string `db:"user_id"`
	DisplayName      string `db:"display_name"`
	Email            string `db:"email"`
	Avatar           string `db:"avatar"`
	OrganizationRole string `db:"organization_role"`
	Status           string `db:"status"`
	Revision         int    `db:"revision"`
	// ProvenEmails are their proven addresses that may hold what was typed,
	// a line each, read for a search that may find them by one
	// (organizationPeopleHolding).
	ProvenEmails string `db:"-"`
	// place is where they stand in the read's order, for a read that goes
	// on past them (readOrganizationPeopleInNameOrder).
	place organizationPersonPlace
}

func registerOrganizationPeopleRoutes(event *core.ServeEvent) {
	event.Router.Route(
		organizationPeopleSearchMethod,
		apiRoot+organizationPeopleSearchPath,
		searchOrganizationPeople,
	)
}

func searchOrganizationPeople(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	query := strings.ToLower(strings.TrimSpace(event.Request.URL.Query().Get("q")))
	// "locale=" is the reader's language, whose order the people come in
	// (organization_people_order.go); none reads Unicode's root order.
	locale := strings.TrimSpace(event.Request.URL.Query().Get("locale"))
	// "kind=people" leaves out the accounts installed apps act as, as a
	// search's "생성자" lists people only.
	kind := event.Request.URL.Query().Get("kind")
	// "workspace=" keeps to that workspace's people (organization_people_workspace.go);
	// "invitees=1" adds, for its members, the addresses it invited that no
	// account proves yet, as a person picker and an "@" menu offer them
	// (people_value_invitees.go).
	workspaceID := strings.TrimSpace(event.Request.URL.Query().Get("workspace"))
	withInvitees := workspaceID != "" && kind == "" && event.Request.URL.Query().Get("invitees") == "1"
	limit, err := organizationPeopleLimit(event.Request.URL.Query().Get("limit"))
	if err != nil || organizationID == "" || (kind != "" && kind != "people") ||
		utf8.RuneCountInString(organizationID) > organizationIdentifierMaxRunes ||
		len(workspaceID) > maxWorkspacePermissionIdentifierLength || len(locale) > organizationSettingsLocaleBytes ||
		utf8.RuneCountInString(query) > organizationPeopleQueryRunes {
		return organizationPeopleError(event, refuse(errOrganizationPeopleQueryInvalid, "%s",
			firstNonempty(refusalReason(err), organizationPeopleQueryProblem(query, kind, workspaceID, locale))), "validate")
	}
	rows := []storedOrganizationPerson{}
	unregistered := []string{}
	// A guest, and a restricted member picking in a workspace, see others'
	// names but not their addresses (peopleEmailShown).
	narrow := false
	err = runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		authorization, err := authorizeOrganization(
			txApp, user.Id, organizationID, permissionOrganizationActive,
		)
		if err != nil {
			return err
		}
		var within []string
		if workspaceID != "" {
			if within, err = workspacePickPeople(txApp, user.Id, organizationID, workspaceID); err != nil {
				return err
			}
		}
		if authorization.Role == organizationRoleGuest {
			narrow = true
			rows, err = searchGuestOrganizationPeople(txApp, user, organizationID, query, limit, within, kind == "people", locale)
			return err
		}
		restricted := false
		if workspaceID == "" {
			// Named no workspace, one who is a restricted member wherever they
			// are a member finds whom those workspaces' pickers show them.
			if within, narrow, err = organizationPeopleOfRestricted(txApp, user.Id, organizationID, authorization.Role); err != nil {
				return err
			}
			restricted = narrow
		} else {
			member, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceRead)
			if err != nil && !isPermissionDenied(err) {
				return err
			}
			restricted = err != nil || member.Restricted
			narrow = err == nil && member.Restricted
		}
		order := organizationPeopleOrder{Locale: locale, EmailShown: !narrow && !appTokenCall(event), ReaderID: user.Id}
		if rows, err = readOrganizationPeopleInNameOrder(txApp, organizationID, query, within, kind == "people", order); err != nil {
			return err
		}
		rows = rows[:min(len(rows), limit)]
		if err = fillOrganizationPeople(txApp, rows); err != nil || !withInvitees || len(rows) >= limit {
			return err
		}
		// A restricted member is offered only the people they share a place with; an invitee has
		// no name to be found by, so one not shown others' addresses finds none by what is typed.
		if restricted || query != "" && !order.EmailShown {
			return nil
		}
		invitees, missing, err := peopleValueInviteesToPick(txApp, workspaceID, query, limit-len(rows))
		rows, unregistered = append(rows, invitees...), missing
		return err
	})
	if err == nil {
		err = registerOfferedPeopleValueInvitees(event.App, workspaceID, user.Id, unregistered)
	}
	if err != nil {
		return organizationPeopleError(event, err, "read")
	}
	people := make([]organizationPerson, 0, len(rows))
	for _, row := range rows {
		people = append(people, organizationPerson{
			UserID: row.UserID, DisplayName: row.DisplayName,
			Email: peopleEmailShown(narrow, user.Id, row.UserID, row.Email), Avatar: row.Avatar,
			OrganizationRole: row.OrganizationRole, Status: row.Status,
			Revision: row.Revision,
		})
	}
	return event.JSON(http.StatusOK, organizationPeopleResponse{
		OrganizationID: organizationID, Query: query, Limit: limit, People: people,
	})
}

// organizationPeopleQueryProblem is why an organization's people can't be
// searched as asked.
func organizationPeopleQueryProblem(query, kind, workspaceID, locale string) string {
	if kind != "" && kind != "people" {
		return queryChoiceProblem("kind", "people", kind)
	}
	return firstNonempty(textFieldProblem("q", query, organizationPeopleQueryRunes, false),
		identifierFieldProblem("workspace", workspaceID, maxWorkspacePermissionIdentifierLength, false),
		identifierFieldProblem("locale", locale, organizationSettingsLocaleBytes, false), queryPathProblem)
}

func organizationPeopleLimit(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return organizationPeopleDefaultResults, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 || limit > organizationPeopleMaxResults {
		return 0, refuse(errOrganizationPeopleQueryInvalid, "%s", queryCountProblem("limit", organizationPeopleMaxResults, raw))
	}
	return limit, nil
}

func organizationPeopleError(event *core.RequestEvent, err error, stage string) error {
	switch {
	case errors.Is(err, errOrganizationPeopleQueryInvalid):
		return apiErrorWithCause(
			event, http.StatusBadRequest, errorCodeOrganizationPeopleQueryInvalid,
			refusalMessage("Check the organization user search scope.", refusalReason(err)), "organization_people", stage,
			errorCodeOrganizationPeopleQueryInvalid, err,
		)
	case isPermissionDenied(err):
		status, code, message := organizationRefusal(err)
		return apiErrorWithCause(event, status, code, message, "organization_people", stage, code, err)
	default:
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeOrganizationAuthorityInvalid,
			"Couldn't search organization users.", "organization_people", stage,
			errorCodeOrganizationAuthorityInvalid, err,
		)
	}
}
