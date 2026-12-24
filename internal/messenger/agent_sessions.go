package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Agents' sessions (the Web API's agents.sessions.*): a thread agents work in,
// or a whole code channel, with a title and each agent's status — active,
// processing (a working line with a stop button, for an hour unless said
// again), suspended (waiting on the person) or closed — which everyone in the
// conversation sees and may rename. A person's stop and rename reach the agents
// as agent_session_stopped and agent_session_title_changed.

var sessionStatuses = map[string]int{"suspended": 4, "processing": 3, "active": 2, "closed": 1}

const processingLasts = 3600

func (w *web) registerAgentSessions(api *slackapi.API) {
	api.Handle("agents.sessions.setStatus", changing(w.sessionSetStatus))
	api.Handle("agents.sessions.rename", changing(w.sessionRename))
	// The messenger's own, for its screens: what a session is, a page of them
	// (agent_session_list.go), a person's renaming of one (the Web API's method
	// is the agent's alone), and their stop.
	api.Handle("agents.sessions.info", reading(w.sessionInfo))
	api.Handle("agents.sessions.list", reading(w.sessionsAll))
	api.Handle("agents.sessions.setTitle", changing(w.sessionRename))
	api.Handle("agents.sessions.stop", changing(w.sessionStop))
}

// sessionPlace is the session a call names: a thread by channel_id and
// thread_ts, or a code channel by channel_id alone.
func (w *web) sessionPlace(ctx context.Context, me caller, call *slackapi.Call) (store.Channel, int64, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, arg(call, "channel_id"))
	if err != nil || !readable(me, channel) {
		return channel, 0, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
	}
	_, coded := me.data.AgentChannelOf(ctx, channel.PK)
	given := arg(call, "thread_ts")
	switch {
	case coded == nil && given != "":
		return channel, 0, slackapi.Refuse("thread_ts_not_allowed")
	case coded == nil:
		return channel, 0, nil
	case given == "":
		return channel, 0, slackapi.Refuse("thread_ts_required")
	}
	thread, ok := store.ParseTS(given)
	if !ok {
		return channel, 0, slackapi.Refuse("thread_ts_required")
	}
	if _, err := me.data.Message(ctx, channel.PK, thread); err != nil {
		return channel, 0, found(err, "session_not_found")
	}
	return channel, thread, nil
}

// sessionStatus is a session's own status: the weightiest of its agents',
// processing counting for an hour.
func (w *web) sessionStatus(one store.AgentSession) (string, []map[string]any) {
	best, agents := "", []map[string]any{}
	for _, state := range one.Agents {
		status := state.Status
		if status == "processing" && state.Until < w.now().Unix() {
			status = "active"
		}
		if sessionStatuses[status] > sessionStatuses[best] {
			best = status
		}
		agent := map[string]any{"app_id": state.App, "status": status}
		if status == "processing" {
			agent["until"] = state.Until
		}
		var looks map[string]any
		if json.Unmarshal([]byte(state.Looks), &looks) == nil {
			for name, value := range looks {
				agent[name] = value
			}
		}
		agents = append(agents, agent)
	}
	if best == "" {
		best = "active"
	}
	return best, agents
}

// sessionObject is a session as the screens are told of it.
func (w *web) sessionObject(ctx context.Context, me caller, channel store.Channel, one store.AgentSession) map[string]any {
	status, agents := w.sessionStatus(one)
	installed, _ := w.apps.installed(ctx)
	stoppable := false
	for _, agent := range agents {
		for _, app := range installed {
			if app.app.ID == agent["app_id"] {
				agent["user"] = app.bot.ID
				if asBot, _ := app.manifest.Hears("agent_session_stopped"); asBot && agent["status"] == "processing" {
					stoppable = true
				}
			}
		}
	}
	object := map[string]any{"channel": channel.ID, "title": one.Title, "status": status, "agents": agents, "stoppable": stoppable}
	for _, state := range one.Agents {
		if status == "processing" && state.Status == status {
			until, _ := object["date_status_processing_expire"].(int64)
			object["date_status_processing_expire"] = max(until, state.Until)
		}
	}
	if one.Thread != 0 {
		object["thread_ts"] = store.TS(one.Thread)
	}
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.Initiator}); err == nil {
		if person, ok := people[one.Initiator]; ok {
			object["initiator_user_id"] = person.ID
		}
	}
	return object
}

