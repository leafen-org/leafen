package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// turn is one go at a run: whom its steps are done as (me, who published
// the workflow), the bot its messages come from, and the run as it stands.
type turn struct {
	web      *web
	me       caller
	bot      store.User
	workflow store.Workflow
	run      *store.Run
	state    *runState
}

// turn makes ready to go on with a run: who published the workflow must
// still be there.
func (engine *workflowEngine) turn(ctx context.Context, data *store.Store, workflow store.Workflow, run *store.Run, state *runState) (*turn, error) {
	if workflow.App != "" {
		return engine.appTurn(ctx, data, workflow, run, state)
	}
	me, err := engine.web.callerOf(ctx, data, workflow.Workspace, workflow.PublishedBy)
	if err != nil {
		return nil, err
	}
	people, err := data.PeopleByPK(ctx, me.workspace, []int64{workflow.Bot})
	if err != nil {
		return nil, err
	}
	bot, ok := people[workflow.Bot]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &turn{web: engine.web, me: me, bot: store.User{PK: bot.PK, ID: bot.ID}, workflow: workflow, run: run, state: state}, nil
}

// callerOf is a person of a workspace as someone the messenger itself makes
// calls as, refused when they left or may no longer act.
func (w *web) callerOf(ctx context.Context, data *store.Store, workspaceID string, user int64) (caller, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return caller{}, err
	}
	at := slices.IndexFunc(workspaces, func(workspace store.Workspace) bool { return workspace.ID == workspaceID })
	if at < 0 {
		return caller{}, slackapi.Refuse("team_not_found")
	}
	people, err := data.PeopleByPK(ctx, workspaces[at], []int64{user})
	if err != nil {
		return caller{}, err
	}
	person, ok := people[user]
	if !ok || person.Deactivated || person.Role == "" {
		return caller{}, slackapi.Refuse("account_inactive")
	}
	if w.checks.MayAct != nil {
		if may, err := w.checks.MayAct(ctx, person.AccountID); err != nil || !may {
			return caller{}, errors.Join(err, slackapi.Refuse("account_inactive"))
		}
	}
	me := caller{data: data, itself: true, user: store.User{PK: person.PK, ID: person.ID}, workspace: workspaces[at]}
	me.account.UserID, me.account.Name, me.account.Email = person.AccountID, person.RealName, person.Profile.Email
	return me, nil
}

// wait is what a step waits for: a person's answer, a time.
type wait struct {
	user int64
	due  int64
	// bounded fails the step once due comes, instead of passing it.
	bounded bool
	// then is done once the run is kept waiting, so whoever it asks finds it
	// so; nil for nothing.
	then func(ctx context.Context)
}

// fits says whether a step's inputs, the values they name in their places,
// make at most fillbound.Most together, and what started the run did: a
// value named over and over would otherwise make words without end before
// anything weighs them.
func (turn *turn) fits(step workflowdoc.Step) bool {
	if turn.state.Overfilled || !turn.state.Vars.Fits(step.Inputs) {
		return false
	}
	return turn.workflow.App == "" || appdoc.Fits(step.Inputs, turn.state.named)
}

// word is a step's input that is words, the values it names in their places.
func (turn *turn) word(step workflowdoc.Step, name string) string {
	return strings.TrimSpace(turn.state.Vars.Fill(step.Word(name)))
}

// value is a step's input that names one value whole, or is one.
func (turn *turn) value(step workflowdoc.Step, name string) workflowdoc.Value {
	return turn.state.Vars.One(step.Word(name))
}

