package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// The channels the steps of an app's workflows make, and the people they put
// in them.

// makeChannel makes a channel, private where it is asked, with those who look
// after it in it. A name taken already is only the one asked for: the channel
// has when it was made after it.
func (turn *turn) makeChannel(ctx context.Context, step workflowdoc.Step) error {
	private, kind := turn.in(step, "is_private") == true, "public"
	if private {
		kind = "private"
	}
	if refusal := slackapi.BotMay(turn.me.installation.BotScopes, conversationsCreateMethod, kind); refusal != nil {
		return refusal
	}
	name := strings.ToLower(strings.ReplaceAll(turn.inWords(step, "channel_name"), " ", "-"))
	made, err := turn.call(ctx, conversationsCreateMethod, map[string]any{"name": name, "is_private": private})
	if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) && refusal.Code == "name_taken" {
		when := "-" + strconv.FormatInt(turn.web.now().Unix(), 10)
		begins := []rune(name)
		name = string(begins[:min(len(begins), mostChannelName-len(when))]) + when
		made, err = turn.call(ctx, conversationsCreateMethod, map[string]any{"name": name, "is_private": private})
	}
	if err != nil {
		return err
	}
	id, managers := made["channel"].(conversationWire).ID, turn.inIDs(step, "manager_ids")
	turn.out(step, "channel_id", id)
	turn.out(step, "manager_ids", asAny(managers))
	if err := turn.invite(ctx, id, managers); err != nil {
		return err
	}
	return turn.managed(ctx, id, managers)
}

// invite has the bot put people in a channel it is in, those there already
// staying.
func (turn *turn) invite(ctx context.Context, id string, people []string) error {
	channel, err := turn.channelOf(ctx, id)
	if err != nil {
		return err
	}
	in, err := turn.me.data.MemberIDs(ctx, channel.PK)
	if err != nil {
		return err
	}
	new := slices.DeleteFunc(slices.Clone(people), func(one string) bool { return one == turn.bot.ID || slices.Contains(in, one) })
	if len(new) == 0 {
		return nil
	}
	_, err = turn.call(ctx, conversationsInviteMethod, map[string]any{"channel": id, "users": strings.Join(new, ",")})
	return err
}

// managed has people look after a channel, as its managers.
func (turn *turn) managed(ctx context.Context, id string, people []string) error {
	if len(people) == 0 {
		return nil
	}
	channel, err := turn.channelOf(ctx, id)
	if err != nil {
		return err
	}
	return turn.me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range people {
			user, err := writer.UserNumber(one)
			if err != nil {
				return found(err, "user_not_found")
			}
			if err := writer.SetManager(channel.PK, user, true, turn.web.now().Unix()); err != nil {
				return err
			}
		}
		return nil
	})
}
