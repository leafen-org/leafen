package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// The organization's huddles, workflows and agents, as its analytics show
// them (analytics_org.go).

// togetherLeast is how long someone is in a huddle to count as in it.
const togetherLeast = 5

// together are who was in a huddle long enough to count: how many, and the
// people of this organization among them.
type together struct {
	count  int
	people []int64
}

func togetherIn(one store.HeldHuddle) together {
	stayed, guests := map[int64]int64{}, map[string]int64{}
	for _, stay := range one.Stays {
		if stay.User != 0 {
			stayed[stay.User] += stay.Lasting
		} else {
			guests[stay.Guest] += stay.Lasting
		}
	}
	found := together{}
	for user, seconds := range stayed {
		if seconds >= togetherLeast {
			found.people = append(found.people, user)
		}
	}
	found.count = len(found.people)
	for _, seconds := range guests {
		if seconds >= togetherLeast {
			found.count++
		}
	}
	// One alone in it is no huddle yet.
	if found.count < 2 {
		found.people = nil
	}
	return found
}

// weeklyAverage is how many different people there were in a week, on
// average, over the whole weeks that end with the last day — or over all the
// days, where they are no week.
func weeklyAverage(days map[int64][]int64, from, to int64) int {
	weeks, sum := max(1, (to-from+1)/7), 0
	for week := range weeks {
		last, seen := to-week*7, map[int64]bool{}
		for day := max(from, last-6); day <= last; day++ {
			for _, user := range days[day] {
				seen[user] = true
			}
		}
		sum += len(seen)
	}
	return int((float64(sum) / float64(weeks)) + 0.5)
}

// The huddles' sizes and lengths, each group by the most it holds (people,
// seconds), the last without end.
var (
	huddleSizes   = []int64{2, 5, 10, 25}
	huddleLengths = []int64{60 - 1, 15*60 - 1, 30*60 - 1, 60*60 - 1}
)

func groupOf(value int64, most []int64) int {
	if at := slices.IndexFunc(most, func(end int64) bool { return value <= end }); at >= 0 {
		return at
	}
	return len(most)
}

func (w *web) orgHuddles(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAnalyst(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 28)
	if err != nil {
		return nil, err
	}
	held, err := me.data.HuddlesHeld(ctx, me.workspace.Org, store.DayTime(from).Unix(), store.DayTime(to+1).Unix())
	if err != nil {
		return nil, err
	}
	sizes, lengths := make([]int, len(huddleSizes)+1), make([]int, len(huddleLengths)+1)
	total, everyone, byDay := 0, map[int64]bool{}, map[int64][]int64{}
	for _, one := range held {
		who := togetherIn(one)
		if who.count < 2 {
			continue
		}
		total++
		sizes[groupOf(int64(who.count), huddleSizes)]++
		lengths[groupOf(one.Lasting, huddleLengths)]++
		day := store.Day(time.Unix(one.Started, 0))
		for _, user := range who.people {
			everyone[user] = true
			if !slices.Contains(byDay[day], user) {
				byDay[day] = append(byDay[day], user)
			}
		}
	}
	days := []map[string]any{}
	for day := from; day <= to; day++ {
		days = append(days, map[string]any{"date": dayText(day), "people": len(byDay[day])})
	}
	answer := ofPeriod(from, to, "days", days)
	answer["total"], answer["people"], answer["weekly_people"] = total, len(everyone), weeklyAverage(byDay, from, to)
	answer["sizes"], answer["lengths"] = sizes, lengths
	return answer, nil
}

