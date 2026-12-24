package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// usersInfos answers people by their IDs, at most a hundred at once — those
// a screen meets that it didn't know, as a shared channel's members come or
// someone of another organization writes —: each as users.info finds them
// (a guest sees only the people of their conversations), and which of them
// aren't there for the caller. Someone of another server is as their
// server last told, as users.list has them; users.info, asked of one, asks
// that server again. A screen asks once for those it met together, and a
// failure is the call's, to ask again: never someone left nameless as if
// they weren't there. The name is ours.
func (w *web) usersInfos(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	wanted, err := names(call, "users")
	if err != nil {
		return nil, err
	}
	if len(wanted) == 0 || len(wanted) > mostAsked {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	people, missing := []store.Person{}, []string{}
	for _, id := range wanted {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if errors.Is(err, store.ErrNotFound) {
			missing = append(missing, id)
			continue
		} else if err != nil {
			return nil, err
		}
		if seen, err := seesPerson(ctx, me, person.PK); err != nil {
			return nil, err
		} else if !seen {
			missing = append(missing, id)
			continue
		}
		people = append(people, person)
	}
	teams, err := outsideTeams(ctx, me.data)
	if err != nil {
		return nil, err
	}
	objects := make([]userWire, 0, len(people))
	for _, person := range people {
		objects = append(objects, ofTeam(userRecord(me.workspace, person), teams[person.ID]))
	}
	if err := w.putLocales(ctx, me, call, people, objects); err != nil {
		return nil, err
	}
	return slackapi.Answer(usersInfosAnswer{Users: objects, Missing: missing}), nil
}
