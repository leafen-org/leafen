package app

import (
	"bytes"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// What is written of a place that names a thing kept shut. Whoever read it —
// a screen by its ID, an agent with where it goes beside, an app from before
// it that knows no such field — writes it back so, and the page keeps the ID,
// to the byte: what was put away is never lost by someone who didn't read it,
// nor taken from what they say of it.
//
//   - Named by its ID, or as it was read, it is its ID alone.
//   - Left out by a writer who gives nothing in its place, it is put back. One
//     who means to take it away says so: "held": null.
//   - Given an address, a file or a step of the writer's own, it is theirs:
//     nothing is asked of what someone here made.
//   - One of another workspace, or of a page its writer may not change, is
//     copied to be this page's own, shut (held_things_copy.go): who may only
//     read a page opens nothing on it by a copy.

// heldFrameFields are the fields of a block's content by which it shows
// something of its own, and heldFrameWords those that say what that is: a
// place that names a held thing has them as it was stored.
var (
	heldFrameFields = []string{"url", "source", "fileId", "props"}
	heldFrameWords  = []string{"name", "givenName", "title", "mimeType", "mime", "size"}
)

// heldFrameTypes are the blocks that show another site's screen, picture or file.
var heldFrameTypes = map[string]bool{
	graphBlockTypeEmbed: true, graphBlockTypeImage: true, graphBlockTypeVideo: true, graphBlockTypeAudio: true,
	graphBlockTypePDF: true, graphBlockTypeFile: true, graphBlockTypeLinkPreview: true,
}

// heldNamed is whether content as it was written may name a held thing.
func heldNamed(content json.RawMessage) bool {
	return bytes.Contains(content, heldMark) || bytes.Contains(content, []byte(heldAddressPath))
}

// heldStepReadFields are those a step has as someone reads it that isn't
// open to them, its settings aside.
var heldStepReadFields = map[string]bool{
	"id": true, "type": true, heldKey: true, settingClosedKey: true, settingClosedWithoutEditKey: true,
}

type heldWriting struct {
	app                             core.App
	writerID, workspaceID, homePage string
	things                          map[string]heldThing
	reader                          *heldReader
}

func newHeldWriting(app core.App, writerID, workspaceID, homePage string) *heldWriting {
	return &heldWriting{app: app, writerID: writerID, workspaceID: workspaceID, homePage: homePage, things: map[string]heldThing{}}
}

// keepHeldThings settles what the blocks and button properties of a change
// say of things kept shut, as the page keeps them.
func keepHeldThings(app core.App, writerID, workspaceID, pageID string, operations []graphOperation) ([]graphOperation, error) {
	writing, kept := newHeldWriting(app, writerID, workspaceID, pageID), []graphOperation(nil)
	blocks, properties := []string{}, []string{}
	named := false
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
			blocks = append(blocks, operation.Block.ID)
			named = named || heldNamed(operation.Block.Content) || heldNamed(operation.Block.BaseContent)
		case operation.Property != nil && operation.Property.Type == graphValueTypeButton:
			properties = append(properties, operation.Property.ID)
			named = named || bytes.Contains(operation.Property.Config, heldMark)
		}
	}
	if len(blocks)+len(properties) == 0 {
		return operations, nil
	}
	if !named {
		// Most workspaces brought nothing in, and nothing of theirs is looked up.
		if any, err := workspaceHoldsThings(app, workspaceID); err != nil || !any {
			return operations, err
		}
	}
	storedBlocks, err := storedNamingHeld(app, `SELECT [[id]], [[type]], [[content]] AS [[value]] FROM {{leafen_blocks}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND instr([[content]], '"held"') > 0`, blocks)
	if err != nil {
		return nil, err
	}
	storedProperties, err := storedNamingHeld(app, `SELECT [[id]], [[type]], [[config]] AS [[value]] FROM {{leafen_database_properties}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND instr([[config]], '"held"') > 0`, properties)
	if err != nil {
		return nil, err
	}
	change := func(index int, changed graphOperation) {
		if kept == nil {
			kept = slices.Clone(operations)
		}
		kept[index] = changed
	}
	for index, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
			stored := storedBlocks[operation.Block.ID]
			if !stored.names() && !heldNamed(operation.Block.Content) && !heldNamed(operation.Block.BaseContent) {
				continue
			}
			block := *operation.Block
			if stored.Type != block.Type {
				stored = storedNaming{}
			}
			settle := func(next, kept map[string]any) (bool, error) { return writing.content(block.Type, next, kept) }
			if block.Content, err = writing.raw(stored.Value, block.Content, settle); err != nil {
				return nil, err
			}
			if len(block.BaseContent) > 0 {
				if block.BaseContent, err = writing.raw(stored.Value, block.BaseContent, settle); err != nil {
					return nil, err
				}
			}
			operation.Block = &block
			change(index, operation)
		case operation.Property != nil && operation.Property.Type == graphValueTypeButton:
			stored := storedProperties[operation.Property.ID]
			if !stored.names() && !bytes.Contains(operation.Property.Config, heldMark) {
				continue
			}
			property := *operation.Property
			if property.Config, err = writing.raw(stored.Value, property.Config, writing.propertySteps); err != nil {
				return nil, err
			}
			if property.Base != nil {
				base := *property.Base
				if base.Config, err = writing.raw(stored.Value, base.Config, writing.propertySteps); err != nil {
					return nil, err
				}
				property.Base = &base
			}
			operation.Property = &property
			change(index, operation)
		}
	}
	if kept == nil {
		return operations, nil
	}
	return kept, nil
}

