package messenger

import (
	"context"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// users.list: a workspace's people, a page at a time.

const (
	// mostPeopleAPage is the most a page holds — a greater limit is taken as
	// that — and the most a call that names no limit is answered: of more
	// than that it is told to name one, as in the Web API (limit_required).
	mostPeopleAPage = 1000
	// briefPeopleAPage is how many an agent is answered where it says none.
	briefPeopleAPage = 100
	// afterPerson begins a next_cursor: the rest is the person the page
	// ended with.
	afterPerson = "u"
)

// peopleAsked is whom a call asks for, how many a page, and whether it named
// a limit.
func (w *web) peopleAsked(ctx context.Context, me caller, call *slackapi.Call) (store.Workspace, store.PeopleAsk, int, bool, error) {
	place, ask := me.workspace, store.PeopleAsk{Outside: flag(call, "include_external"), Members: flag(call, "brief")}
	// Those of every workspace the caller is in (places), or of the one
	// team_id names.
	for _, one := range me.places() {
		ask.Places = append(ask.Places, one.ID)
	}
	if team := arg(call, "team_id"); team != "" && me.app == "" && me.bot == "" {
		named, ok := me.in(team)
		if !ok {
			return place, ask, 0, false, slackapi.Refuse("team_access_not_granted")
		}
		place, ask.Places = named, []string{named.ID}
	}
	seen, err := sightOf(ctx, me)
	if err != nil {
		return place, ask, 0, false, err
	}
	ask.Guest = seen.guest
	if cursor := arg(call, "cursor"); cursor != "" {
		after, led := strings.CutPrefix(cursor, afterPerson)
		if ask.After, err = strconv.ParseInt(after, 10, 64); err != nil || !led {
			return place, ask, 0, false, slackapi.Refuse("invalid_cursor")
		}
	}
	limit, err := strconv.Atoi(arg(call, "limit"))
	if err != nil || limit <= 0 {
		return place, ask, mostPeopleAPage, false, nil
	}
	return place, ask, min(limit, mostPeopleAPage), true, nil
}

func (w *web) usersList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	place, ask, limit, named, err := w.peopleAsked(ctx, me, call)
	if err != nil {
		return nil, err
	}
	fields := w.searchedFields(ctx, me)
	if flag(call, "brief") {
		if !named {
			limit = briefPeopleAPage
		}
		return briefPeople(ctx, me, place, ask, limit, func(person store.Person) bool {
			// One not told addresses finds nobody by theirs either.
			if !toldAddresses(call) {
				person.Profile.Email = ""
			}
			return saysOf(person, arg(call, "query"), searchedWords(fields[person.PK])...)
		})
	}
	page, next, err := me.data.PeoplePage(ctx, place, ask, limit)
	if err != nil {
		return nil, err
	}
	if next != 0 && !named {
		return nil, slackapi.Refuse("limit_required")
	}
	teams, err := outsideTeams(ctx, me.data)
	if err != nil {
		return nil, err
	}
	members := make([]userWire, 0, len(page))
	for _, person := range page {
		object := userRecord(me.workspace, person)
		// A member's profile says what it is found by, too.
		if person.Role != "" {
			object = withSearched(object, fields[person.PK])
		}
		members = append(members, ofTeam(object, teams[person.ID]))
	}
	if err := w.putLocales(ctx, me, call, page, members); err != nil {
		return nil, err
	}
	return slackapi.Answer(usersListAnswer{Members: members, CacheTS: w.now().Unix(), ResponseMetadata: peopleCursor(next)}), nil
}

// briefPeople is a page of people as an agent reads them, of those it asks
// for: pages are read on until it is full, so that one asking by a name
// isn't answered with nobody and a cursor.
func briefPeople(ctx context.Context, me caller, place store.Workspace, ask store.PeopleAsk, limit int, asked func(store.Person) bool) (slackapi.Result, error) {
	members := []map[string]any{}
	for {
		page, next, err := me.data.PeoplePage(ctx, place, ask, mostPeopleAPage)
		if err != nil {
			return nil, err
		}
		for at, person := range page {
			if !asked(person) {
				continue
			}
			members = append(members, briefPerson(person))
			if len(members) == limit {
				if at == len(page)-1 {
					return slackapi.Result{"members": members, "response_metadata": peopleCursor(next)}, nil
				}
				return slackapi.Result{"members": members, "response_metadata": peopleCursor(person.PK)}, nil
			}
		}
		if next == 0 {
			return slackapi.Result{"members": members, "response_metadata": peopleCursor(0)}, nil
		}
		ask.After = next
	}
}

// peopleCursor names where the page after the one that ended with a person
// starts, nothing for the last (0).
func peopleCursor(last int64) conversationsCursorWire {
	if last == 0 {
		return conversationsCursorWire{}
	}
	return conversationsCursorWire{NextCursor: afterPerson + strconv.FormatInt(last, 10)}
}