// tellSession has everyone in the conversation, and whoever else sees a code
// channel's state, see the session as it is.
func (w *web) tellSession(ctx context.Context, me caller, channel store.Channel, thread int64) {
	one, err := me.data.AgentSessionOf(ctx, channel.PK, thread)
	if err != nil {
		return
	}
	event := realtime.Event{"type": "agent_session"}
	for name, value := range w.sessionObject(ctx, me, channel, one) {
		event[name] = value
	}
	coded, _ := me.data.AgentChannelOf(ctx, channel.PK)
	w.tellCodeWatchers(ctx, me, channel, coded, event)
}

func (w *web) sessionSetStatus(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	status := arg(call, "status")
	if _, known := sessionStatuses[status]; !known {
		return nil, slackapi.Refuse("invalid_status")
	}
	channel, thread, err := w.sessionPlace(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_authorized")
	}
	title := strings.TrimSpace(arg(call, "title"))
	if utf8.RuneCountInString(title) > 200 {
		return nil, slackapi.Refuse("invalid_title")
	}
	initiator := int64(0)
	if who := arg(call, "initiator_user_id"); who != "" {
		person, err := me.data.PersonByID(ctx, me.workspace, who)
		if err != nil || !person.Here() {
			return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
		}
		initiator = person.PK
	} else if thread != 0 {
		if parent, err := me.data.Message(ctx, channel.PK, thread); err == nil {
			initiator = parent.User
		}
	}
	looks := map[string]any{}
	for _, name := range []string{"icon_emoji", "icon_url", "username"} {
		if word := arg(call, name); word != "" && word != "null" {
			looks[name] = word
		}
	}
	state := store.AgentState{App: me.app, Bot: me.user.PK, Status: status}
	if status == "processing" {
		state.Until = w.now().Unix() + processingLasts
	}
	raw, _ := json.Marshal(looks)
	state.Looks = string(raw)
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if _, err := writer.OpenAgentSession(channel.PK, thread, title, initiator, w.now().Unix()); err != nil {
			return err
		}
		return writer.SetAgentState(channel.PK, thread, state)
	})
	if err != nil {
		return nil, err
	}
	w.tellSession(ctx, me, channel, thread)
	one, err := me.data.AgentSessionOf(ctx, channel.PK, thread)
	if err != nil {
		return nil, err
	}
	whole, _ := w.sessionStatus(one)
	answer := slackapi.Result{"status": whole, "agent_status": status, "title": one.Title}
	if installed, err := w.apps.installed(ctx); err == nil && status == "processing" {
		for _, app := range installed {
			if asBot, _ := app.manifest.Hears("agent_session_stopped"); app.app.ID == me.app && !asBot {
				answer["warning"] = "missing_agent_session_stopped_event_subscription"
			}
		}
	}
	return answer, nil
}

// sessionRename titles a session: an agent's, or a person's from the
// screen, which its agents hear of. A code channel's title is its name too.
func (w *web) sessionRename(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(arg(call, "title"))
	if title == "" || utf8.RuneCountInString(title) > 200 {
		return nil, slackapi.Refuse("invalid_title")
	}
	channel, thread, err := w.sessionPlace(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Archived {
		return nil, slackapi.Refuse("is_archived")
	}
	before, err := me.data.AgentSessionOf(ctx, channel.PK, thread)
	if err != nil {
		return nil, found(err, "session_not_found")
	}
	if thread == 0 {
		if err := w.renameCodeChannel(ctx, me, channel, title); err != nil {
			return nil, err
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAgentSessionTitle(channel.PK, thread, title) }); err != nil {
		return nil, err
	}
	w.tellSession(ctx, me, channel, thread)
	if me.app == "" {
		event := realtime.Event{"type": "agent_session_title_changed", "channel": channel.ID, "title": title, "user": me.user.ID, "team_id": me.workspace.ID}
		if thread != 0 {
			event["thread_ts"] = store.TS(thread)
		}
		if before.Title != "" {
			event["previous_title"] = before.Title
		}
		w.tellAgents(ctx, me.workspace.ID, before, event)
	}
	return slackapi.Result{"title": title}, nil
}

// tellAgents tells each agent of a session something of it, once: an app
// installed in several workspaces of the organization by its installation
// where the session is (workspace), else its first.
func (w *web) tellAgents(ctx context.Context, workspace string, one store.AgentSession, event realtime.Event) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return
	}
	for _, state := range one.Agents {
		var told *heardBy
		for at, app := range installed {
			if app.app.ID == state.App && (told == nil || app.installation.Workspace == workspace) {
				told = &installed[at]
			}
		}
		if told != nil {
			w.tellApp(ctx, told.installation, maps.Clone(event))
		}
	}
}

