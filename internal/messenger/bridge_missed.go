package messenger

import (
	"context"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/slackline"
	"leafen.org/leafen/internal/messenger/store"
)

// What was said on Slack while this server didn't hear it: its line was down,
// or the app was out of the channel for a while. How far a channel was heard
// is kept with it (Bridge.Heard), and moves on only while nothing before is
// missed, so what is read again begins where the hearing ended.

// threadsLookedOver is how old a thread's first message may be for its
// replies missed while the line was down to be looked for.
const threadsLookedOver = 7 * 24 * time.Hour

// heardOnce is how far a channel joined before that was kept had been heard:
// up to the latest message the two have in common.
func heardOnce(ctx context.Context, data *store.Store, bridge store.Bridge) (int64, error) {
	last, err := data.LastFromSlack(ctx, bridge.ID)
	if err != nil {
		return 0, err
	}
	since := bridge.CreatedAt * 1_000_000
	if at, ok := slackexport.Time(last); ok {
		since = max(since, at)
	}
	return since, nil
}

// fill brings what was said on Slack in a channel since it was last heard,
// and has it go on. What Slack doesn't let the app read of it is told of.
func (line *slackLine) fill(ctx context.Context, bridge store.Bridge) error {
	line.behind[bridge.ID] = true
	if channel, err := line.data.ChannelByPK(ctx, 0, bridge.Conversation); err != nil || channel.Archived {
		return err
	}
	since := bridge.Heard
	if since == 0 {
		since = line.first[bridge.ID]
	}
	upTo, err := line.missed(ctx, bridge, since)
	switch {
	case slackline.Refused(err, outOfIt...):
		line.stop(ctx, bridge.ID, whyOf(err))
		return nil
	case err != nil && !slackline.Refused(err):
		return err
	}
	unread := err != nil
	if err = line.data.Write(ctx, func(writer *store.Writer) error { return writer.HeardUpTo(bridge.ID, max(since, upTo)) }); err != nil {
		return err
	}
	delete(line.behind, bridge.ID)
	among := line.among[bridge.ID]
	delete(line.among, bridge.ID)
	if among > 0 {
		line.bridges.web.tellHistoryChanged(ctx, line.data, bridge.Conversation)
	}
	line.goOn(ctx, bridge.ID, among, unread)
	return nil
}

// missed brings what was said there since a time, and what was changed of what
// was said before it, and says up to when it was read.
func (line *slackLine) missed(ctx context.Context, bridge store.Bridge, since int64) (upTo int64, err error) {
	type reply struct {
		slackexport.Message
		Latest string `json:"latest_reply"`
	}
	page := struct {
		Messages []reply `json:"messages"`
		More     struct {
			Cursor string `json:"next_cursor"`
		} `json:"response_metadata"`
	}{}
	found, changed := []slackexport.Message{}, []slackexport.Message{}
	read := func(method string, args map[string]any, each func(reply) error) error {
		for cursor := ""; ; cursor = page.More.Cursor {
			page.Messages, page.More.Cursor = nil, ""
			args["channel"], args["limit"], args["cursor"] = bridge.Channel, 200, cursor
			if err := line.slack.Call(ctx, method, args, &page); err != nil {
				return err
			}
			for _, one := range page.Messages {
				if err := each(one); err != nil {
					return err
				}
			}
			if page.More.Cursor == "" {
				return nil
			}
		}
	}
	threads := []string{}
	if err := read("conversations.history", map[string]any{"oldest": store.TS(since - threadsLookedOver.Microseconds())}, func(one reply) error {
		at, ok := slackexport.Time(one.TS)
		if ok && at > since {
			found = append(found, one.Message)
		} else if ok && one.Edited != nil {
			if edited, ok := slackexport.Time(one.Edited.TS); ok && edited > since {
				changed = append(changed, one.Message)
			}
		}
		if at, ok := slackexport.Time(one.Latest); ok && at > since {
			threads = append(threads, one.TS)
		}
		return nil
	}); err != nil {
		return 0, err
	}
	for _, thread := range threads {
		if err := read("conversations.replies", map[string]any{"ts": thread, "oldest": store.TS(since)}, func(one reply) error {
			if at, ok := slackexport.Time(one.TS); ok && at > since && one.TS != thread {
				found = append(found, one.Message)
			}
			return nil
		}); err != nil {
			return 0, err
		}
	}
	// In the order they were said, a reply after what it answers.
	slices.SortFunc(found, func(a, b slackexport.Message) int { return strings.Compare(a.TS, b.TS) })
	for _, message := range found {
		among, err := line.bring(ctx, bridge, message)
		if err != nil {
			return 0, err
		}
		if among {
			line.among[bridge.ID]++
		}
		if at, ok := slackexport.Time(message.TS); ok {
			upTo = max(upTo, at)
		}
	}
	for _, message := range changed {
		if err := line.changeIn(ctx, bridge, message); err != nil {
			return 0, err
		}
	}
	return upTo, nil
}
