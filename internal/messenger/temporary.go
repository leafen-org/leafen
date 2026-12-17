package messenger

import (
	"context"
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// joinUntil reads conversations.join's until (unix seconds): joining for a
// while, as Slack's "참여…" menu — today only, 48 hours, a week. It must be
// later than now and within eight days; none joins for good.
func joinUntil(call *slackapi.Call, now time.Time) (int64, error) {
	raw := arg(call, "until")
	if raw == "" {
		return 0, nil
	}
	until, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || until <= now.Unix() || until > now.Add(8*24*time.Hour).Unix() {
		return 0, slackapi.Refuse("invalid_until")
	}
	return until, nil
}

// keepMembership makes a temporary member one for good, as Slack's "계속
// 이용하시겠어요?": at once, with no line in the channel.
func (w *web) keepMembership(ctx context.Context, me caller, channel store.Channel) (slackapi.Result, error) {
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetLeaveAt(channel.PK, me.user.PK, 0) }); err != nil {
		return nil, err
	}
	kept, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel.ID)
	if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "channel_joined", "channel": conversationObject(me, kept, nil)})
	return w.joinedAnswer(ctx, me, kept, false)
}

// leaveDue takes temporary members out of the channels whose time has come,
// as leaving does: no line in the channel, they and its people hear of it.
func (w *web) leaveDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	due, err := data.DueLeaves(ctx, w.now())
	if err != nil {
		return
	}
	for _, one := range due {
		left := false
		if err := data.Write(ctx, func(writer *store.Writer) error {
			var err error
			left, err = writer.LeaveIfDue(one.Conversation, one.User, w.now())
			return err
		}); err != nil || !left {
			continue
		}
		w.canvases.recheckPerson(one.User)
		channel, err := data.ChannelByPK(ctx, one.User, one.Conversation)
		if err != nil {
			continue
		}
		people, err := data.PeopleByPK(ctx, store.Workspace{Org: channel.Org}, []int64{one.User})
		if err != nil || people[one.User].ID == "" {
			continue
		}
		if one.Account != "" {
			w.live.Send([]string{one.Account}, leftEvent(channel, people[one.User].ID, ""))
		}
		if accounts, err := data.MemberAccounts(ctx, channel.PK); err == nil {
			w.live.Send(accounts, realtime.Event{"type": "member_left_channel", "user": people[one.User].ID, "channel": channel.ID,
				"channel_type": memberChannelType(channel.Kind)})
		}
	}
}
