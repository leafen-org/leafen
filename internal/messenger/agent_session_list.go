package messenger

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The page of agents' sessions: a person's own — the code channels they are in
// and the threads agents work in that they began, wrote in or follow —, the
// latest first, or every public code channel of the workspace to look around
// (browse), narrowed by words, by who began one, its conversation, its agent
// and its kind (code or thread).

const (
	sessionsAPage = 50
	// How many of a person's threads are looked through, the latest.
	sessionThreadsMost = 1000
	facesOnSession     = 3
)

// listedSession is one of them, before it is told: the people as their numbers.
type listedSession struct {
	channel           store.Channel
	thread            int64
	title, status     string
	begun, agent      int64
	origin            int64
	latest            int64
	beginner, agentID string
}

func (w *web) sessionsAll(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	browse := arg(call, "browse") == "true"
	found, err := w.sessionsSeen(ctx, me, browse)
	if err != nil {
		return nil, err
	}
	// Who and what there is to choose of, before any is chosen.
	agents, beginners := []string{}, []string{}
	kept := []listedSession{}
	words, kind := strings.ToLower(strings.TrimSpace(arg(call, "query"))), arg(call, "kind")
	beginner, agent, place := arg(call, "user"), arg(call, "agent"), arg(call, "channel")
	placePK := int64(0)
	if place != "" {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, place); err == nil {
			placePK = channel.PK
		}
	}
	for _, one := range found {
		if !slices.Contains(agents, one.agentID) {
			agents = append(agents, one.agentID)
		}
		if !slices.Contains(beginners, one.beginner) {
			beginners = append(beginners, one.beginner)
		}
		switch {
		case words != "" && !strings.Contains(strings.ToLower(one.title), words),
			kind == "code" && one.thread != 0, kind == "thread" && one.thread == 0,
			beginner != "" && one.beginner != beginner, agent != "" && one.agentID != agent,
			place != "" && one.channel.ID != place && (one.origin == 0 || one.origin != placePK):
			continue
		}
		kept = append(kept, one)
	}
	from, _ := strconv.Atoi(arg(call, "cursor"))
	from = min(max(from, 0), len(kept))
	page := kept[from:min(from+sessionsAPage, len(kept))]
	next := ""
	if from+len(page) < len(kept) {
		next = strconv.Itoa(from + len(page))
	}
	told, err := sessionsTold(ctx, me, page)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"sessions": told, "agents": agents, "users": beginners, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// sessionsSeen are all of them, the latest first.
func (w *web) sessionsSeen(ctx context.Context, me caller, browse bool) ([]listedSession, error) {
	channels, err := me.data.CodeChannels(ctx, me.user.PK, me.workspace)
	if err != nil {
		return nil, err
	}
	found, pks, people := []listedSession{}, []int64{}, []int64{}
	for _, channel := range channels {
		// One put away is still among a person's own, but nothing to look around.
		if browse && channel.Kind == "public" && !channel.Archived || !browse && channel.IsMember {
			found = append(found, listedSession{channel: channel, title: channel.Name, status: channel.Work.Session, latest: max(channel.Latest, channel.CreatedAt*1_000_000)})
			pks = append(pks, channel.PK)
		}
	}
	origins, err := me.data.CodeOrigins(ctx, pks)
	if err != nil {
		return nil, err
	}
	for at := range found {
		one := origins[found[at].channel.PK]
		found[at].agent, found[at].origin, found[at].begun = one.Bot, one.Origin, one.Initiator
		if one.Initiator == 0 {
			found[at].begun = one.Bot
		}
		people = append(people, one.Bot, found[at].begun)
	}
	if !browse {
		threads, err := me.data.ThreadSessions(ctx, me.user.PK, me.workspace.Org, sessionThreadsMost)
		if err != nil {
			return nil, err
		}
		places := map[int64]store.Channel{}
		for _, one := range threads {
			channel, known := places[one.Conversation]
			if !known {
				if channel, err = me.data.ChannelByPK(ctx, me.user.PK, one.Conversation); err != nil {
					continue
				}
				places[one.Conversation] = channel
			}
			found = append(found, listedSession{channel: channel, thread: one.Thread, title: one.Title, status: one.Status, latest: one.Latest,
				begun: one.Initiator, agent: one.Bot})
			people = append(people, one.Initiator, one.Bot)
		}
		slices.SortStableFunc(found, func(a, b listedSession) int { return int(min(max(b.latest-a.latest, -1), 1)) })
	}
	known, err := me.data.PeopleByPK(ctx, me.workspace, people)
	if err != nil {
		return nil, err
	}
	for at := range found {
		found[at].beginner, found[at].agentID = known[found[at].begun].ID, known[found[at].agent].ID
	}
	return found, nil
}

// sessionsTold are a page of them as the screens are told: each with its first
// people (its agent and who began it before the rest), and a thread with no
// title of its own by what it began with.
func sessionsTold(ctx context.Context, me caller, page []listedSession) ([]map[string]any, error) {
	pks, from := []int64{}, []int64{}
	for _, one := range page {
		if one.thread == 0 {
			pks, from = append(pks, one.channel.PK), append(from, one.origin)
		}
	}
	// Where each was made from, to whoever reads it.
	origins, err := me.data.ReadableIDs(ctx, me.user.PK, from)
	if err != nil {
		return nil, err
	}
	inside, err := me.data.InsideOf(ctx, pks, facesOnSession+2)
	if err != nil {
		return nil, err
	}
	told := []map[string]any{}
	for _, one := range page {
		faces := []string{}
		for _, id := range append([]string{one.agentID, one.beginner}, inside[one.channel.PK].First...) {
			if id != "" && len(faces) < facesOnSession && !slices.Contains(faces, id) {
				faces = append(faces, id)
			}
		}
		if one.thread != 0 && one.title == "" {
			if first, err := me.data.Message(ctx, one.channel.PK, one.thread); err == nil {
				one.title = askedTitle(first)
			}
		}
		object := map[string]any{"channel": one.channel.ID, "channel_type": channelType(one.channel.Kind), "is_private": one.channel.Kind == "private",
			"is_member": one.channel.IsMember, "title": one.title, "status": one.status, "latest": store.TS(one.latest), "initiator_user_id": one.beginner,
			"agent_user_id": one.agentID, "faces": faces, "num_people": inside[one.channel.PK].People}
		if one.thread != 0 {
			object["thread_ts"] = store.TS(one.thread)
		} else {
			object["is_archived"] = one.channel.Archived
			object["origin_channel"] = origins[one.origin]
			object["pr_status"] = one.channel.Work.PRStatus
			object["date_status_processing_expire"] = one.channel.Work.Until
		}
		told = append(told, object)
	}
	return told, nil
}
