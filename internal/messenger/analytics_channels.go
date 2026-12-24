package messenger

import (
	"context"
	"math"
	"sort"
	"sync"

	"leafen.org/leafen/internal/messenger/store"
)

// The channels' use over some days: how many different people wrote, read
// and reacted in each needs every line of those days, so it is put together
// the way the days are (use_days.go) and kept until another day is over.

// channelsKept is how many periods' use of an organization's channels is
// kept: a page's and the one before it, for a few pages.
const channelsKept = 8

type channelPeriod struct {
	org      string
	from, to int64
}

// channelPeople are who wrote, read and reacted in a channel, as sets.
type channelPeople struct {
	store.ChannelUse
	wrote, viewed, reacted peopleSet
}

// channelsUse is the use of each of an organization's channels from one
// day to another, both counted.
func (w *web) channelsUse(ctx context.Context, me caller, from, to int64) (map[int64]store.ChannelUse, error) {
	period := channelPeriod{me.workspace.Org, from, to}
	w.useDays.mu.Lock()
	last := w.lastWholeDay()
	if w.useDays.channelsAsOf != last || len(w.useDays.channels) >= channelsKept {
		w.useDays.channelsAsOf, w.useDays.channels = last, map[channelPeriod]map[int64]store.ChannelUse{}
	}
	kept := w.useDays.channels[period]
	w.useDays.mu.Unlock()
	if kept != nil {
		return kept, nil
	}
	places, err := me.data.UsePlaces(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	days := []int64{}
	for day := from; day <= to; day++ {
		days = append(days, day)
	}
	var mu sync.Mutex
	people, channels := map[int64]int{}, map[int64]*channelPeople{}
	err = eachDay(ctx, days, func(ctx context.Context, day int64) error {
		rows := []store.UseRow{}
		if err := me.data.EachUse(ctx, day, func(row store.UseRow) {
			if place := places[row.Conversation]; place.Kind == "public" || place.Kind == "private" {
				rows = append(rows, row)
			}
		}); err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		for _, row := range rows {
			at, known := people[row.User]
			if !known {
				at = len(people)
				people[row.User] = at
			}
			one := channels[row.Conversation]
			if one == nil {
				one = &channelPeople{ChannelUse: store.ChannelUse{Conversation: row.Conversation}}
				channels[row.Conversation] = one
			}
			one.Posted += row.Posted
			one.Reactions += row.Reacted
			if row.Posted > 0 {
				one.wrote = one.wrote.including(at)
			}
			if row.Viewed {
				one.viewed = one.viewed.including(at)
			}
			if row.Reacted > 0 {
				one.reacted = one.reacted.including(at)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	found := make(map[int64]store.ChannelUse, len(channels))
	for pk, one := range channels {
		one.Posters, one.Viewers, one.Reactors = one.wrote.count(), one.viewed.count(), one.reacted.count()
		found[pk] = one.ChannelUse
	}
	w.useDays.mu.Lock()
	defer w.useDays.mu.Unlock()
	if w.useDays.channelsAsOf == last {
		w.useDays.channels[period] = found
	}
	return found, nil
}

// changed is how much a number grew since the period before, in percent.
func changed(before, now int) int {
	switch {
	case before == now:
		return 0
	case before == 0:
		return 100
	}
	return int(math.Round(100 * float64(now-before) / float64(before)))
}

// channelRows are a channels page's lines: the public channels of the
// workspaces the caller may see, and their use over the days, with how the
// posters changed since the days before them, as many.
func (w *web) channelRows(ctx context.Context, me caller, from, to int64, workspaces ...string) ([]map[string]any, error) {
	all, err := me.data.ConversationsIn(ctx, me.user.PK, me.workspace.Org, workspaces)
	if err != nil {
		return nil, err
	}
	people := map[int64]store.ChannelPeople{}
	for _, workspace := range workspaces {
		found, err := me.data.ChannelsPeople(ctx, workspace)
		if err != nil {
			return nil, err
		}
		for pk, one := range found {
			// A guest of one of its workspaces is a guest of the channel.
			one.Guests = max(one.Guests, people[pk].Guests)
			people[pk] = one
		}
	}
	used, err := w.channelsUse(ctx, me, from, to)
	if err != nil {
		return nil, err
	}
	before, err := w.channelsUse(ctx, me, from-(to-from+1), from-1)
	if err != nil {
		return nil, err
	}
	channels, asked := []store.Channel{}, []int64{}
	for _, channel := range all {
		if _, counted := people[channel.PK]; counted && channel.Kind == "public" {
			channels, asked = append(channels, channel), append(asked, channel.PK)
		}
	}
	written, err := me.data.MessagesWritten(ctx, asked, store.DayTime(from).UnixMicro(), store.DayTime(to+1).UnixMicro())
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(channels))
	for _, channel := range channels {
		counts, use := people[channel.PK], used[channel.PK]
		row := map[string]any{"channel_id": channel.ID, "name": channel.Name, "created": channel.CreatedAt,
			"external_orgs": counts.Outside, "total_members": counts.Members, "full_members": counts.Members - counts.Guests, "guests": counts.Guests,
			// Every message, an app's and the messenger's own lines too, beside
			// the people's alone; some of those may be deleted since.
			"messages_posted": max(written[channel.PK], use.Posted), "messages_posted_by_members": use.Posted, "members_who_posted": use.Posters,
			"members_who_posted_change": changed(before[channel.PK].Posters, use.Posters), "members_who_viewed": use.Viewers,
			"reactions_added": use.Reactions, "members_who_reacted": use.Reactors}
		if channel.Latest != 0 {
			row["last_active"] = channel.Latest / 1_000_000
		}
		if len(workspaces) > 1 {
			row["workspaces"] = channel.Workspaces
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a]["name"].(string) < rows[b]["name"].(string) })
	return rows, nil
}
