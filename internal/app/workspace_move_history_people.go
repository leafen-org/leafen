package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Who a moved workspace's history names here (workspace_move_history.go): a
// person paired the account here, one not paired the stand-in the content
// names, `leafen-user:<their ID>`, whose name the workspace keeps for its
// versions to show.

// workspaceMoveHistoryPeople is who each person the history names is here.
type workspaceMoveHistoryPeople map[string]string

func workspaceMoveHistoryPeopleOf(people []workspaceImportPerson) workspaceMoveHistoryPeople {
	named := workspaceMoveHistoryPeople{}
	for _, person := range people {
		// One the workspace kept by name keeps the ID the history names.
		if person.SourceID == "" || person.TargetID == "" && workspaceImportKeptPerson(person.SourceID) {
			continue
		}
		if person.TargetID != "" {
			named[person.SourceID] = person.TargetID
		} else {
			named[person.SourceID] = workspaceImportStandInID(person.SourceID)
		}
	}
	return named
}

// person is who a value names here, by their ID or as a view's group key
// names them (workspace_import_archive_people_within.go).
func (people workspaceMoveHistoryPeople) person(value string) (string, bool) {
	if prefix, id, key := workspaceGroupKeyNamed(value); key {
		next, ok := people[id]
		return prefix + next, ok && next != id
	}
	next, ok := people[value]
	return next, ok && next != value
}

// within is person, and for a formula — a text with an ID among its words —
// that text with the people it names made the ones here.
func (people workspaceMoveHistoryPeople) within(value string) (string, bool) {
	if len(value) <= workspaceMoveAccountIDLength {
		return people.person(value)
	}
	if next, ok := people.person(value); ok {
		return next, true
	}
	// here answers no error, so neither does it.
	next, named, _ := peopleNamedWithin(value, func(id string) (string, bool, error) {
		next, ok := people.person(id)
		return next, ok, nil
	})
	return next, named
}

func (people workspaceMoveHistoryPeople) id(value string) string {
	if next, ok := people.person(value); ok {
		return next
	}
	return value
}

// names reports whether raw may hold a person to rename: none is named
// verbatim in it, as JSON and Ygo both write strings.
func (people workspaceMoveHistoryPeople) names(raw []byte) bool {
	if len(people) > 64 {
		return true
	}
	for source := range people {
		if bytes.Contains(raw, []byte(source)) {
			return true
		}
	}
	return false
}

