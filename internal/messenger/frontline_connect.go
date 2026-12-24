package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Frontline members and other organizations: sharing with another organization
// is all members' by default but not guests' or frontline members' — no admin
// setting gives it them. A frontline member takes, answers and sends no
// invitation of another organization, is shown none, neither joins nor is added
// to a channel shared with one, and opens no direct message across. One is a
// frontline member while their organization manages frontline access
// (store.IsFrontline); a guest is kept out by the guests' rule. The methods
// that do nothing else are refused them with the rest of what a frontline
// member may not do (frontline_limits.go).

// keptFromConnect refuses a frontline member what crosses to another
// organization.
func keptFromConnect(ctx context.Context, data *store.Store, org string, user int64) error {
	frontline, err := data.IsFrontline(ctx, org, user)
	if err == nil && frontline {
		err = slackapi.Refuse("user_is_restricted")
	}
	return err
}
