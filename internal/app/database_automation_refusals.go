package app

import (
	"fmt"
	"time"
	"unicode/utf8"
)

// What a refused database automation says to fix (request_refusal.go): the
// field as the request names it (trigger.conditions[1].operator …) and why,
// after "Check the automation details.", and an automation in a state the
// change can't start from says that state instead of where its revision is
// read again. Status and code stay the route's.

// databaseAutomationRefused refuses an automation for the reason given.
func databaseAutomationRefused(format string, args ...any) error {
	return refuse(errDatabaseAutomationInvalid, format, args...)
}

// databaseAutomationConflictMessage is a refused automation change's words.
func databaseAutomationConflictMessage(err error) string {
	if reason := refusalReason(err); reason != "" {
		return refusalMessage("The automation can't be changed this way now.", reason)
	}
	return revisionMovedMessage("The automation changed since it was read", revisionReadAutomation)
}

// Refusals more than one automation route says.
var (
	errDatabaseAutomationMutationIDRefused = databaseAutomationRefused(
		"mutationId is a new id of yours, 1–%d characters, so the same change sent again isn't made twice", databaseAutomationMaxIdentifierRunes)
	errDatabaseAutomationDeleted = refuse(errDatabaseAutomationConflict, "the automation is deleted")
)

// databaseAutomationNameAndScopeRefusal is why a trimmed name and scope
// can't be an automation's, or nil. It may be left unnamed, and
// then reads as its maker's.
func databaseAutomationNameAndScopeRefusal(name string, scope databaseAutomationScope) error {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > databaseAutomationMaxNameRunes {
		return databaseAutomationRefused("name is at most %d characters", databaseAutomationMaxNameRunes)
	}
	switch scope.Type {
	case databaseAutomationScopeDatabase:
		if scope.ViewID != "" {
			return databaseAutomationRefused("scope.viewId goes only with scope.type view")
		}
		return nil
	case databaseAutomationScopeView:
		if !boundedAutomationString(scope.ViewID, databaseAutomationMaxIdentifierRunes) {
			return databaseAutomationRefused("scope.viewId names the view, 1–%d characters", databaseAutomationMaxIdentifierRunes)
		}
		return nil
	}
	return databaseAutomationRefused("scope.type is %s or %s, not %q", databaseAutomationScopeDatabase, databaseAutomationScopeView, scope.Type)
}

// databaseAutomationEventsRefusal is why an events trigger's mode and
// conditions can't run, or nil.
func databaseAutomationEventsRefusal(trigger databaseAutomationTrigger) error {
	switch {
	case trigger.Mode != "any" && trigger.Mode != "all":
		return databaseAutomationRefused("trigger.mode is any or all, not %q", trigger.Mode)
	case len(trigger.Conditions) == 0:
		return databaseAutomationRefused("trigger.conditions is empty: name at least one, such as row_added")
	case trigger.Frequency != "" || trigger.Interval != 0 || trigger.Time != "" || trigger.TimeZone != "" ||
		trigger.StartsOn != "" || trigger.EndsOn != "" || len(trigger.Weekdays) != 0 || trigger.MonthDay != 0 || trigger.MonthWeek != 0:
		return databaseAutomationRefused("trigger's frequency, interval, time, timeZone, startsOn, endsOn, weekdays, monthDay and monthWeek go only with type schedule")
	}
	return nil
}

// databaseAutomationConditionRefusal is why one events condition can't run,
// or nil.
func databaseAutomationConditionRefusal(index int, condition databaseAutomationTriggerCondition) error {
	at := fmt.Sprintf("trigger.conditions[%d].", index)
	if condition.Closed {
		return refuse(errDatabaseAutomationPropertyHidden, "%sclosed is a condition's on a property this account can't see: someone who sees it can change the automation", at)
	}
	if condition.Again {
		return databaseAutomationRefused("%svalue is from before the property's type changed: choose the condition again, without again", at)
	}
	switch condition.Type {
	case databaseAutomationTriggerRowAdded:
		if condition.PropertyID != "" || condition.Operator != "" || len(condition.Value) > 0 {
			return databaseAutomationRefused("%spropertyId, operator and value go only with type property_edited", at)
		}
	case databaseAutomationTriggerPropertyEdited:
		switch {
		case condition.PropertyID != "" && !boundedAutomationString(condition.PropertyID, databaseAutomationMaxIdentifierRunes):
			return databaseAutomationRefused("%spropertyId is at most %d characters", at, databaseAutomationMaxIdentifierRunes)
		// Any property's edit names no value; one property's may.
		case condition.PropertyID == "" && (condition.Operator != "" || len(condition.Value) > 0):
			return databaseAutomationRefused("%soperator and value go with a propertyId: any property's edit names no value", at)
		case !databaseAutomationConditionValueValid(condition.Operator, condition.Value):
			return databaseAutomationRefused("%svalue doesn't go with operator %q: is, is_not, contains and does_not_contain take text, a number or a list; "+
				"starts_with and ends_with text; greater_than and the like a number; is_empty and none no value", at, condition.Operator)
		}
	default:
		return databaseAutomationRefused("%stype is %s or %s, not %q", at, databaseAutomationTriggerRowAdded, databaseAutomationTriggerPropertyEdited, condition.Type)
	}
	return nil
}

