package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a waiting step is for (person_steps.go). A newer step takes the place
// of one asked for the same thing; one asked for something else waits beside
// it. Most operations set one thing, which their path names. These make one
// more each time, or save several parts of one record, so a step's thing is
// read from what its agent sent: without that, an agent asking for two
// accounts, or two services, one after another left its person the second
// alone, and nobody was told the first had gone.

// thingsOf is what the step makes or sets, nil where its path alone names it.
func (operation personStepOperation) thingsOf(step storedPersonStep) []string {
	if operation.things == nil {
		return nil
	}
	body, err := personStepBody(step)
	if err != nil {
		return nil
	}
	return operation.things(body, step.fields())
}

// sameThing says two steps of one operation and path share a thing they make
// or set.
func (operation personStepOperation) sameThing(before, step storedPersonStep) bool {
	if operation.things == nil {
		return true
	}
	things := operation.thingsOf(step)
	return slices.ContainsFunc(operation.thingsOf(before), func(thing string) bool { return slices.Contains(things, thing) })
}

// personStepReplacedNext tells the agent which steps the new one took the
// place of, "" for none.
func personStepReplacedNext(replaced []storedPersonStep) string {
	if len(replaced) == 0 {
		return ""
	}
	ids := make([]string, len(replaced))
	for index, before := range replaced {
		ids[index] = before.ID
	}
	return " It took the place of the step asked for the same thing before it, now canceled: " + strings.Join(ids, ", ") + "."
}

// An account is its address's: one server has one account for each.
func accountStepThings(body map[string]any, _ []string) []string {
	given := personStepString(body, "email")
	if email, ok := normalizeEmailIdentity(given); ok {
		given = email
	}
	return []string{given}
}

// A service is its address's: a person connects each once (AddMCPService).
func serviceStepThings(body map[string]any, _ []string) []string {
	given := personStepString(body, "url")
	if address, err := normalizeMCPServiceURL(given); err == nil {
		given = address
	}
	return []string{given}
}

// The server's settings are saved a part at a time: mail, the sign-in
// providers and the map each ask their own secrets.
func settingsStepThings(_ map[string]any, fields []string) []string {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, settingsStepSection([]string{field}))
	}
	slices.Sort(parts)
	return slices.Compact(parts)
}

// followPersonSteps has the steps still waiting on the record this one just
// saved go on from what it is now: each was made on the record's revision
// before (its agent asked for several parts, one after another), and would be
// refused as one changed elsewhere, though only the person's own press on the
// step beside it changed it. A step made on another revision stays as it is.
func followPersonSteps(app core.App, step storedPersonStep, operation personStepOperation, body map[string]any, answer []byte) error {
	before, made := body["revision"].(float64)
	saved := struct {
		Revision float64 `json:"revision"`
	}{}
	if operation.things == nil || !made || json.Unmarshal(answer, &saved) != nil || saved.Revision <= before {
		return nil
	}
	return app.RunInTransaction(func(tx core.App) error {
		waiting := []storedPersonStep{}
		if err := tx.DB().NewQuery(`SELECT ` + personStepColumns + ` FROM {{leafen_person_steps}}
			WHERE [[owner_id]] = {:owner} AND [[operation]] = {:operation} AND [[path]] = {:path} AND [[state]] = 'waiting' AND [[id]] <> {:id}`).
			Bind(dbx.Params{"owner": step.OwnerID, "operation": step.Operation, "path": step.Path, "id": step.ID}).All(&waiting); err != nil {
			return err
		}
		for _, other := range waiting {
			asked, err := personStepBody(other)
			if err != nil || asked["revision"] != before {
				continue
			}
			asked["revision"] = saved.Revision
			encoded, err := json.Marshal(asked)
			if err != nil {
				return err
			}
			if _, err := tx.DB().NewQuery(`UPDATE {{leafen_person_steps}} SET [[body]] = {:body} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": other.ID, "body": string(encoded)}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}
