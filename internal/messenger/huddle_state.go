package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/store"
)

// tellHuddleState tells a person's workspace that they came into a huddle
// or left it, as Slack's user_huddle_changed: their user with the profile's
// huddle_state ("in_a_huddle", or "default_unset" once out) and the call's
// ID while in.
func (w *web) tellHuddleState(ctx context.Context, data *store.Store, huddle, person string, in bool) {
	one, err := data.HuddleByID(ctx, huddle)
	if err != nil {
		return
	}
	channel, err := data.ChannelByPK(ctx, one.CreatedBy, one.Conversation)
	if err != nil {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	for _, workspace := range workspaces {
		if workspace.Org != channel.Org {
			continue
		}
		someone, err := data.PersonByID(ctx, workspace, person)
		if err != nil {
			return
		}
		changed, err := w.huddleStatus(ctx, data, workspace, someone, in)
		if err == nil && changed {
			if again, err := data.PersonByID(ctx, workspace, person); err == nil {
				someone = again
			}
		}
		user := userRecord(workspace, someone)
		which, until := "", int64(0)
		user.Profile.HuddleState, user.Profile.HuddleStateCallID, user.Profile.HuddleStateExpirationTS = "default_unset", &which, &until
		if in {
			user.Profile.HuddleState, which = "in_a_huddle", huddle
		}
		now := w.now()
		w.sendPersonToOrg(ctx, caller{data: data, workspace: workspace, user: store.User{PK: someone.PK, ID: someone.ID}}, someone.PK,
			userEvent(userEventWire{Type: userHuddleChangedEvent, User: user, CacheTS: now.Unix(), EventTS: store.TS(now.UnixMicro())}))
		if changed {
			// Its status shows where the person's profile does, and apps hear
			// it as their profile and status changed, as any status change.
			_, _ = w.personChanged(ctx, caller{data: data, workspace: workspace, user: store.User{PK: someone.PK, ID: someone.ID}}, someone.PK,
				profileChanged, statusChanged)
		}
		return
	}
}

// huddleStatus is the status a huddle puts on someone: that they are in one, as
// they come in, where they let it (auto_status_huddle, on by default) and have
// none of their own; taken off as they leave, if it is still the huddle's.
// Whether it changed.
func (w *web) huddleStatus(ctx context.Context, data *store.Store, workspace store.Workspace, someone store.Person, in bool) (bool, error) {
	text, canonical, emoji, _ := statusNow(someone.Profile, w.now())
	var words, name, picture string
	switch {
	case in && text == "" && emoji == "":
		prefs, err := data.Prefs(ctx, someone.PK)
		if err != nil || prefs[prefHuddleStatus] == "false" {
			return false, err
		}
		words, name, picture = huddleStatusWords, huddleStatusWords, huddleEmoji
	case !in && canonical == huddleStatusWords:
	default:
		return false, nil
	}
	never := int64(0)
	return true, data.Write(ctx, func(writer *store.Writer) error {
		return writer.EditProfile(someone.PK, workspace.Org, store.ProfileEdit{StatusText: &words, StatusEmoji: &picture,
			StatusCanonical: &name, StatusExpires: &never}, w.now())
	})
}

// The status one is given in a huddle.
const (
	huddleStatusWords = "In a huddle"
	huddleEmoji       = ":headphones:"
)

// endHuddleStatuses takes a huddle's status off those no huddle has in it
// any more, as leaving one does: one a server stopped in left on them.
func (w *web) endHuddleStatuses(ctx context.Context, data *store.Store) {
	left, err := data.StatusesOutHuddles(ctx, huddleStatusWords)
	if err != nil || len(left) == 0 {
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return
	}
	for _, one := range left {
		for _, workspace := range workspaces {
			if workspace.Org != one.Org {
				continue
			}
			people, err := data.PeopleByPK(ctx, workspace, []int64{one.User})
			someone, ok := people[one.User]
			if err != nil || !ok {
				continue
			}
			if changed, err := w.huddleStatus(ctx, data, workspace, someone, false); err == nil && changed {
				_, _ = w.personChanged(ctx, caller{data: data, workspace: workspace, user: store.User{PK: someone.PK, ID: someone.ID}}, someone.PK,
					profileChanged, statusChanged)
			}
			break
		}
	}
}