// validateDatabaseAutomationScheduleTrigger admits the recurring
// frequencies: every N days; every N weeks on chosen weekdays; every N
// months on a day of the month (a short month uses its last day) or on the
// first to fourth or last weekday; every N years on the start date. A
// refusal names every field at fault as the schedule names it (interval,
// weekdays …), each with why.
func validateDatabaseAutomationScheduleTrigger(trigger databaseAutomationTrigger) error {
	if trigger.Type != databaseAutomationTriggerSchedule {
		return databaseAutomationRefused("type is %s", databaseAutomationTriggerSchedule)
	}
	problems := []apiErrorField{}
	problem := func(name, format string, args ...any) {
		problems = append(problems, apiErrorField{Name: name, Problem: fmt.Sprintf(format, args...)})
	}
	limit := databaseAutomationScheduleIntervalLimit(trigger.Frequency)
	if limit == 0 {
		problem("frequency", "frequency is daily, weekly, monthly or yearly, not %q", trigger.Frequency)
	} else if trigger.Interval < 1 || trigger.Interval > limit {
		problem("interval", "interval is 1 to %d for %s, not %d", limit, trigger.Frequency, trigger.Interval)
	}
	switch trigger.Frequency {
	case databaseAutomationScheduleFrequencyWeekly:
		if !validDatabaseAutomationScheduleWeekdays(trigger.Weekdays, 1, 7) {
			problem("weekdays", "weekdays names 1 to 7 days, each once from 0 (Sunday) to 6 (Saturday), in order")
		}
		if trigger.MonthDay != 0 || trigger.MonthWeek != 0 {
			problem("monthDay", "monthDay and monthWeek go only with frequency monthly")
		}
	case databaseAutomationScheduleFrequencyMonthly:
		byDay := trigger.MonthDay >= 1 && trigger.MonthDay <= 31 && trigger.MonthWeek == 0 && len(trigger.Weekdays) == 0
		byWeekday := trigger.MonthDay == 0 && trigger.MonthWeek >= 1 && trigger.MonthWeek <= 5 &&
			validDatabaseAutomationScheduleWeekdays(trigger.Weekdays, 1, 1)
		if !byDay && !byWeekday {
			problem("monthDay", "a monthly schedule names monthDay (1 to 31) alone, or monthWeek (1 to 4, 5 for the last) and one weekday")
		}
	default:
		if len(trigger.Weekdays) != 0 || trigger.MonthDay != 0 || trigger.MonthWeek != 0 {
			problem("weekdays", "weekdays, monthDay and monthWeek go only with frequency weekly or monthly: a daily schedule runs every day, a yearly one on its start date's day")
		}
	}
	if _, _, ok := parseDatabaseAutomationScheduleTime(trigger.Time); !ok {
		problem("time", `time is "midnight" (once between midnight and 3am, the screen's "Around midnight") or a time of day as HH:MM, not %q`, trigger.Time)
	}
	if !boundedAutomationString(trigger.TimeZone, databaseAutomationMaxIdentifierRunes) {
		problem("timeZone", "timeZone is an IANA time zone such as Asia/Seoul")
	} else if _, err := time.LoadLocation(trigger.TimeZone); err != nil {
		problem("timeZone", "timeZone is an IANA time zone such as Asia/Seoul, not %q", trigger.TimeZone)
	}
	start, started := parseDatabaseAutomationScheduleDate(trigger.StartsOn)
	if !started {
		problem("startsOn", "startsOn is a date as YYYY-MM-DD, not %q", trigger.StartsOn)
	}
	if trigger.EndsOn != "" {
		if end, valid := parseDatabaseAutomationScheduleDate(trigger.EndsOn); !valid {
			problem("endsOn", "endsOn is left out, or a date as YYYY-MM-DD, not %q", trigger.EndsOn)
		} else if started && end.Ordinal < start.Ordinal {
			problem("endsOn", "endsOn is on or after startsOn")
		}
	}
	// It ends on a date or after so many runs ("종료일"), not both.
	if trigger.EndsAfter < 0 || trigger.EndsAfter > databaseAutomationScheduleMaxRuns {
		problem("endsAfter", "endsAfter is left out, or 1 to %d runs", databaseAutomationScheduleMaxRuns)
	} else if trigger.EndsAfter > 0 && trigger.EndsOn != "" {
		problem("endsAfter", "endsOn and endsAfter aren't both named: a schedule ends on a date or after so many runs")
	}
	if trigger.Mode != "" || len(trigger.Conditions) != 0 {
		problem("mode", "mode and conditions go only with type events")
	}
	if len(problems) == 0 {
		return nil
	}
	return refuseFields(errDatabaseAutomationInvalid, problems...)
}

// databaseAutomationActionRefusal is why an automation's steps can't run
// unattended, or nil: the action document's own reason where it says one.
func databaseAutomationActionRefusal(err error) error {
	if reason := databaseAutomationActionReason(err); reason != "" {
		return databaseAutomationRefused("%s", reason)
	}
	return databaseAutomationRefused("actionDocument is a list of steps the automation runs, each a type it takes with that type's fields")
}

// databaseAutomationActionReason is a step's refusal's reason at its place in
// the automation, one about the whole document staying about it.
func databaseAutomationActionReason(err error) string {
	if refusalReason(err) == "" {
		return ""
	}
	if automationWholeStep(err) {
		return "actionDocument: " + refusalReason(err)
	}
	return "actionDocument." + refusalReason(err)
}