// orgWorkflows is a line for each of the organization's workflows and its
// runs over the days. A run stays in its workflow's log for a while after it
// ends (runLife), so the days before that aren't there.
func (w *web) orgWorkflows(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAnalyst(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 28)
	if err != nil {
		return nil, err
	}
	workspaces, _, err := orgPlaces(ctx, me)
	if err != nil {
		return nil, err
	}
	list, err := me.data.OrgWorkflows(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	used, err := me.data.WorkflowsUse(ctx, me.workspace.Org, store.DayTime(from).Unix(), store.DayTime(to+1).Unix())
	if err != nil {
		return nil, err
	}
	managers, err := me.data.WorkflowManagers(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	people, err := me.data.OrgPeople(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, one := range list {
		if !slices.ContainsFunc(workspaces, func(place store.Workspace) bool { return place.ID == one.Workspace }) {
			continue
		}
		said, kept := workflowdoc.Definition{}, one.Published
		if kept == "" {
			kept = one.Draft
		}
		// One whose keeping can't be read has its line all the same, without
		// what starts it.
		_ = json.Unmarshal([]byte(kept), &said)
		names := []string{}
		for _, pk := range managers[one.ID] {
			if person := people[pk]; person != nil {
				names = append(names, store.Person{RealName: person.RealName, DisplayName: person.DisplayName}.Name())
			}
		}
		status := "unpublished"
		if one.Deleted {
			status = "deleted"
		} else if one.Published != "" {
			status = "published"
		}
		use := used[one.ID]
		row := map[string]any{"workflow_id": one.ID, "name": one.Title, "description": one.About, "workspaces": []string{one.Workspace}, "managers": names,
			"created": one.CreatedAt, "updated": one.UpdatedAt, "published": one.PublishedAt, "last_run": use.LastRun,
			"status": status, "steps": len(said.Steps), "trigger": said.Trigger.Type,
			"runs": use.Runs, "people": use.People}
		rows = append(rows, row)
	}
	answer := ofPeriod(from, to, "workflows", rows)
	answer["workspaces"], answer["runs_kept_days"] = placeNames(workspaces), int(runLife/(24*time.Hour))
	return answer, nil
}

// orgAgents are the agents — apps people talk with — installed in the
// organization: the messages each wrote, by the kind of conversation, and how
// many people wrote to one in a direct message.
func (w *web) orgAgents(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.orgAnalyst(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := w.period(call, 28)
	if err != nil {
		return nil, err
	}
	workspaces, _, err := orgPlaces(ctx, me)
	if err != nil {
		return nil, err
	}
	installed, err := me.data.Installations(ctx, me.workspace.Org, "")
	if err != nil {
		return nil, err
	}
	start, end := store.DayTime(from).UnixMicro(), store.DayTime(to+1).UnixMicro()
	kinds := map[string]string{"public": "public", "private": "private", "im": "dm", "mpim": "dm"}
	days := []map[string]any{}
	for day := from; day <= to; day++ {
		days = append(days, map[string]any{"date": dayText(day), "public": 0, "private": 0, "dm": 0})
	}
	rows, byApp, wrote := []map[string]any{}, map[string]map[string]any{}, map[int64][]int64{}
	for _, one := range installed {
		app, err := me.data.AppByID(ctx, one.App)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		// An app whose manifest can't be read says of itself no agent's view.
		manifest := appdoc.Manifest{}
		_ = json.Unmarshal([]byte(app.Manifest), &manifest)
		if app.Deleted || one.BotUser == 0 || manifest.Features.Agent == nil && manifest.Features.Assistant == nil && manifest.Features.CodeChannels == nil {
			continue
		}
		row := byApp[app.ID]
		if row == nil {
			row = map[string]any{"app_id": app.ID, "name": app.Name, "workspaces": []string{}, "public": 0, "private": 0, "dm": 0, "messages": 0}
			byApp[app.ID], rows = row, append(rows, row)
		}
		row["workspaces"] = append(row["workspaces"].([]string), one.Places()...)
		said, err := me.data.BotWrote(ctx, one.BotUser, start, end)
		if err != nil {
			return nil, err
		}
		for _, some := range said {
			kind, day := kinds[some.Kind], days[some.Day-from]
			row[kind], row["messages"] = row[kind].(int)+some.Count, row["messages"].(int)+some.Count
			day[kind] = day[kind].(int) + some.Count
		}
		people, err := me.data.WroteToBot(ctx, one.BotUser, start, end)
		if err != nil {
			return nil, err
		}
		for user, on := range people {
			for _, day := range on {
				wrote[day] = append(wrote[day], user)
			}
		}
	}
	messages := 0
	for _, row := range rows {
		messages += row["messages"].(int)
	}
	answer := ofPeriod(from, to, "agents", rows)
	answer["days"], answer["installed"], answer["messages"] = days, len(rows), messages
	answer["weekly_people"], answer["workspaces"] = weeklyAverage(wrote, from, to), placeNames(workspaces)
	return answer, nil
}
