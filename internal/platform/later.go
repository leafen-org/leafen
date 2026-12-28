package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// What an app does later (the manifest's jobs, leafen_later): one of its
// actions, at a time a run of it says or at once, behind what people wait
// for. What waits is in the app's own file, in a table its SQL doesn't reach
// (appdata_hidden.go), so it is kept or undone with the batch it is said in.

const (
	maxJobs = 50
	// ownLater starts the ids of what the moments run (jobPart.On), which no
	// app gives: leafen:upgraded, leafen:restored, leafen:person_left:<person>.
	ownLater = "leafen:"
	// maxLaterID bounds the name an app gives what it does later, and maxLaterInput its input.
	maxLaterID    = 200
	maxLaterInput = 8 << 10
	// laterMost is how far ahead it may be.
	laterMost = 366 * 24 * time.Hour
	// maxLater is how many wait in an app, and maxLaterBytes how large their inputs are together.
	maxLater      = 100_000
	maxLaterBytes = 100 << 20
	// laterTries is how often one is tried before it is let go.
	laterTries = 5
	// laterRunLimit is how long one try takes at most, whatever the manifest's
	// timeoutSeconds: an app may have as many wait as it likes, and on a server
	// that plans for under 6 GB of memory all that runs behind has one place
	// (later_line.go), so another app's reminder is as late as one of them is long.
	laterRunLimit = 10 * time.Second
)

// What runs a job by itself, beside a run that asks for it (jobPart.On).
const (
	onUpgraded   = "upgraded"
	onPersonLeft = "person_left"
	onRestored   = "restored"
)

// jobPart is an action the app runs later.
type jobPart struct {
	Action string `json:"action"`
	// Name says what it is, by language, for the administrator.
	Name map[string]string `json:"name"`
	// On are the moments it runs at with no run asking for it: once a new
	// version is installed, as someone's account is deleted, and once the
	// app's data came back from a backup.
	On []string `json:"on,omitempty"`
}

func (manifest Manifest) checkJobs() error {
	if len(manifest.Jobs) > maxJobs {
		return fmt.Errorf("jobs may name at most %d", maxJobs)
	}
	for index, each := range manifest.Jobs {
		if !slices.Contains(manifest.Actions, each.Action) || slices.ContainsFunc(manifest.Jobs[:index], func(other jobPart) bool { return other.Action == each.Action }) {
			return fmt.Errorf("jobs %q must be one of the actions, given once", each.Action)
		}
		if err := checkNames("jobs "+each.Action, each.Name); err != nil {
			return err
		}
		for at, moment := range each.On {
			if !slices.Contains([]string{onUpgraded, onPersonLeft, onRestored}, moment) || slices.Contains(each.On[:at], moment) {
				return fmt.Errorf(`jobs %s on %q must be "upgraded", "person_left" or "restored", given once`, each.Action, moment)
			}
		}
	}
	return nil
}

// job is an action among those the app runs later, false for one it doesn't.
func (manifest Manifest) job(action string) (jobPart, bool) {
	at := slices.IndexFunc(manifest.Jobs, func(each jobPart) bool { return each.Action == action })
	if at < 0 {
		return jobPart{}, false
	}
	return manifest.Jobs[at], true
}

// laterAsked is what a worker sends leafen_later, or as a statement of a
// leafen_sql batch with "kind": "later". The same ID again takes the place of
// what waits under it, and Drop takes it away.
type laterAsked struct {
	Action string `json:"action,omitempty"`
	ID     string `json:"id,omitempty"`
	// At is when, in RFC 3339 with its zone; none is at once, as is a time gone by.
	At    string          `json:"at,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
	// Person runs it as the person the asking run is for, by what they let the app do then.
	Person bool `json:"person,omitempty"`
	Drop   bool `json:"drop,omitempty"`
}

// laterSet is leafen_later's answer: what waits, and when it is due, in RFC
// 3339 in UTC. One dropped answers {}.
type laterSet struct {
	ID  string `json:"id,omitempty"`
	Due string `json:"due,omitempty"`
}

// read holds what a worker asks to the rules, and says when it is due.
// Whether the run asking may is another matter (who_runs.go).
func (asked laterAsked) read(manifest Manifest, now time.Time) (due time.Time, err error) {
	if strings.TrimSpace(asked.ID) == "" || len(asked.ID) > maxLaterID || strings.HasPrefix(asked.ID, ownLater) {
		return due, saysNo(reasonRequest, "what is done later has an id of 1–%d bytes that doesn't start with %s, by which it is asked again or dropped", maxLaterID, ownLater)
	}
	if asked.Drop {
		if asked.Action != "" || asked.At != "" || len(asked.Input) > 0 || asked.Person {
			return due, saysNo(reasonRequest, `dropping what waits takes {"id", "drop": true} alone`)
		}
		return due, nil
	}
	if _, named := manifest.job(asked.Action); !named {
		return due, saysNo(reasonNotDeclared, "the manifest's jobs doesn't name the action %q", asked.Action)
	}
	if len(asked.Input) > maxLaterInput {
		return due, saysNo(reasonSize, "its input is at most %d KB: keep what is larger in the app's data", maxLaterInput>>10)
	}
	due = now
	if asked.At != "" {
		at, err := time.Parse(time.RFC3339, asked.At)
		if err != nil {
			return due, saysNo(reasonRequest, "at must be a time with its zone, such as 2026-12-24T09:00:00+09:00")
		}
		if at.After(now.Add(laterMost)) {
			return due, saysNo(reasonRequest, "at is at most a year ahead")
		}
		if at.After(now) {
			due = at
		}
	}
	return due.UTC(), nil
}

// readLater reads a call of leafen_later.
func readLater(payload []byte, manifest Manifest, now time.Time) (laterAsked, time.Time, error) {
	asked := laterAsked{}
	if json.Unmarshal(payload, &asked) != nil {
		return asked, time.Time{}, saysNo(reasonRequest, `leafen_later takes {"action", "id", "at", "input", "person"}, or {"id", "drop": true}`)
	}
	due, err := asked.read(manifest, now)
	return asked, due, err
}

// toldJob is what an action run later is told beside its input: which it is,
// which try this is, from 1, when it was due, the moment that ran it where no
// run asked for it, and how much time is left in milliseconds.
type toldJob struct {
	ID     string `json:"id"`
	Try    int    `json:"try"`
	Due    string `json:"due"`
	On     string `json:"on,omitempty"`
	LeftMS int64  `json:"leftMs"`
}

// What came back from a backup, as an action run on onRestored is told
// (toldRestored.What): the app's own data, the drive its files are in, or the server whole.
const (
	restoredApp    = "app"
	restoredDrive  = "drive"
	restoredServer = "server"
)

// toldRestored is what an action run on onRestored is told beside its job:
// what came back, and the moment the backup is of, in RFC 3339.
type toldRestored struct {
	What string `json:"what"`
	From string `json:"from"`
}

// errNoJob is a job whose app's version names no such action any more.
var errNoJob = errors.New("the app's version runs no such action later")
