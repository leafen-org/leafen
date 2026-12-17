package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// otherProfile is the member whose profile an administrator changes for
// them (users.profile.set's user), as Slack lets one: an administrator a
// member's, an owner an administrator's, the primary owner an owner's —
// always someone below them. It is never an app's or an agent's to do: what
// administrators alone do isn't theirs unasked, and this is asked of no one.
// The address stays the account's, changed where the server's accounts are.
func (w *web) otherProfile(ctx context.Context, call *slackapi.Call, me caller, id string) (store.Person, error) {
	if call.Person.App.Name != "" || call.Person.ConnectionID != "" || call.Token != nil {
		return store.Person{}, slackapi.Refuse("not_allowed_token_type")
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return store.Person{}, err
	}
	if !isAdmin(self.Role) || self.Deactivated {
		return store.Person{}, slackapi.Refuse("not_admin")
	}
	person, err := me.data.PersonByID(ctx, me.workspace, id)
	if err != nil || person.Role == "" || person.Kind == "bot" {
		return person, slackapi.Refuse("user_not_found")
	}
	if above(person.Role) >= above(self.Role) {
		return person, slackapi.Refuse("cannot_update_admin_user")
	}
	return person, nil
}