// workspaceHoldsThings is whether anything of a workspace came in shut.
func workspaceHoldsThings(app core.App, workspaceID string) (bool, error) {
	var found int
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_held_things}} WHERE [[workspace_id]] = {:workspace})`).
		Bind(dbx.Params{"workspace": workspaceID}).Row(&found)
	return found == 1, err
}

type storedNaming struct {
	ID    string `db:"id"`
	Type  string `db:"type"`
	Value string `db:"value"`
}

func (stored storedNaming) names() bool { return stored.Value != "" }

func storedNamingHeld(app core.App, query string, ids []string) (map[string]storedNaming, error) {
	stored := map[string]storedNaming{}
	if len(ids) == 0 {
		return stored, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []storedNaming{}
	if err := app.DB().NewQuery(query).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		stored[row.ID] = row
	}
	return stored, nil
}

// raw settles a value as it was written over the one stored ("" for none).
// One that names nothing is as it was written, to the byte.
func (writing *heldWriting) raw(stored string, written json.RawMessage, settle func(next, stored map[string]any) (bool, error)) (json.RawMessage, error) {
	next, kept := map[string]any{}, map[string]any(nil)
	if json.Unmarshal(written, &next) != nil {
		return written, nil
	}
	if stored != "" && json.Unmarshal([]byte(stored), &kept) != nil {
		kept = nil
	}
	changed, err := settle(next, kept)
	if err != nil || !changed {
		return written, err
	}
	return json.Marshal(next)
}

// content settles a block's content: what it shows, and a button's steps.
func (writing *heldWriting) content(blockType string, next, stored map[string]any) (bool, error) {
	changed := false
	if heldFrameTypes[blockType] {
		var err error
		if changed, err = writing.frame(next, stored); err != nil {
			return changed, err
		}
	} else if _, written := next[heldKey]; written {
		delete(next, heldKey)
		changed = true
	}
	document, _ := next[buttonBlockStepsKey].(map[string]any)
	keptDocument, _ := stored[buttonBlockStepsKey].(map[string]any)
	settled, err := writing.steps(document, keptDocument)
	return changed || settled, err
}

func (writing *heldWriting) propertySteps(next, stored map[string]any) (bool, error) {
	document, _ := next[buttonPropertyStepsKey].(map[string]any)
	keptDocument, _ := stored[buttonPropertyStepsKey].(map[string]any)
	return writing.steps(document, keptDocument)
}

// frame settles what a block's content says of the site, picture or file it
// had, and says whether it is another than was written.
func (writing *heldWriting) frame(next, stored map[string]any) (bool, error) {
	said, written := next[heldKey]
	id, kept := heldIDIn(next), heldIDIn(stored)
	addressed := heldIDOfAddress(mapString(next, "url"))
	if addressed != "" {
		// Read as an address, and written back as one (held_things_addresses.go).
		id, said = addressed, nil
		delete(next, "url")
		delete(next, "source")
	}
	own := slices.ContainsFunc(heldFrameFields, func(field string) bool { return !graphValueHoldsNothing(next[field]) })
	if id == "" {
		switch {
		case written:
			delete(next, heldKey) // Taken away as they mean to, or no ID at all.
			return true, nil
		case kept == "":
			return false, nil
		case !own:
			id = kept
		default:
			// Its address as it was read, by a reader told no more of an open one.
			thing, taken, err := writing.opened(kept)
			if err != nil || thing.ID == "" || mapString(taken, "url") == "" || taken["url"] != next["url"] {
				return false, err
			}
			id = kept
		}
	} else if own {
		_, taken, err := writing.opened(id)
		if err != nil {
			return false, err
		}
		if !holdsAsRead(next, taken) {
			delete(next, heldKey)
			return true, nil
		}
		for field := range taken {
			delete(next, field)
		}
	}
	named, err := writing.named(id, kept == id)
	if err != nil {
		return false, err
	}
	changed := said != named
	fields := heldFrameFields
	if kept == id || addressed != "" {
		fields = slices.Concat(heldFrameFields, heldFrameWords)
	}
	for _, field := range fields {
		was, stood := stored[field]
		is, has := next[field]
		switch {
		case kept == id && stood && !graphViewValuesEqual(was, is):
			next[field], changed = was, true
		case has && !(kept == id && stood):
			delete(next, field)
			changed = true
		}
	}
	next[heldKey] = named
	return changed, nil
}

// opened is a thing of this workspace with what it was, where it is open.
func (writing *heldWriting) opened(id string) (heldThing, map[string]any, error) {
	thing, err := writing.thing(id)
	if err != nil || thing.State != bringin.HeldOpen {
		return heldThing{}, nil, err
	}
	taken := map[string]any{}
	if json.Unmarshal(thing.Value, &taken) != nil {
		return heldThing{}, nil, nil
	}
	return thing, taken, nil
}

// holdsAsRead is whether content shows what a thing had, as it was, and
// nothing else of its own.
func holdsAsRead(content, taken map[string]any) bool {
	for field, value := range taken {
		if !graphViewValuesEqual(content[field], value) {
			return false
		}
	}
	return len(taken) > 0 && !slices.ContainsFunc(heldFrameFields, func(field string) bool {
		return !graphValueHoldsNothing(content[field]) && graphValueHoldsNothing(taken[field])
	})
}

// stepAsRead is whether a step has each setting a thing had and no other; one
// that holds nothing is as one left out, as a screen writes a step it read.
func stepAsRead(step, taken map[string]any) bool {
	if len(taken) == 0 {
		return false
	}
	for _, fields := range []map[string]any{step, taken} {
		for field := range fields {
			if heldStepReadFields[field] || graphValueHoldsNothing(step[field]) && graphValueHoldsNothing(taken[field]) {
				continue
			}
			if !graphViewValuesEqual(step[field], taken[field]) {
				return false
			}
		}
	}
	return true
}

// steps settles the steps of a button or an automation, those of the buttons
// they put on a page too, over those stored.
func (writing *heldWriting) steps(document, stored map[string]any) (bool, error) {
	actions, _ := document["actions"].([]any)
	kept, _ := stored["actions"].([]any)
	changed := false
	for index, raw := range actions {
		step, _ := raw.(map[string]any)
		if step == nil {
			continue
		}
		keptStep := map[string]any(nil)
		if place := slices.IndexFunc(kept, func(one any) bool {
			keptStep, _ := one.(map[string]any)
			return step["id"] != nil && keptStep["id"] == step["id"] && keptStep["type"] == step["type"]
		}); place >= 0 {
			keptStep, _ = kept[place].(map[string]any)
		}
		settled, err := writing.step(step, keptStep)
		if err != nil {
			return changed, err
		}
		changed = changed || settled
		if len(heldBlocksOf(step)) > 0 {
			if settled, err = writing.blocks(heldBlocksOf(step), heldBlocksOf(keptStep)); err != nil {
				return changed, err
			}
			changed = changed || settled
		}
		actions[index] = step
	}
	return changed, nil
}

func heldBlocksOf(step map[string]any) []any {
	blocks, _ := step["blocks"].([]any)
	return blocks
}

// blocks settles the blocks a step puts on a page, each over the one of its
// kind that stood in its place.
func (writing *heldWriting) blocks(blocks, stored []any) (bool, error) {
	changed := false
	for index, raw := range blocks {
		block, _ := raw.(map[string]any)
		kept := map[string]any(nil)
		if index < len(stored) {
			if one, _ := stored[index].(map[string]any); one["type"] == block["type"] {
				kept = one
			}
		}
		content, _ := block["content"].(map[string]any)
		keptContent, _ := kept["content"].(map[string]any)
		if content != nil {
			settled, err := writing.content(mapString(block, "type"), content, keptContent)
			if err != nil {
				return changed, err
			}
			changed = changed || settled
		}
		children, _ := block["children"].([]any)
		keptChildren, _ := kept["children"].([]any)
		settled, err := writing.blocks(children, keptChildren)
		if err != nil {
			return changed, err
		}
		changed = changed || settled
	}
	return changed, nil
}

// heldTemplateBlocksAsStored settles what the body given to a new template
// says of things kept shut, as whoever read it elsewhere gives it.
func heldTemplateBlocksAsStored(app core.App, writerID, workspaceID, templateID string, raw json.RawMessage) (json.RawMessage, error) {
	blocks := []any{}
	if writerID == "" || !heldNamed(raw) || json.Unmarshal(raw, &blocks) != nil {
		return raw, nil // What isn't blocks is refused where they are checked.
	}
	if changed, err := newHeldWriting(app, writerID, workspaceID, templateID).blocks(blocks, nil); err != nil || !changed {
		return raw, err
	}
	return json.Marshal(blocks)
}

// step settles one step over the one it was.
func (writing *heldWriting) step(step, stored map[string]any) (bool, error) {
	said, written := step[heldKey]
	id := heldIDIn(step)
	own := false
	for field, value := range step {
		own = own || !heldStepReadFields[field] && !graphValueHoldsNothing(value)
	}
	if id == "" {
		if written {
			delete(step, heldKey)
			return true, nil
		}
		if kept := heldIDIn(stored); kept != "" && !own {
			reduceHeldStep(step, kept)
			return true, nil
		}
		return false, nil
	}
	if own {
		thing, err := writing.thing(id)
		if err != nil {
			return false, err
		}
		taken := map[string]any{}
		if thing.State == bringin.HeldOpen {
			taken = heldStepOpened(step, thing)
		}
		if !stepAsRead(step, taken) {
			delete(step, heldKey)
			return true, nil
		}
	}
	kept, err := writing.named(id, heldIDIn(stored) == id)
	if err != nil {
		return false, err
	}
	if !own && said == kept && len(step) == 3 {
		return false, nil
	}
	reduceHeldStep(step, kept)
	return true, nil
}

// reduceHeldStep leaves of a step what a page keeps of one that came in shut.
func reduceHeldStep(step map[string]any, id string) {
	for field := range step {
		if field != "id" && field != "type" {
			delete(step, field)
		}
	}
	step[heldKey] = id
}

// thing is a held thing of this workspace, by its ID; one it doesn't have has
// no state.
func (writing *heldWriting) thing(id string) (heldThing, error) {
	if thing, known := writing.things[id]; known {
		return thing, nil
	}
	things, err := heldThingsOf(writing.app, writing.workspaceID, []string{id})
	if err != nil {
		return heldThing{}, err
	}
	writing.things[id] = things[id]
	return things[id], nil
}

// named is the ID a place is to name a thing by: the one written, where it
// stood there already or is this page's, and else a copy of the page's own
// (held_things_copy.go).
func (writing *heldWriting) named(id string, stood bool) (string, error) {
	if stood || writing.writerID == "" {
		return id, nil
	}
	thing, err := writing.thing(id)
	if err != nil {
		return "", err
	}
	if thing.ID == "" {
		rows, err := heldThingRows(writing.app, `[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`, dbx.Params{}, []string{id})
		if err != nil || len(rows) == 0 {
			return id, err // There is none, and it stays that: nothing of it opens.
		}
		thing = rows[0]
	}
	if writing.reader == nil {
		writing.reader = newHeldReader(writing.app, writing.writerID)
	}
	if thing.WorkspaceID == writing.workspaceID && thing.PageID == writing.homePage {
		home, err := heldHome(writing.app, thing)
		if err != nil {
			return "", err
		}
		if _, has, err := writing.reader.has(home); err != nil || has {
			return id, err
		}
	}
	return copyHeldThingFor(writing.reader, thing, writing.workspaceID, writing.homePage)
}

// heldVariables stands among a button's variables for those of a step that
// came in shut, whose names aren't told until it is opened.
const heldVariables = "\x00held"

// normalizeHeldStep checks a step that names what it was by its ID
// (held_things.go): its kind, and nothing else. Besides one that sends, one
// that puts another site's picture or file in a page comes in shut. What a
// later step names of it can't be told yet.
func normalizeHeldStep(action *interactiveAutomationAction, variables map[string]struct{}) error {
	if !heldIDPattern.MatchString(string(action.Held)) {
		return automationRefused("held names a step that came in turned off, by its ID as it was read")
	}
	switch {
	case action.Type == interactiveAutomationActionDefineVariables:
		variables[heldVariables] = struct{}{}
	case !slices.Contains(heldStepTypes, action.Type):
		return automationRefused("held goes only with the type of the step as it was read")
	}
	*action = interactiveAutomationAction{ID: action.ID, Type: action.Type, Held: action.Held}
	return nil
}

// heldStepTypes are the other steps that may come in shut: they send, or have
// a value that can lead to another site.
var heldStepTypes = []string{
	interactiveAutomationActionSendWebhook, interactiveAutomationActionSendEmail, interactiveAutomationActionSendSlack,
	interactiveAutomationActionSendNotification, interactiveAutomationActionRunAppAction, interactiveAutomationActionInsertBlocks,
	interactiveAutomationActionAddPage, interactiveAutomationActionEditPages, interactiveAutomationActionEditProperty,
	interactiveAutomationActionSetPageIcon, interactiveAutomationActionShowConfirmation, interactiveAutomationActionArchivePages,
	interactiveAutomationActionOpenPage, interactiveAutomationActionOpenForm, interactiveAutomationActionOpenUrl,
}

// heldName is the ID a step names what it was by, however it was read: alone,
// or with where it goes beside it.
type heldName string

func (name *heldName) UnmarshalJSON(raw []byte) error {
	var held any
	if err := json.Unmarshal(raw, &held); err != nil {
		return err
	}
	*name = heldName(heldIDIn(map[string]any{heldKey: held}))
	return nil
}

// heldAutomationStepsAsStored settles what an automation's steps, as someone
// wrote them, name of what came in shut, over those it keeps (automationID,
// "" for a new one).
func heldAutomationStepsAsStored(app core.App, writerID, pageID, automationID string, steps json.RawMessage) (json.RawMessage, error) {
	kept := struct {
		Workspace string `db:"workspace_id"`
		Steps     string `db:"action_json"`
	}{}
	if automationID != "" {
		if _, err := queryOne(app.DB().NewQuery(`SELECT [[workspace_id]], [[action_json]] FROM {{leafen_database_automation_definitions}}
			WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": automationID}), &kept); err != nil {
			return steps, err
		}
	}
	if !bytes.Contains(steps, heldMark) && !bytes.Contains([]byte(kept.Steps), heldMark) {
		return steps, nil
	}
	if kept.Workspace == "" {
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": pageID}), &kept.Workspace); err != nil {
			return steps, err
		}
	}
	writing := newHeldWriting(app, writerID, kept.Workspace, pageID)
	return writing.raw(kept.Steps, steps, writing.steps)
}