// namesIn is names of a kept column, read as it is unpacked, a window at a
// time: none of it is held.
func (people workspaceMoveHistoryPeople) namesIn(stored []byte) (bool, error) {
	if len(people) > 64 {
		return true, nil
	}
	content, done := pageHistoryContent(stored)
	defer done()
	longest := 0
	for source := range people {
		longest = max(longest, len(source))
	}
	window := make([]byte, workspaceMoveHistoryWindow+longest)
	kept := 0
	for {
		read, err := io.ReadFull(content, window[kept:])
		if people.names(window[:kept+read]) {
			return true, nil
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// A name across the window's end is found in the next.
		kept = min(longest, kept+read)
		copy(window, window[workspaceMoveHistoryWindow+longest-kept:])
	}
}

// workspaceMoveHistoryWindow is how much of a column is looked through at a
// time.
const workspaceMoveHistoryWindow = 256 << 10

// json renames the people in a JSON value: its strings and its keys, read
// as they come (renameJSON), the rest as it was.
func (people workspaceMoveHistoryPeople) json(raw []byte) ([]byte, error) {
	if len(raw) == 0 || !people.names(raw) {
		return raw, nil
	}
	var out bytes.Buffer
	out.Grow(len(raw) + len(raw)/16)
	changed, err := people.renameJSON(&out, bytes.NewReader(raw))
	if err != nil || !changed {
		return raw, err
	}
	return out.Bytes(), nil
}

// ygo renames the people in a Ygo update or state.
func (people workspaceMoveHistoryPeople) ygo(update []byte) ([]byte, error) {
	if len(update) == 0 || !people.names(update) {
		return update, nil
	}
	return crdt.RewriteUpdateV1(update, people.within)
}

// storedJSON renames the people in a kept JSON column, unpacked, renamed
// and packed again as it is read: what it holds is the column as it was
// kept and as it is kept now, never the JSON. (Decoded whole, a column of
// 66 MB held several times that.)
func (people workspaceMoveHistoryPeople) storedJSON(value []byte) ([]byte, error) {
	if named, err := people.namesIn(value); err != nil || !named {
		return value, err
	}
	content, done := pageHistoryContent(value)
	defer done()
	packer := newPageHistoryPacker(len(value))
	changed, err := people.renameJSON(packer, content)
	if err != nil || !changed {
		return value, err
	}
	return packer.packed()
}

// storedYgo renames the people in a kept Ygo state or update: unpacked,
// which its reader reads whole, then rewritten a struct at a time into the
// column packed again (crdt.RewriteUpdateV1To).
func (people workspaceMoveHistoryPeople) storedYgo(value []byte) ([]byte, error) {
	if named, err := people.namesIn(value); err != nil || !named {
		return value, err
	}
	raw, err := unpackPageHistory(value)
	if err != nil {
		return nil, err
	}
	packer := newPageHistoryPacker(len(value))
	if err := crdt.RewriteUpdateV1To(packer, raw, people.within); err != nil {
		return nil, err
	}
	return packer.packed()
}

// event renames the people in an event's payload, read as its kind keeps it
// (applyPageHistoryEvent): a change of blocks or text as an update, any
// other kind as JSON — a page's or database page's state with its values, the
// version a restore went back to, a note. The kind alone says which: a page's
// state holds nothing that tells it from an update without an envelope.
func (people workspaceMoveHistoryPeople) event(kind string, payload []byte) ([]byte, error) {
	switch kind {
	case pageHistoryEventGraph, pageHistoryEventCollaboration:
		return people.changeEvent(payload)
	case pageHistoryEventPage, pageHistoryEventMetadata, pageHistoryEventRestore, pageHistoryEventRewrite, pageHistoryEventAgentNote:
		return people.storedJSON(payload)
	}
	return nil, errWorkspaceMoveEventKind
}

var errWorkspaceMoveEventKind = errors.New("Leafen knows no such kind of event")

// changeEvent renames the people in a change's payload: its envelope's JSON
// and its update, or an update alone from before envelopes. The envelope keeps
// the update in base64, where no name reads verbatim, so it is always read.
func (people workspaceMoveHistoryPeople) changeEvent(payload []byte) ([]byte, error) {
	raw, err := unpackPageHistory(payload)
	if err != nil {
		return nil, err
	}
	envelope := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&envelope) != nil || envelope["format"] == nil {
		return people.storedYgo(payload)
	}
	update := []byte{}
	if encoded, ok := envelope["update"].(string); ok {
		if err := json.Unmarshal([]byte(`"`+encoded+`"`), &update); err != nil {
			return nil, err
		}
	}
	if !people.names(raw) && !people.names(update) {
		return payload, nil
	}
	delete(envelope, "update")
	if _, err := people.walk(envelope); err != nil {
		return nil, err
	}
	renamed, err := people.ygo(update)
	if err != nil {
		return nil, err
	}
	envelope["update"] = renamed
	encoded, err := people.encode(envelope)
	if err != nil {
		return nil, err
	}
	return packPageHistory(encoded), nil
}

// workspaceMoveKeptSpans are the keys whose string is JSON itself: the
// formatting of a page's title and of a database's name and description, kept
// as text so that a page's states compare. Their mentions name people as a
// block's do.
var workspaceMoveKeptSpans = map[string]bool{"titleSpans": true, "descriptionSpans": true}

