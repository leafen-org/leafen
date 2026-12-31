package app

import (
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an agent that read what came from outside writes sets automations off
// a moment later, in a job of their own. The job keeps whose change it was
// and the places outside its person said yes to (automationSetOffBy), so the
// run sends to no other: to one the row named only since, or one nobody was
// asked about, as a job had written the row. A step that would is kept from
// going, its delivery left as one that didn't go out and why, and the
// automation's other steps, and its other runs, go on. A run that would write
// where people elsewhere read, with nobody asked, goes no further: what its
// later steps read is what that write leaves.

// automationSetOffBy is the agent whose change set a run off, by its
// connection, and the names of the places the change was asked about.
type automationSetOffBy struct {
	Agent string   `json:"agent"`
	Asked []string `json:"asked,omitempty"`
}

// databaseAutomationUnasked is why a step of an automation didn't go out:
// what an agent wrote after it read what came from outside set it off, and
// its person hadn't said yes to where it goes.
const databaseAutomationUnasked = "agent_unasked"

// errDatabaseAutomationUnasked is a run that stopped at a turn for it.
var errDatabaseAutomationUnasked = errors.New(databaseAutomationUnasked)

// writesAfterOutside is the agent what app's call or job writes answers to,
// "" where that read nothing from outside within a day of its call.
func writesAfterOutside(app core.App) (string, error) {
	connection := pageHistoryConnectionOf(app)
	switch {
	case connection.agent == "" || connection.job && connection.settled && !connection.after:
		return "", nil
	case connection.job && connection.after:
		return connection.agent, nil
	}
	if _, holds, err := outsideReadOf(app, connection.agent); err != nil || !holds {
		return "", err
	}
	return connection.agent, nil
}

// holdAutomationsSetOff asks about what a change's events set off, before the
// change is kept, and has the jobs that run it know who made it. A job has no
// one to ask: it was asked about as its call came in, and the run looks again.
func holdAutomationsSetOff(app core.App, actorID string, facts databaseAutomationMutationFacts) error {
	agent, err := writesAfterOutside(app)
	if err != nil || agent == "" {
		return err
	}
	by := automationSetOffBy{Agent: agent}
	if !pageHistoryConnectionOf(app).job {
		goings, err := eventsSetOffOutside(app, actorID, facts)
		if err != nil {
			return err
		}
		if err := goesOutside(app, goings...); err != nil {
			return err
		}
		for _, going := range goings {
			by.Asked = append(by.Asked, going.name(""))
		}
	}
	encoded, err := json.Marshal(by)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_jobs}} SET [[payload_json]] = json_set([[payload_json]], '$.setOffBy', json({:by}))
		WHERE [[id]] IN ({:job}, {:added})`).Bind(dbx.Params{"by": string(encoded), "job": facts.JobID, "added": facts.AddedJobID}).Execute()
	return err
}

// setOffByAgents are the agents a run is for that read what came from
// outside before they made their part of the change; none where the rest of
// it, a person's, sets the automation off by itself.
func (candidate databaseAutomationEvaluationCandidate) setOffByAgents(trigger databaseAutomationTrigger) []automationSetOffBy {
	agents, others := []automationSetOffBy{}, []databaseAutomationWaitingEvent{}
	for _, event := range candidate.Events {
		by := automationSetOffBy{}
		if event.SetOffBy == "" {
			others = append(others, event)
		} else if json.Unmarshal([]byte(event.SetOffBy), &by) == nil {
			agents = append(agents, by)
		}
	}
	if len(agents) == 0 || len(others) == 0 {
		return agents
	}
	alone := candidate
	alone.Folded = nil
	alone.takeIn(others)
	if databaseAutomationTriggerMatches(trigger, alone.EventType, alone.ChangedPropertyIDs, alone.Values) {
		return nil
	}
	return agents
}

// stepsAsked are a run's steps without what no one was asked about: an
// app's action is left out, a notification goes to those who work here
// alone, and the steps that send elsewhere are named in kept, to be left as
// ones that didn't go out.
func (candidate databaseAutomationEvaluationCandidate) stepsAsked(
	app core.App, actions []interactiveAutomationAction,
) (asked []interactiveAutomationAction, kept map[string]bool, err error) {
	if len(candidate.SetOffBy) == 0 {
		return actions, nil, nil
	}
	kept = map[string]bool{}
	for _, action := range actions {
		goings, err := automationGoesTo(app, candidate.WorkspaceID, []interactiveAutomationAction{action})
		if err != nil {
			return nil, nil, err
		}
		for _, going := range goings {
			if yes, err := candidate.askedOf(app, going); err != nil {
				return nil, nil, err
			} else if yes {
				continue
			}
			kept[action.ID] = true
			action.RecipientIDs = slices.DeleteFunc(slices.Clone(action.RecipientIDs), func(id string) bool { return slices.Contains(going.Places, id) })
		}
		if kept[action.ID] {
			app.Logger().Warn("leafen: a step of an automation didn't go out: an agent that read what came from outside set it off, and its person wasn't asked where it goes",
				"automation", candidate.DefinitionID, "step", action.ID, "type", action.Type)
		}
		if action.Type == interactiveAutomationActionSendNotification {
			delete(kept, action.ID)
		} else if action.Type == interactiveAutomationActionRunAppAction && kept[action.ID] {
			continue
		}
		asked = append(asked, action)
	}
	return asked, kept, nil
}

// writesUnasked says whether a run would write in a database that people
// elsewhere read, or open a row to them, and no one was asked about them.
func (candidate databaseAutomationEvaluationCandidate) writesUnasked(app core.App) (bool, error) {
	document := interactiveAutomationDocument{}
	if len(candidate.SetOffBy) == 0 || json.Unmarshal([]byte(candidate.ActionJSON), &document) != nil {
		return false, nil
	}
	for _, action := range document.Actions {
		if !automationStepWrites(action) {
			continue
		}
		goings, err := automationGoesTo(app, candidate.WorkspaceID, []interactiveAutomationAction{action})
		if err != nil {
			return false, err
		}
		if unasked, err := candidate.unaskedOfAny(app, goings); err != nil || unasked {
			return unasked, err
		}
	}
	return false, nil
}

// opensUnasked says it of the rows a run is about to open to people elsewhere,
// whatever gave it their names.
func (candidate databaseAutomationEvaluationCandidate) opensUnasked(app core.App, plan interactiveAutomationPlan) (bool, error) {
	if len(candidate.SetOffBy) == 0 {
		return false, nil
	}
	goings, err := planOpensTo(app, candidate.WorkspaceID, plan)
	if err != nil {
		return false, err
	}
	return candidate.unaskedOfAny(app, goings)
}

func (candidate databaseAutomationEvaluationCandidate) unaskedOfAny(app core.App, goings []outsideGoing) (bool, error) {
	for _, going := range goings {
		if yes, err := candidate.askedOf(app, going); err != nil {
			return false, err
		} else if !yes {
			app.Logger().Warn("leafen: an automation didn't run: an agent that read what came from outside set it off, and its person wasn't asked who reads where it writes",
				"automation", candidate.DefinitionID)
			return true, nil
		}
	}
	return false, nil
}

// askedOf says whether every agent behind a run had its person's yes to a
// place: as its change was made, or since, for a day.
func (candidate databaseAutomationEvaluationCandidate) askedOf(app core.App, going outsideGoing) (bool, error) {
	for _, by := range candidate.SetOffBy {
		if slices.Contains(by.Asked, going.name("")) {
			continue
		}
		reach, err := connectionReachName(app, by.Agent)
		if err != nil {
			return false, err
		}
		if yes, err := goingAllowed(app, by.Agent, reach, going); err != nil || !yes {
			return false, err
		}
	}
	return true, nil
}
