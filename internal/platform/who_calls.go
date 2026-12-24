package platform

// Who runs each of an app's actions, as its manifest says: what `leafen app
// build` prints for whoever makes the app, and a review of it reads. It is the
// manifest's word alone; what each may do once it runs is who_runs.go's.

// ActionCallers are those who may run one action.
type ActionCallers struct {
	Action string
	// Reads says it changes nothing (the manifest's reads).
	Reads bool
	// People is always so: whoever the app is given to may, whether or not a
	// button of its screen does.
	// Agents is "" for an action kept from them, "yes", or "asks first" for one
	// its person is asked about each time.
	Agents string
	// Guests is "" for an action no one without an account runs, "anyone with
	// the address", or "by the app's link".
	Guests string
	// Itself is what runs it with no one at its screen: its jobs, schedules,
	// webhooks, endpoints, events, rooms, long runs, and other apps.
	Itself []string
}

// Callers are who may run each of the actions, in the manifest's order.
func (manifest Manifest) Callers() []ActionCallers {
	table := []ActionCallers{}
	for _, action := range manifest.Actions {
		row := ActionCallers{Action: action, Reads: manifest.actionReads(action)}
		if given, is := manifest.agentAction(action); is {
			if row.Agents = "yes"; given.Asks != "" {
				row.Agents = "asks first"
			}
		}
		if given, is := manifest.guestAction(action); is {
			if row.Guests = "by the app's link"; given.ByAddress {
				row.Guests = "anyone with the address"
			}
		}
		add := func(is bool, said string) {
			if is {
				row.Itself = append(row.Itself, said)
			}
		}
		for _, each := range manifest.Schedules {
			add(each.Action == action, "schedule "+each.Key)
		}
		for _, each := range manifest.Jobs {
			add(each.Action == action, "later")
			for _, moment := range each.On {
				add(each.Action == action, "on "+moment)
			}
		}
		for _, each := range manifest.Webhooks {
			add(each.Action == action, "webhook "+each.Key)
		}
		for _, each := range manifest.Endpoints {
			said := "endpoint " + each.Key
			if each.Public {
				said += " (open to anyone where the administrator lets it)"
			}
			add(each.Action == action, said)
		}
		for _, each := range manifest.Events {
			add(each.Action == action, "event "+each.Key)
		}
		add(manifest.Realtime != nil && manifest.Realtime.Action == action, "messages in its rooms")
		add(manifest.LongRunning != nil && manifest.LongRunning.Action == action, "kept running")
		for _, each := range manifest.ForApps {
			add(each.Action == action, "other apps")
		}
		table = append(table, row)
	}
	return table
}
