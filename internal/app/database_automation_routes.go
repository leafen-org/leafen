package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func registerDatabaseAutomationRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+databaseAutomationListPath, listDatabaseAutomations)
	event.Router.POST(apiRoot+databaseAutomationCreatePath, createDatabaseAutomation).
		Bind(requestBodyLimit(interactiveAutomationMaxBodyBytes))
	event.Router.PATCH(apiRoot+databaseAutomationUpdatePath, updateDatabaseAutomation).
		Bind(requestBodyLimit(interactiveAutomationMaxBodyBytes))
	event.Router.DELETE(apiRoot+databaseAutomationDeletePath, deleteDatabaseAutomation).
		Bind(requestBodyLimit(interactiveAutomationMaxBodyBytes))
	event.Router.POST(apiRoot+databaseAutomationEnabledPath, setDatabaseAutomationEnabled).
		Bind(requestBodyLimit(interactiveAutomationMaxBodyBytes))
	event.Router.POST(apiRoot+databaseAutomationResumePath, resumeDatabaseAutomation).
		Bind(requestBodyLimit(interactiveAutomationMaxBodyBytes))
}

func databaseAutomationRouteIdentity(event *core.RequestEvent) (string, string, string) {
	return strings.TrimSpace(event.Request.PathValue("pageId")),
		strings.TrimSpace(event.Request.PathValue("databaseId")),
		strings.TrimSpace(event.Request.PathValue("automationId"))
}

// databaseAutomationActor is the person signed in or through their key; ok false when
// it answered 401 instead, err then that answer's write.
func databaseAutomationActor(event *core.RequestEvent) (*core.Record, bool, error) {
	user, ok := authenticatedUser(event)
	if !ok {
		return nil, false, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	return user, true, nil
}

func writeDatabaseAutomationError(event *core.RequestEvent, err error) error {
	if isDLPPolicyDecisionError(err) {
		return writeDLPPolicyError(event, err, "database-automation")
	}
	if storageErr, ok := persistentWriteStorageAPIError(
		event, err, persistentWriteDatabaseAutomation, "transaction",
	); ok {
		return storageErr
	}
	switch {
	case isPermissionDenied(err), errors.Is(err, errDatabaseAutomationNotFound):
		return answerDatabaseChangeRefused(event, func() error {
			return apiError(event, http.StatusNotFound, errorCodeDatabaseAutomationNotFound, "Automation not found.")
		})
	case errors.Is(err, errHeldStepShut):
		// A new one is on at once, and one turned on runs: neither while a step of it is as it came in (held_things_read.go).
		return apiError(event, http.StatusConflict, errorCodeHeldShut, refusalMessage("This automation is still off.", refusalReason(err)))
	case errors.Is(err, errDatabaseAutomationUnsupported):
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseAutomationUnsupported, refusalMessage("This automation isn't supported yet.", refusalReason(err)))
	case errors.Is(err, errDatabaseAutomationPropertyHidden):
		if fields := refusalFields(err); len(fields) > 0 {
			apiErrorAbout(event, nil, fields...)
		}
		return apiError(event, http.StatusForbidden, errorCodeDatabaseAutomationPropertyHidden, refusalMessage("The automation can't run as this account.", refusalReason(err)))
	case errors.Is(err, errDatabaseAutomationInvalid):
		// A property it names that its database hasn't, with the ones it has
		// (database_automation_property_refs.go).
		if fields := refusalFields(err); len(fields) > 0 {
			apiErrorAbout(event, nil, fields...)
		}
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseAutomationInvalid, refusalMessage("Check the automation details.", refusalReason(err)))
	case errors.Is(err, errDatabaseAutomationMutationIDReused):
		return apiError(event, http.StatusConflict, errorCodeDatabaseAutomationMutationIDReused, "This ID was used for a different automation change.")
	case errors.Is(err, errDatabaseAutomationConflict):
		return apiError(event, http.StatusConflict, errorCodeDatabaseAutomationConflict, databaseAutomationConflictMessage(err))
	default:
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeDatabaseAutomationUnavailable, "Couldn't process the automation.", err)
	}
}

