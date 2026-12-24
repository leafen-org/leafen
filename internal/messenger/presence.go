package messenger

import (
	"context"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Presence, as Slack's Web API and live line have it: users.setPresence
// (away by the person's own word, or auto — following what they do),
// users.getPresence, and for those who follow a person (presence_sub) the
// presence_change when they become active or away. Who is active is the live
// line's to know; only "away" by one's own word is kept in the file.
func (w *web) registerPresence(api *slackapi.API) {
	api.Handle(usersSetPresenceMethod, changing(w.setPresence))
	api.Handle(usersSetActiveMethod, reading(w.setActive))
	api.Handle(usersGetPresenceMethod, reading(w.getPresence))
	presence := w.live.Presence
	presence.Name = ids.OfAccount
	presence.MaySee = w.maySeePresence
	presence.ManualAway = func(ctx context.Context, accountID string) bool {
		data := w.service.Data()
		if data == nil {
			return false
		}
		away, err := data.ManualAway(ctx, accountID)
		return err == nil && away
	}
}

// maySeePresence keeps of the people one asks to follow those of their
// workspace — a guest's, those they see (store.Colleagues).
func (w *web) maySeePresence(ctx context.Context, person account.Identity, users []string) []string {
	data := w.service.Data()
	if data == nil || len(users) == 0 {
		return nil
	}
	seen, err := data.Colleagues(ctx, person.UserID, users)
	if err != nil {
		return nil
	}
	return seen
}

func (w *web) setPresence(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// The Web API's two: auto, or away by hand.
	away := false
	switch arg(call, "presence") {
	case "away":
		away = true
	case "auto":
	default:
		return nil, slackapi.NotOneOf("presence")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetManualAway(me.user.PK, away)
	}); err != nil {
		return nil, err
	}
	w.live.SetManualAway(me.account.UserID, away)
	return slackapi.Result{}, nil
}

// setActive is Slack's users.setActive, which it retired: it answers ok and
// changes nothing — who is active is the live line's to know.
func (w *web) setActive(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.people.member(ctx, call); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

func (w *web) getPresence(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	who, mine := me.account.UserID, true
	if id := arg(call, "user"); id != "" && id != me.user.ID {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil || !person.Here() {
			return nil, slackapi.Refuse("user_not_found")
		}
		// One a guest doesn't see is no one to them (guests_people.go).
		if seen, err := seesPerson(ctx, me, person.PK); err != nil {
			return nil, err
		} else if !seen {
			return nil, slackapi.Refuse("user_not_found")
		}
		if person.App != "" {
			return slackapi.Answer(presenceAnswer{Presence: "active"}), nil
		}
		who, mine = person.AccountID, false
	}
	standing := w.live.Standing(who)
	result := presenceAnswer{Presence: "away"}
	if standing.Active {
		result.Presence = "active"
	}
	if !mine {
		return slackapi.Answer(result), nil
	}
	away, err := me.data.ManualAway(ctx, who)
	if err != nil {
		return nil, err
	}
	result.Online, result.AutoAway, result.ManualAway, result.ConnectionCount = &standing.Online, &standing.AutoAway, &away, &standing.Connections
	if !standing.LastActivity.IsZero() {
		result.LastActivity = standing.LastActivity.Unix()
	}
	return slackapi.Answer(result), nil
}