func (w *web) sessionInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, thread, err := w.sessionPlace(ctx, me, call)
	if err != nil {
		return nil, err
	}
	one, err := me.data.AgentSessionOf(ctx, channel.PK, thread)
	if err != nil {
		return nil, found(err, "session_not_found")
	}
	return slackapi.Result{"session": w.sessionObject(ctx, me, channel, one)}, nil
}

// sessionStop is a person's stop: the agents processing there hear of it. In
// a thread or a direct message they say themselves when they stopped; in a
// code channel, where an agent once stopped says nothing more (the Web API's
// rule), their work is over as the stop is pressed.
func (w *web) sessionStop(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channel, thread, err := w.sessionPlace(ctx, me, call)
	if err != nil {
		return nil, err
	}
	one, err := me.data.AgentSessionOf(ctx, channel.PK, thread)
	if err != nil {
		return nil, found(err, "session_not_found")
	}
	working := store.AgentSession{}
	for _, state := range one.Agents {
		if state.Status == "processing" && state.Until >= w.now().Unix() {
			working.Agents = append(working.Agents, state)
		}
	}
	event := realtime.Event{"type": "agent_session_stopped", "channel": channel.ID, "user": me.user.ID, "streaming_message_ts": w.streamingIn(channel, thread)}
	if thread != 0 {
		event["thread_ts"] = store.TS(thread)
	}
	_, coded := me.data.AgentChannelOf(ctx, channel.PK)
	if coded == nil && len(working.Agents) > 0 {
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			for _, state := range working.Agents {
				state.Status, state.Until = "active", 0
				if err := writer.SetAgentState(channel.PK, thread, state); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
		w.tellSession(ctx, me, channel, thread)
	}
	w.tellAgents(ctx, me.workspace.ID, working, event)
	return slackapi.Result{}, nil
}

// streamingIn are the messages being streamed in a session now.
func (w *web) streamingIn(channel store.Channel, thread int64) []string {
	w.apps.mu.Lock()
	defer w.apps.mu.Unlock()
	found := []string{}
	for key, one := range w.apps.streams {
		if one.channel.PK == channel.PK && (thread == 0 || one.thread == thread) {
			found = append(found, key[strings.LastIndex(key, "/")+1:])
		}
	}
	return found
}

// streamSession has a stream begin its thread's session, working, and its
// end leave it active: the one whose thread it is began it.
func (w *web) streamSession(ctx context.Context, me caller, channel store.Channel, thread int64, status string) {
	if thread == 0 {
		return
	}
	if _, coded := me.data.AgentChannelOf(ctx, channel.PK); coded == nil {
		thread = 0
	}
	initiator := int64(0)
	if parent, err := me.data.Message(ctx, channel.PK, thread); err == nil {
		initiator = parent.User
	}
	state := store.AgentState{App: me.app, Bot: me.user.PK, Status: status, Looks: "{}"}
	if status == "processing" {
		state.Until = w.now().Unix() + processingLasts
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if _, err := writer.OpenAgentSession(channel.PK, thread, "", initiator, w.now().Unix()); err != nil {
			return err
		}
		return writer.SetAgentState(channel.PK, thread, state)
	}); err == nil {
		w.tellSession(ctx, me, channel, thread)
	}
}
