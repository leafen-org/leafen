package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// What a refused database query says to fix (request_refusal.go): the field
// as the request names it and why, after "Check the database query
// conditions.".

// databaseQueryRefusal is a query refused for a reason. It reads as the bare
// code, which is what a query's callers tell its failures apart by.
type databaseQueryRefusal struct{ reason string }

func (refusal *databaseQueryRefusal) Error() string { return errorCodeDatabaseQueryInvalid }

// databaseQueryRefused refuses a query for the reason given.
func databaseQueryRefused(format string, args ...any) error {
	return &databaseQueryRefusal{reason: fmt.Sprintf(format, args...)}
}

// databaseQueryRefusedReason is what a refused query says to fix, or "".
func databaseQueryRefusedReason(err error) string {
	var refusal *databaseQueryRefusal
	if errors.As(err, &refusal) {
		return refusal.reason
	}
	return ""
}

// databaseQueryInputProblem is why a query's own fields can't be used.
func databaseQueryInputProblem(input databaseQueryRequest) string {
	if problem := identifierFieldProblem("dataSourceId", input.DataSourceID, maxGraphIdentifierLength, true); problem != "" {
		return problem
	}
	switch {
	case input.Limit < 1 || input.Limit > maxDatabaseQueryResultRows:
		return fmt.Sprintf("limit is a number from 1 to %d, not %d", maxDatabaseQueryResultRows, input.Limit)
	case input.ViewID != nil && *input.ViewID == "":
		return "viewId is empty: leave it out to read the data source without a view"
	case input.ViewID != nil && len(*input.ViewID) > maxGraphBlockIdentifierLength:
		return identifierFieldProblem("viewId", *input.ViewID, maxGraphBlockIdentifierLength, true)
	case input.Search != nil && len([]rune(*input.Search)) > maxDatabaseQuerySearchRunes:
		return textFieldProblem("search", *input.Search, maxDatabaseQuerySearchRunes, false)
	case !slices.Contains([]string{databaseSubitemScopeAll, databaseSubitemScopeParents, databaseSubitemScopeChildren}, input.SubitemScope):
		return queryChoiceProblem("subitemScope", strings.Join([]string{databaseSubitemScopeAll, databaseSubitemScopeParents, databaseSubitemScopeChildren}, ", "), input.SubitemScope)
	case input.SubitemScope != databaseSubitemScopeChildren && input.SubitemParentID != nil:
		return "subitemParentId goes with subitemScope " + databaseSubitemScopeChildren
	case input.SubitemScope == databaseSubitemScopeChildren && (input.SubitemParentID == nil || *input.SubitemParentID == ""):
		return "subitemScope " + databaseSubitemScopeChildren + " needs subitemParentId, the row whose sub-items are read"
	case input.SubitemParentID != nil && len(*input.SubitemParentID) > maxGraphIdentifierLength:
		return identifierFieldProblem("subitemParentId", *input.SubitemParentID, maxGraphIdentifierLength, true)
	}
	return queryChoiceProblem("archiveScope", strings.Join([]string{databaseArchiveScopeActive, databaseArchiveScopeArchived, databaseArchiveScopeAll}, ", "), input.ArchiveScope)
}

// databaseQueryTimeZoneRefused refuses a time zone there is none of.
func databaseQueryTimeZoneRefused(timeZone string) error {
	return databaseQueryRefused("timeZone is an IANA time zone such as Asia/Seoul, or left out for UTC, not %.80q", timeZone)
}

// databaseQueryReferenceTimeRefused refuses a time a query can't run as of.
func databaseQueryReferenceTimeRefused(referenceTime string) error {
	return databaseQueryRefused("referenceTime is a time such as %s, or left out for now, not %.80q", time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC).Format(time.RFC3339), referenceTime)
}

// databaseQueryFilterProblem is why one condition of a filter can't be used.
func databaseQueryFilterProblem(filter databaseQueryFilter, property storedDatabaseQueryProperty, known bool) string {
	switch {
	case filter.PropertyID == "":
		return "a condition of filterGroup has an empty propertyId"
	case !known:
		return fmt.Sprintf("a condition of filterGroup names propertyId %.80q, which isn't a property of this data source a query reads", filter.PropertyID)
	case !databaseQueryFilterOperatorAllowed(property.Type, filter.Operator):
		return fmt.Sprintf("a condition of filterGroup has operator %.80q, which a %s property (%s) doesn't take", filter.Operator, property.Type, filter.PropertyID)
	}
	return `a relative_to_today condition's value is {"direction": this, past or next, "unit": day, week, month or year, "count": 1 or more, left out with this}`
}