// id is the ID a step's input says: one written, or a value's.
func (turn *turn) id(step workflowdoc.Step, name string) string {
	if ids := turn.value(step, name).IDs(); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// people are whom a step's input names: each written or a value's.
func (turn *turn) people(step workflowdoc.Step, name string) []string {
	given, found := []string{}, []string{}
	if !step.Input(name, &given) {
		given = []string{step.Word(name)}
	}
	for _, one := range given {
		for _, id := range turn.state.Vars.One(one).IDs() {
			if !slices.Contains(found, id) {
				found = append(found, id)
			}
		}
	}
	return found
}

func (turn *turn) give(step workflowdoc.Step, name, kind string, is any) {
	turn.state.Vars[step.ID+"."+name] = workflowdoc.Value{Type: kind, Is: is}
}

// call makes one of the messenger's own methods' calls as who published the
// workflow.
func (turn *turn) call(ctx context.Context, method string, args map[string]any) (slackapi.Result, error) {
	return turn.web.api.Do(ctx, method, turn.me, turn.state.Origin, args)
}

// do does a step: what it gives is among the run's values after; a step
// that waits says for what.
func (turn *turn) do(ctx context.Context, step workflowdoc.Step) (*wait, error) {
	if !turn.fits(step) {
		return nil, slackapi.Refuse("values_too_long")
	}
	switch step.Type {
	case "send_channel", "send_user", "reply":
		return turn.send(ctx, step)
	case "send_ephemeral":
		return nil, turn.whisper(ctx, step)
	case "add_reaction", "remove_reaction":
		channel, message, err := turn.message(ctx, step, "to")
		if err != nil {
			return nil, err
		}
		return nil, turn.web.putReaction(ctx, turn.me, turn.bot, channel, message, step.Word("emoji"), step.Type == "add_reaction")
	case "form":
		person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, turn.state.Person)
		if err != nil {
			return nil, found(err, "nobody_to_ask")
		}
		return &wait{user: person.PK}, nil
	case "branch":
		if into := step.Pick(turn.state.Vars); into != "" {
			turn.state.At = append(turn.state.At, frame{Block: into})
		} else {
			turn.state.passed()
		}
		return nil, nil
	case "repeat":
		over := []workflowdoc.Value{}
		if times, err := strconv.Atoi(turn.word(step, "times")); err == nil && times > 0 {
			// Past the most, the step fails as it does for too many items:
			// never fewer turns than asked, said to be done.
			if times > workflowdoc.MostRepeats {
				return nil, slackapi.Refuse("too_many_items")
			}
			for at := range times {
				over = append(over, workflowdoc.Value{Type: workflowdoc.Number, Is: float64(at + 1)})
			}
		} else {
			over = turn.value(step, "items").Each()
		}
		if len(over) == 0 {
			turn.state.passed()
			return nil, nil
		}
		if len(over) > workflowdoc.MostRepeats {
			return nil, slackapi.Refuse("too_many_items")
		}
		turn.state.At = append(turn.state.At, frame{Block: step.ID, Over: over})
		turn.give(step, "item", over[0].Type, over[0].Is)
		turn.give(step, "number", workflowdoc.Number, float64(1))
		return nil, nil
	case "delay":
		return turn.delay(step)
	case "collect":
		given, values := []string{}, []any{}
		step.Input("values", &given)
		for _, one := range given {
			for _, value := range turn.state.Vars.One(one).Each() {
				values = append(values, map[string]any{"type": value.Type, "is": value.Is})
			}
		}
		turn.give(step, "items", workflowdoc.Values, values)
		return nil, nil
	case "convert":
		value := turn.value(step, "value").Convert(step.Word("type"))
		turn.give(step, "value", value.Type, value.Is)
		return nil, nil
	}
	if app, function, ok := step.App(); ok {
		return turn.app(ctx, step, app, function)
	}
	if strings.HasPrefix(step.Type, slackStep) {
		return turn.slack(ctx, step)
	}
	if strings.HasPrefix(step.Type, "list_") {
		return nil, turn.list(ctx, step)
	}
	if strings.HasPrefix(step.Type, "canvas_") {
		return nil, turn.canvas(ctx, step)
	}
	if strings.HasPrefix(step.Type, "sheet_") {
		return nil, turn.sheet(ctx, step)
	}
	return nil, turn.channel(ctx, step)
}

// delay waits for some seconds, or until a time ("2026-12-14T09:00", or a
// value that is one).
func (turn *turn) delay(step workflowdoc.Step) (*wait, error) {
	now := turn.web.now()
	if seconds, err := strconv.ParseFloat(turn.word(step, "seconds"), 64); err == nil && seconds > 0 {
		if seconds > 366*24*3600 {
			return nil, slackapi.Refuse("invalid_time")
		}
		return &wait{due: now.Unix() + int64(seconds)}, nil
	}
	until := turn.value(step, "until")
	if at, ok := until.Is.(float64); ok {
		return &wait{due: max(int64(at), now.Unix())}, nil
	}
	zone, err := time.LoadLocation(turn.state.Definition.Trigger.Zone)
	if err != nil || turn.state.Definition.Trigger.Zone == "" {
		if zone, err = turn.web.zoneOfCaller(context.Background(), turn.me); err != nil {
			return nil, err
		}
	}
	for _, shape := range []string{"2006-01-02T15:04", time.DateOnly} {
		if at, err := time.ParseInLocation(shape, until.Words(), zone); err == nil {
			return &wait{due: max(at.Unix(), now.Unix())}, nil
		}
	}
	return nil, slackapi.Refuse("invalid_time")
}

// channelOf is the conversation a step names, as who published the workflow
// may write in it: one they are in, or a public one.
func (turn *turn) channelOf(ctx context.Context, id string) (store.Channel, error) {
	channel, err := turn.me.data.ConversationByID(ctx, turn.me.user.PK, turn.me.workspace, id)
	if err != nil {
		return channel, found(err, "channel_not_found")
	}
	if channel.Archived {
		return channel, slackapi.Refuse("is_archived")
	}
	if !channel.IsMember && channel.Kind != "public" {
		return channel, slackapi.Refuse("channel_not_found")
	}
	return channel, nil
}

// messageValue is a message as a value: where it is, its words and the way
// to it.
func (turn *turn) messageValue(channel store.Channel, ts int64, thread int64, text string) map[string]any {
	is := map[string]any{"channel": channel.ID, "ts": store.TS(ts), "text": text}
	address := Prefix + "archives/" + channel.ID + "/p" + strings.Replace(store.TS(ts), ".", "", 1)
	if thread != 0 {
		address += "?thread_ts=" + store.TS(thread)
	}
	if turn.state.Origin != "" {
		is["address"] = turn.state.Origin + address
	}
	return is
}

// message is the message a step's input names.
func (turn *turn) message(ctx context.Context, step workflowdoc.Step, name string) (store.Channel, store.Stored, error) {
	is, _ := turn.value(step, name).Is.(map[string]any)
	channelID, _ := is["channel"].(string)
	at, _ := is["ts"].(string)
	ts, ok := store.ParseTS(at)
	if !ok {
		return store.Channel{}, store.Stored{}, slackapi.Refuse("message_not_found")
	}
	channel, err := turn.channelOf(ctx, channelID)
	if err != nil {
		return channel, store.Stored{}, err
	}
	message, err := turn.me.data.Message(ctx, channel.PK, ts)
	if err == nil && message.Deleted {
		err = store.ErrNotFound
	}
	return channel, message, found(err, "message_not_found")
}