// heldAutomationFilled is whether an automation that came in with nowhere to
// send has somewhere now, by the steps someone gave it: it goes on then, as
// what it sends is theirs.
func heldAutomationFilled(app core.App, row storedDatabaseAutomationDefinition, steps string) (bool, error) {
	if row.Status != databaseAutomationStatusDisabled || !bytes.Contains([]byte(row.ActionJSON), heldMark) || bytes.Contains([]byte(steps), heldMark) {
		return false, nil
	}
	_, waiting, err := stepsToRun(app, row.WorkspaceID, json.RawMessage(row.ActionJSON))
	if err != nil || !slices.ContainsFunc(waiting, func(thing heldThing) bool { return thing.State == bringin.HeldBlank }) {
		return false, err
	}
	came, err := heldThingRows(app, `[[workspace_id]] = {:workspace} AND [[what]] = 'automation' AND [[block_id]] = {:id} AND [[state]] != 'open'`,
		dbx.Params{"workspace": row.WorkspaceID, "id": row.ID}, nil)
	return len(came) > 0, err
}

// normalizeHeldFrame checks a file's, a PDF's or a link preview's block that
// shows what came in shut as one with an address of its own is checked, and
// says whether it is such a block.
func normalizeHeldFrame(block *graphBlock) (bool, error) {
	if !bytes.Contains(block.Content, heldMark) ||
		block.Type != graphBlockTypeFile && block.Type != graphBlockTypePDF && block.Type != graphBlockTypeLinkPreview {
		return false, nil
	}
	content := map[string]any{}
	if json.Unmarshal(block.Content, &content) != nil {
		return false, nil
	}
	id, stood := heldIDIn(content), map[string]any{"url": "https://held.invalid/"}
	if id == "" {
		return false, nil
	}
	if block.Type == graphBlockTypeFile {
		stood["source"] = graphExternalFileSource
	}
	delete(content, heldKey)
	for field, value := range stood {
		content[field] = value
	}
	checked := *block
	var err error
	if checked.Content, err = json.Marshal(content); err != nil {
		return true, err
	}
	if err := normalizeGraphBlockTypedContent(&checked); err != nil {
		return true, err
	}
	kept := map[string]any{}
	if err := json.Unmarshal(checked.Content, &kept); err != nil {
		return true, err
	}
	for field := range stood {
		delete(kept, field)
	}
	if name, _ := kept["name"].(string); name == "" {
		delete(kept, "name")
	}
	kept[heldKey] = id
	block.Content, err = json.Marshal(kept)
	return true, err
}