// keptSpans renames the people in JSON kept as a string; one that doesn't
// read as JSON stays as it is, as the version it is of reads it (as no
// formatting).
func (people workspaceMoveHistoryPeople) keptSpans(kept string) (string, error) {
	if !json.Valid([]byte(kept)) {
		return kept, nil
	}
	renamed, err := people.json([]byte(kept))
	return string(renamed), err
}

// walk renames the people in a JSON value read whole: a change's envelope,
// its update set aside.
func (people workspaceMoveHistoryPeople) walk(value any) (any, error) {
	switch typed := value.(type) {
	case string:
		return people.id(typed), nil
	case []any:
		for index, item := range typed {
			next, err := people.walk(item)
			if err != nil {
				return nil, err
			}
			typed[index] = next
		}
	case map[string]any:
		renamed := map[string]any{}
		for key, item := range typed {
			var next any
			var err error
			if kept, ok := item.(string); ok && workspaceMoveKeptSpans[key] {
				next, err = people.keptSpans(kept)
			} else if ok && workspaceFormulaFields[key] {
				next, _ = people.within(kept)
			} else {
				next, err = people.walk(item)
			}
			if err != nil {
				return nil, err
			}
			if person, ok := people.person(key); ok {
				delete(typed, key)
				renamed[person] = next
				continue
			}
			typed[key] = next
		}
		for key, item := range renamed {
			typed[key] = item
		}
	}
	return value, nil
}

func (people workspaceMoveHistoryPeople) encode(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// keepWorkspaceMovedPeople keeps the names of a moved workspace's people
// who weren't paired, by the stand-in IDs its content and history give them;
// a Notion person it kept by name as its migration did
// (workspace_move_kept_people.go).
func keepWorkspaceMovedPeople(app core.App, workspaceID string, people []workspaceImportPerson) error {
	for _, person := range people {
		if person.SourceID == "" || person.TargetID != "" {
			continue
		}
		if strings.HasPrefix(person.SourceID, importedPeopleSourcePrefix) {
			if strings.TrimSpace(person.Name) == "" {
				continue
			}
			if err := keepWorkspaceMovedNotionPerson(app, workspaceID, person); err != nil {
				return err
			}
			continue
		}
		if _, err := app.DB().NewQuery(`INSERT OR REPLACE INTO {{leafen_workspace_moved_people}}
			([[workspace_id]], [[person_id]], [[name]], [[email]]) VALUES ({:workspace}, {:person}, {:name}, {:email})`).Bind(dbx.Params{
			"workspace": workspaceID, "person": workspaceImportStandInID(person.SourceID),
			"name": strings.TrimSpace(person.Name), "email": strings.ToLower(strings.TrimSpace(person.Email)),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// lookupWorkspaceMovedPeople names the stand-ins among ids by the names and
// emails the workspace's move kept, as a mention of them and their person
// values carry them: an agent reading one in a page asks notion-get-users by
// that ID, and the imported people scan lists them so.
func lookupWorkspaceMovedPeople(app core.App, workspaceID string, ids []string) ([]keptImportedPerson, error) {
	people := []keptImportedPerson{}
	wanted := []string{}
	for _, id := range ids {
		if strings.HasPrefix(id, workspaceImportPersonPrefix) {
			wanted = append(wanted, id)
		}
	}
	if len(wanted) == 0 || !tableKnown(app, "leafen_workspace_moved_people") {
		return people, nil
	}
	encoded, err := json.Marshal(wanted)
	if err != nil {
		return nil, err
	}
	if err := app.DB().NewQuery(`
		SELECT [[person_id]] AS [[source_id]], [[name]] AS [[display_name]], [[email]], '' AS [[kind]]
		FROM {{leafen_workspace_moved_people}}
		WHERE [[workspace_id]] = {:workspace} AND [[name]] != '' AND [[person_id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[person_id]]
	`).Bind(dbx.Params{"workspace": workspaceID, "ids": string(encoded)}).All(&people); err != nil {
		return nil, err
	}
	return people, nil
}