func listDatabaseAutomations(event *core.RequestEvent) error {
	user, ok, err := databaseAutomationActor(event)
	if !ok {
		return err
	}
	pageID, databaseID, _ := databaseAutomationRouteIdentity(event)
	response, err := listDatabaseAutomationDefinitions(event.App, user.Id, pageID, databaseID, event.Request.URL.Query().Get("after"))
	if err != nil {
		return writeDatabaseAutomationError(event, err)
	}
	return event.JSON(http.StatusOK, response)
}

func createDatabaseAutomation(event *core.RequestEvent) error {
	user, ok, err := databaseAutomationActor(event)
	if !ok {
		return err
	}
	input := databaseAutomationDefinitionInput{}
	if err := event.BindBody(&input); err != nil {
		return writeDatabaseAutomationError(event, bodyRefusal(errDatabaseAutomationInvalid, "database automation", err))
	}
	pageID, databaseID, _ := databaseAutomationRouteIdentity(event)
	giveTurnsBackForSlackSteps(event.Request, input.ActionDocument)
	response, err := createDatabaseAutomationDefinition(event.App, user.Id, pageID, databaseID, input)
	if err != nil {
		return writeDatabaseAutomationError(event, err)
	}
	status := http.StatusCreated
	if response.Duplicate {
		status = http.StatusOK
	}
	return event.JSON(status, response)
}

func updateDatabaseAutomation(event *core.RequestEvent) error {
	user, ok, err := databaseAutomationActor(event)
	if !ok {
		return err
	}
	input := databaseAutomationDefinitionInput{}
	sent := databaseAutomationSentFields{}
	if err := rereadableRequestBody(event); err != nil {
		return writeDatabaseAutomationError(event, bodyRefusal(errDatabaseAutomationInvalid, "database automation", err))
	}
	if err := event.BindBody(&input); err != nil {
		return writeDatabaseAutomationError(event, bodyRefusal(errDatabaseAutomationInvalid, "database automation", err))
	}
	if err := event.BindBody(&sent); err != nil {
		return writeDatabaseAutomationError(event, bodyRefusal(errDatabaseAutomationInvalid, "database automation", err))
	}
	pageID, databaseID, automationID := databaseAutomationRouteIdentity(event)
	giveTurnsBackForSlackSteps(event.Request, input.ActionDocument)
	response, err := updateDatabaseAutomationDefinition(event.App, user.Id, pageID, databaseID, automationID, input, sent)
	if err != nil {
		return writeDatabaseAutomationError(event, err)
	}
	return event.JSON(http.StatusOK, response)
}

func mutateDatabaseAutomationState(event *core.RequestEvent, operation string) error {
	user, ok, err := databaseAutomationActor(event)
	if !ok {
		return err
	}
	input := databaseAutomationMutationInput{}
	if err := event.BindBody(&input); err != nil {
		return writeDatabaseAutomationError(event, bodyRefusal(errDatabaseAutomationInvalid, "database automation change", err))
	}
	pageID, databaseID, automationID := databaseAutomationRouteIdentity(event)
	response, err := setDatabaseAutomationDefinitionState(event.App, user.Id, pageID, databaseID, automationID, operation, input)
	if err != nil {
		return writeDatabaseAutomationError(event, err)
	}
	return event.JSON(http.StatusOK, response)
}

func deleteDatabaseAutomation(event *core.RequestEvent) error {
	return mutateDatabaseAutomationState(event, "delete")
}

func setDatabaseAutomationEnabled(event *core.RequestEvent) error {
	return mutateDatabaseAutomationState(event, "enabled")
}

func resumeDatabaseAutomation(event *core.RequestEvent) error {
	return mutateDatabaseAutomationState(event, "resume")
}
