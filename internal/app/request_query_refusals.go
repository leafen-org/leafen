package app

import "fmt"

// What a refused read of a list or of a window of one says to fix
// (request_refusal.go): the parameter as its query names it and what it
// takes, after the read's "Check the … query.". A value is shown as it came,
// cut where it runs long.

// queryCountProblem is why a parameter isn't a count its read takes.
func queryCountProblem(name string, most int, given string) string {
	return fmt.Sprintf("%s is a number from 1 to %d, not %.80q", name, most, given)
}

// queryChoiceProblem is why a parameter isn't a value it takes, one or
// several with commas between.
func queryChoiceProblem(name, choice, given string) string {
	return fmt.Sprintf("%s is %s or left out, not %.80q", name, choice, given)
}

// queryCursorProblem is why a cursor isn't one to go on from: not the list's,
// another person's, or of another list.
const queryCursorProblem = "cursor isn't a nextCursor this list gave: leave it out to read from the start"

// queryCursorLimitProblem is why a cursor of the list itself is refused when
// it comes with another limit than its window had.
func queryCursorLimitProblem(had, given int) string {
	return fmt.Sprintf("cursor goes on with the limit it was given with, %d, not %d", had, given)
}

// queryCursorReason is why a list refused its cursor: what its refusal says,
// or that the cursor isn't one of its.
func queryCursorReason(err error) string {
	return firstNonempty(refusalReason(err), queryCursorProblem)
}

// databaseQueryCursorRefused answers a database query's cursor it can't go on
// from: one another query gave, or one whose query goes by another order now
// (databaseQueryCursorState.goingOn), or whose pages were being worked out
// when the database changed.
const databaseQueryCursorRefused = "Check the database query: cursor isn't a nextCursor this query gave, " +
	"or the sorts, filters or order it reads by changed since. To go on, send the query again without cursor " +
	"and read it from its first page, in place of the pages read so far."

// queryPathProblem is why a read's path can't name what it reads.
const queryPathProblem = "an ID in the path is empty or too long"
