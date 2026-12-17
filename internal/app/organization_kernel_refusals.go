package app

// What a refused request says to fix (request_refusal.go,
// request_field_problems.go), for the organization module's routes: its
// refusals name the field and what it takes as the rest of the API's do,
// after the route's own words, the status and code staying the route's.
var (
	Refuse             = refuse
	BodyRefusal        = bodyRefusal
	RefusalReason      = refusalReason
	RefusalMessage     = refusalMessage
	RequestBodyProblem = requestBodyProblem
)

// ListCursorTakes is what a list's cursor takes, as a request with one that
// isn't the list's is told.
const ListCursorTakes = "cursor is the nextCursor of the last list, or left out to start"
