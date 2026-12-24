package app

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A paused automation says which of its steps stopped it and why, beside its
// reason: the step's refusal as a run of it would answer ("actions[2].
// propertyId names a property …"), or the delivery its step couldn't send.
// Its list, its API and an agent read the step's place (pausedStep, from 0 as
// actionDocument.actions counts) and the words (pausedDetail); turning it on
// again clears both with its reason.

// Migration 989 keeps them on the definition; one paused before it says its
// reason alone, as before.
var databaseAutomationPausedDetailSQL = []string{
	"ALTER TABLE `leafen_database_automation_definitions` ADD COLUMN `paused_detail` TEXT NOT NULL DEFAULT ''",
}

const databaseAutomationMaxPausedDetailRunes = 600

func ensureNativeDatabaseAutomationPausedDetailSchema(app core.App) error {
	for _, statement := range databaseAutomationPausedDetailSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeDatabaseAutomationPausedDetailSchema(app)
}

func validateNativeDatabaseAutomationPausedDetailSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info('leafen_database_automation_definitions') " +
		"WHERE `name` = 'paused_detail' AND `notnull` = 1 AND `dflt_value` = \"''\"").Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// databaseAutomationPausedDetail is what a refusal that stopped an automation
// says of its step, bounded: a refused change of its page that names no field
// says its own words; none when it says nothing.
func databaseAutomationPausedDetail(err error) string {
	detail := strings.TrimSpace(refusalReason(err))
	var refused *graphRequestError
	if detail == "" && errors.As(err, &refused) {
		detail = strings.TrimSpace(refused.message)
	}
	if utf8.RuneCountInString(detail) > databaseAutomationMaxPausedDetailRunes {
		detail = string([]rune(detail)[:databaseAutomationMaxPausedDetailRunes-1]) + "…"
	}
	return detail
}

// databaseAutomationDeliveryPausedDetail is the step whose delivery failed
// for good, by its place in the automation's actions, and what the delivery
// answered.
func databaseAutomationDeliveryPausedDetail(app core.App, delivery storedDatabaseAutomationDelivery, errorCode string) string {
	place := -1
	// dropped read: unread, the detail names the channel without the step's place
	_ = app.DB().NewQuery(`SELECT CAST([[action]].[[key]] AS INTEGER)
		FROM {{leafen_database_automation_definitions}} AS [[definition]], json_each([[definition]].[[action_json]], '$.actions') AS [[action]]
		WHERE [[definition]].[[id]] = {:id} AND json_extract([[action]].[[value]], '$.id') = {:actionId} LIMIT 1`).
		Bind(dbx.Params{"id": delivery.DefinitionID, "actionId": delivery.ActionID}).Row(&place)
	what := fmt.Sprintf("its %s couldn't be sent after several tries", delivery.Channel)
	if errorCode = strings.TrimSpace(errorCode); errorCode != "" {
		what += " (" + errorCode + ")"
	}
	if place < 0 {
		return what
	}
	return fmt.Sprintf("actions[%d]: %s", place, what)
}

var databaseAutomationPausedStepPattern = regexp.MustCompile(`^actionDocument\.actions\[(\d+)\]|^actions\[(\d+)\]`)

// databaseAutomationPausedStep is the place of the step a paused detail
// names, or nil.
func databaseAutomationPausedStep(detail string) *int {
	match := databaseAutomationPausedStepPattern.FindStringSubmatch(detail)
	if match == nil {
		return nil
	}
	place, err := strconv.Atoi(match[1] + match[2])
	if err != nil {
		return nil
	}
	return &place
}
