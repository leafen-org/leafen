package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/reearth/ygo/crdt"

	"leafen.org/leafen/internal/bringin"
)

// The door every line of a file from elsewhere comes in by. What would send
// something out, run by itself or be read off another site the moment a page
// opens isn't written into the page at all: it is taken out here, before
// anything after it has seen it, and kept apart (held_things.go) until someone
// who may change the place opens it. In its place stands the number it is kept
// by, or nothing. A mark on it saying "shut" would have to be carried by every
// way a page is read, copied and written; a place with nothing in it stays
// shut wherever one forgets.
//
// What the file says of itself — that it was allowed, that it is shut, that it
// is this server's — is not read (pages_bring_in_said.go). Whether the door is
// shut at all is settled once, as the file is opened (settleBroughtGate), and
// kept beside its lines.

// broughtGateTable is how a file's lines come in, and what was taken out of
// them, in the import's own map. An import begun before there was a door has
// neither, and goes on as it began.
const broughtGateTable = `
	CREATE TABLE IF NOT EXISTS brought_gate (id INTEGER PRIMARY KEY CHECK (id = 1), shut INTEGER NOT NULL, share INTEGER NOT NULL, import TEXT NOT NULL);
	CREATE TABLE IF NOT EXISTS brought_held (
		id TEXT PRIMARY KEY, sequence INTEGER NOT NULL, kind TEXT NOT NULL, source_id TEXT NOT NULL, page_kind TEXT NOT NULL, page_id TEXT NOT NULL,
		held_json TEXT NOT NULL);
`

// When what a file brings comes in shut, as its import is admitted.
const (
	// broughtGateOwn: what people move from server to server themselves, a
	// workspace whole, and what another tool's notes were made into by them.
	broughtGateOwn = "own"
	// broughtGateUnlessSealed: a Leafen file, open where this server made it
	// (archiveMadeHere), which it knows by its own key.
	broughtGateUnlessSealed = "unlessSealed"
	// broughtGateShared: a part of what someone shared, whoever made it.
	broughtGateShared = "shared"
)

// broughtGate is how a file's lines come in. Shut: everything that reaches out
// comes in shut; without it only what stood shut where the file was made.
// Share: the lines are of a part someone shared (.leafenshare), which holds
// nothing of anybody's own. Import is the import they come in by, of which
// what is taken out is named.
type broughtGate struct {
	Shut, Share bool
	Import      string
}

// settleBroughtGate settles how a file's lines come in, once, as its map is
// made: nothing for an import admitted before there was a door. What isn't
// known of the file is taken to be another's.
func settleBroughtGate(app core.App, db *sql.DB, job storedJob, payload workspaceImportJobPayload, descriptor workspaceExportArchiveDescriptor) error {
	gate := broughtGate{Shut: true, Import: job.ID}
	switch payload.Gate {
	case "":
		return nil
	case broughtGateOwn:
		gate.Shut = false
	case broughtGateUnlessSealed:
		gate.Shut = !archiveMadeHere(app, descriptor)
	case broughtGateShared:
		gate.Share = true
	}
	if _, err := db.Exec(`INSERT INTO brought_gate (id, shut, share, import) VALUES (1, ?, ?, ?)`, gate.Shut, gate.Share, gate.Import); err != nil {
		return workspaceImportStorageErrorAt(err, "archive-gate-settle")
	}
	return settleBroughtPeople(app, db, job.WorkspaceID, payload)
}

// admitBroughtGate is when what an archive brings comes in shut, for one going
// into the workspace a tool's bundle was given to go through: another tool's,
// made of the person's own notes by its app, carries no steps past there, and a
// Leafen file goes through the same door as one brought in by itself.
func admitBroughtGate(app core.App, gate, bundleConnectionID string) (string, error) {
	if bundleConnectionID == "" {
		return gate, nil
	}
	tool := ""
	if err := app.DB().NewQuery(`SELECT [[tool]] FROM {{leafen_bundle_import_sources}} WHERE [[connection_id]] = {:connection}`).
		Bind(dbx.Params{"connection": bundleConnectionID}).Row(&tool); err != nil {
		return "", err
	}
	if tool != "" && tool != bundleSourceToolLeafenFile {
		return broughtGateOwn, nil
	}
	return gate, nil
}

// broughtHeld is one thing taken out of a line, naming things as the file does
// until the import has given them their names here.
type broughtHeld struct {
	ID    string           `json:"id"`
	What  bringin.HeldWhat `json:"what"`
	Blank bool             `json:"blank,omitempty"`
	// Value is what was taken out, as it stood: a step whole, a frame's fields, an
	// automation's switch, or the fields that go back once it is opened.
	Value json.RawMessage `json:"value"`
	To    []string        `json:"to,omitempty"`
	Name  string          `json:"name,omitempty"`
	// Record is what it stands in where no block names it by its number, by
	// kind and the file's name for it, and Path where in that.
	Record   string `json:"record,omitempty"`
	RecordID string `json:"recordId,omitempty"`
	Path     string `json:"path,omitempty"`
	// Block says the line's own block names it, or holds what does.
	Block string `json:"block,omitempty"`
	// Page is the page it opens at, where that isn't the line's.
	Page broughtPlace `json:"page,omitzero"`
}

// loadBroughtGate is how the lines of the file being read come in, and whether
// that was settled: not for an import begun before there was a door.
func loadBroughtGate(tx *sql.Tx) (gate broughtGate, settled bool, err error) {
	err = tx.QueryRow(`SELECT shut, share, import FROM brought_gate WHERE id = 1`).Scan(&gate.Shut, &gate.Share, &gate.Import)
	if errors.Is(err, sql.ErrNoRows) {
		return broughtGate{}, false, nil
	}
	if err != nil {
		return broughtGate{}, false, workspaceImportStorageErrorAt(err, "archive-gate")
	}
	return gate, true, nil
}

// gateBroughtLine is a line on its way into the import: it says what a file
// from elsewhere is believed of (hears), nobody here is in it who was given no
// part, and what comes in shut is taken out of it and kept beside the lines. It
// answers false for a line that isn't brought at all, and what the line said of
// itself that it isn't here.
func gateBroughtLine(tx *sql.Tx, sequence int, entity workspaceImportArchiveEntity) (comes bool, lost []string, err error) {
	gate, settled, err := loadBroughtGate(tx)
	if err != nil || !settled {
		return err == nil, nil, err
	}
	if comes, lost, err = gate.hears(entity); err != nil || !comes {
		return false, nil, err
	}
	if gate.Share {
		people := &broughtPeople{tx: tx}
		people.walk(entity.Value)
		if people.failed != nil {
			return false, nil, people.failed
		}
	}
	line := gate.line(entity, func(sourceID string) (broughtFile, error) { return loadBroughtFile(tx, sourceID) })
	return true, lost, line.keep(tx, sequence)
}

// line is a line that comes in, with what comes in shut taken out of it.
func (gate broughtGate) line(entity workspaceImportArchiveEntity, file func(sourceID string) (broughtFile, error)) *broughtLine {
	line := &broughtLine{gate: gate, kind: entity.Kind, value: entity.Value, file: file}
	line.id, line.page = broughtLineNames(entity)
	line.take()
	return line
}

// broughtPlace names a page of the file, by the kind of line it is.
type broughtPlace struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// broughtLineNames is what a line is named by, and the page it opens at.
func broughtLineNames(entity workspaceImportArchiveEntity) (string, broughtPlace) {
	text := func(key string) string { value, _ := entity.Value[key].(string); return value }
	id := text("id")
	switch entity.Kind {
	case workspaceExportItemPage, workspaceExportItemRow, workspaceExportItemTemplate:
		// A database's page and a template are pages of their own.
		return id, broughtPlace{entity.Kind, id}
	case workspaceExportItemRowPageBlock:
		return id, broughtPlace{workspaceExportItemRow, text("rowId")}
	case workspaceExportItemBlockTrash, workspaceExportItemRowBlockTrash:
		return text("rootBlockId"), broughtPlace{workspaceExportItemPage, text("pageId")}
	}
	return id, broughtPlace{workspaceExportItemPage, text("pageId")}
}

// broughtLine is a line going through the door.
type broughtLine struct {
	gate  broughtGate
	kind  string
	id    string
	page  broughtPlace
	value map[string]any
	// file is one of the file's own files, by its name for it.
	file   func(sourceID string) (broughtFile, error)
	held   []broughtHeld
	beside []heldInArchive
	failed error
}

// broughtFile is a file among the lines' own, as its bytes were counted here.
type broughtFile struct{ Name, ContentType, SHA256 string }

// loadBroughtFile is one of them, none for a name the file has nothing of.
func loadBroughtFile(tx *sql.Tx, sourceID string) (broughtFile, error) {
	file := broughtFile{}
	err := tx.QueryRow(`SELECT name, content_type, sha256 FROM files WHERE source_id = ?`, sourceID).Scan(&file.Name, &file.ContentType, &file.SHA256)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return broughtFile{}, workspaceImportStorageErrorAt(err, "archive-gate-file")
	}
	return file, nil
}

// take takes out of the line, whatever kind it is, what comes in shut.
func (line *broughtLine) take() {
	line.keptFields()
	switch line.kind {
	case workspaceExportItemBlock, workspaceExportItemRowPageBlock:
		line.blockOf(line.value, line.id, "")
		line.words(line.value, line.id)
	case workspaceExportItemTemplate:
		blocks, _ := line.value["blocks"].([]any)
		for index, raw := range blocks {
			if block, _ := raw.(map[string]any); block != nil {
				line.blockOf(block, mapString(block, "id"), "blocks."+strconv.Itoa(index))
			}
		}
		line.repeats()
		line.fields("template", line.id, line.value, []string{"blocks", "properties"}, broughtRecordWords)
		if properties, _ := line.value["properties"].(map[string]any); properties != nil {
			line.rowValues(properties)
		}
	case workspaceExportItemBlockTrash, workspaceExportItemRowBlockTrash:
		snapshot, _ := line.value["snapshot"].(map[string]any)
		blocks, _ := snapshot["blocks"].([]any)
		for index, raw := range blocks {
			block, _ := raw.(map[string]any)
			if block == nil {
				continue
			}
			line.blockOf(block, mapString(block, "id"), "snapshot.blocks."+strconv.Itoa(index))
			line.words(block, mapString(block, "id"))
		}
		line.fields("page", line.page.ID, line.value, []string{"snapshot"}, broughtRecordWords)
		if snapshot != nil {
			line.fields("page", line.page.ID, snapshot, []string{"blocks"}, broughtRecordWords)
		}
	case workspaceExportItemRow:
		line.fields("page", line.id, line.value, []string{"values"}, broughtRecordWords)
		if values, _ := line.value["values"].(map[string]any); values != nil {
			line.rowValues(values)
		}
	case workspaceExportItemProperty:
		if config, _ := line.value["config"].(map[string]any); config != nil {
			if steps, _ := config[buttonPropertyStepsKey].(map[string]any); steps != nil {
				line.steps(steps, "config."+buttonPropertyStepsKey, "", "")
			}
		}
		line.fields("property", line.id, line.value, []string{"config." + buttonPropertyStepsKey}, broughtRecordWords)
	case workspaceExportItemDatabaseAutomation:
		line.automation()
	case workspaceExportItemPage:
		line.fields("page", line.id, line.value, nil, broughtRecordWords)
	case workspaceExportItemYgo:
		// Its words are opened later, and gated as they are (gateBroughtText).
	default:
		line.fields(line.kind, line.id, line.value, nil, broughtRecordWords)
	}
}

// words takes the addresses of icons and pictures out of the words a block has
// beside its content, where a bundle or the trash holds them so: a link's card
// in a line. What the words say is words, whatever it looks like.
func (line *broughtLine) words(block map[string]any, blockID string) {
	runs, _ := block["text"].([]any)
	if runs == nil || !line.gate.Shut {
		return
	}
	held := map[string]any{"text": runs}
	line.addresses("text", blockID, "", held, func(path []string) bool { return path[len(path)-1] == "insert" })
	block["text"] = held["text"]
}

// broughtRecordWords says which fields of a record that isn't a block hold
// words, whose addresses no screen reads: a page called by an address, a
// filter's value, a formula. Its icon, its cover and any field no one has heard
// of are read.
func broughtRecordWords(path []string) bool {
	for _, field := range path {
		switch field {
		case "filters", "filterGroup", "quickFilters":
			return true
		}
	}
	field := path[len(path)-1]
	if _, err := strconv.Atoi(field); err == nil && len(path) > 1 {
		field = path[len(path)-2]
	}
	switch field {
	case "id", "name", "title", "description", "content", "formula", "expression", "label", "placeholder", "message", "value", "author":
		return true
	}
	return false
}

// hold keeps one thing apart, by a name of the line's own that is the same each
// time the line is read.
func (line *broughtLine) hold(at string, held broughtHeld) string {
	held.ID = line.heldID(at)
	line.held = append(line.held, held)
	return held.ID
}

func (line *broughtLine) heldID(at string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(line.gate.Import+"\x00held\x00"+line.kind+"\x00"+line.id+"\x00"+at)).String()
}

// fields takes the addresses out of a record's fields, all but those of
// `beside`, which are gone through on their own: an icon and a cover, and what
// no one has heard of.
func (line *broughtLine) fields(record, recordID string, value map[string]any, beside []string, words func([]string) bool) {
	if !line.gate.Shut || value == nil {
		return
	}
	apart := map[string]any{}
	for _, path := range beside {
		holder, field := value, path
		if parent, key, nested := strings.Cut(path, "."); nested {
			holder, _ = value[parent].(map[string]any)
			field = key
		}
		if one, there := holder[field]; there {
			apart[path] = one
			delete(holder, field)
		}
	}
	line.addresses(record, recordID, "", value, words)
	for path, one := range apart {
		holder, field := value, path
		if parent, key, nested := strings.Cut(path, "."); nested {
			holder, _ = value[parent].(map[string]any)
			field = key
		}
		holder[field] = one
	}
}

// addresses takes every address that isn't pressed out of an object's fields,
// each to go back where it stood once it is opened.
func (line *broughtLine) addresses(record, recordID, at string, value map[string]any, words func([]string) bool) {
	type taken struct {
		path    []string
		address string
	}
	found := []taken{}
	after, _ := bringin.Shut(value, words, func(path []string, address string) any {
		found = append(found, taken{path, address})
		return ""
	}).(map[string]any)
	if len(found) == 0 {
		return
	}
	slices.SortFunc(found, func(a, b taken) int { return slices.Compare(a.path, b.path) })
	cards := map[string]bool{}
	for _, one := range found {
		field, above := one.path[len(one.path)-1], one.path[:len(one.path)-1]
		was, to := map[string]any{field: one.address}, []string{one.address}
		holder, _ := valueAt(after, above).(map[string]any)
		path := strings.TrimPrefix(at+"."+strings.Join(one.path, "."), ".")
		if link, _ := holder["link"].(string); record == "text" && link != "" {
			// A link's card in a line's words goes back as one, and is found by its
			// link: the words around it may be others by then.
			if card := strings.Join(above, "."); cards[card] {
				continue
			} else {
				cards[card] = true
			}
			was["link"], path = link, field
			for _, beside := range found {
				if len(beside.path) == len(one.path) && slices.Equal(beside.path[:len(above)], above) && beside.path[len(above)] != field {
					was[beside.path[len(above)]], to = beside.address, append(to, beside.address)
				}
			}
		}
		// An icon says beside it what kind it is.
		if kind, there := holder[field+"Type"]; there {
			was[field+"Type"], holder[field+"Type"] = kind, graphDataSourceIconNone
		}
		line.hold(record+"\x00"+recordID+"\x00"+strings.TrimPrefix(at+"."+strings.Join(one.path, "."), "."), broughtHeld{
			What: bringin.HeldFrame, Value: broughtJSON(was), To: to, Record: record, RecordID: recordID, Path: path,
		})
	}
	maps.Copy(value, after)
}

// valueAt is what stands at a path of a value.
func valueAt(value any, path []string) any {
	for _, step := range path {
		switch typed := value.(type) {
		case map[string]any:
			value = typed[step]
		case []any:
			index, err := strconv.Atoi(step)
			if err != nil || index < 0 || index >= len(typed) {
				return nil
			}
			value = typed[index]
		default:
			return nil
		}
	}
	return value
}

func broughtJSON(value any) json.RawMessage {
	encoded, _ := json.Marshal(value)
	return encoded
}

// rowValues takes the files kept on other sites out of a database page's
// values. A cell keeps the files that came with it; one opened has all it had.
func (line *broughtLine) rowValues(values map[string]any) {
	if !line.gate.Shut {
		return
	}
	for propertyID, raw := range values {
		cell, _ := raw.(map[string]any)
		if mapString(cell, "type") == graphValueTypeVerification || mapString(cell, "state") != "" {
			// Someone here says what is verified here.
			delete(values, propertyID)
			continue
		}
		files, _ := cell["value"].([]any)
		if cell == nil {
			// A template's value may stand by itself.
			if files, _ = raw.([]any); !filesAlone(files) {
				alone := map[string]any{"value": raw}
				line.addresses("row", propertyID, "", alone, broughtRecordWords)
				values[propertyID] = alone["value"]
				continue
			}
		} else if mapString(cell, "type") != graphValueTypeFiles || files == nil {
			line.addresses("row", propertyID, "", cell, broughtRecordWords)
			continue
		}
		left, to, name := []any{}, []string{}, ""
		for _, file := range files {
			addresses := broughtAddresses(file, nil)
			if len(addresses) == 0 {
				left = append(left, file)
				continue
			}
			to = append(to, addresses...)
			if item, _ := file.(map[string]any); name == "" && item != nil {
				name = mapString(item, "name")
			}
		}
		if len(to) == 0 {
			continue
		}
		if cell == nil {
			values[propertyID] = left
		} else {
			cell["value"] = left
		}
		line.hold("row\x00"+propertyID, broughtHeld{
			What: bringin.HeldFrame, To: to, Name: name, Record: "row", RecordID: propertyID, Value: broughtJSON(map[string]any{"value": files}),
		})
	}
}

// filesAlone is whether a value that stands by itself, with no kind said of it, is
// the files of a cell: no other cell has a list of what is more than words.
func filesAlone(value []any) bool {
	return len(value) > 0 && !slices.ContainsFunc(value, func(one any) bool {
		file, _ := one.(map[string]any)
		return file == nil
	})
}

// host is the page a template's database is on.
func (line *broughtLine) host() broughtPlace {
	return broughtPlace{workspaceExportItemPage, mapString(line.value, "pageId")}
}

// keptFields keeps apart what a line says stood shut where the file was made
// and no place of it names (heldForArchive): an icon, a cell's files, a
// template's schedule. It is shut here too, whoever made the file. An
// automation's switch is kept with it (automation), and an HTML file is known
// by its own bytes (html). Of what the file says of it only what the door puts
// there itself is read (keptAsDoorHas): all of it goes back where it stood once
// it is opened.
func (line *broughtLine) keptFields() {
	for index, held := range line.heldBeside() {
		place := heldFieldPlaceOf(held.Field)
		record, recordID := map[string]string{"source": workspaceExportItemDataSource, "view": workspaceExportItemView}[place.Of], line.id
		switch place.Of {
		case "page", "text", "block", "template":
			record = place.Of
		case "row":
			record, recordID, place.Last = place.Of, strings.Join(place.Within, "."), ""
			place.Within = nil
		}
		value := keptAsDoorHas(place, held.Value)
		if record == "" || value == nil {
			continue
		}
		kept := broughtHeld{
			What: bringin.HeldFrame, Value: value, Name: held.Name, Record: record, RecordID: recordID,
			Path: strings.TrimPrefix(strings.Join(append(slices.Clone(place.Within), place.Last), "."), "."),
		}
		if place.Of == "template" {
			kept.Page = line.host()
			if place.Last == "repeat" {
				kept.What = bringin.HeldAutomation
			}
		}
		if kept.What == bringin.HeldFrame {
			kept.To = broughtAddresses(value, nil)
		}
		line.hold(heldFieldsKey+"."+strconv.Itoa(index), kept)
	}
}

// keptAsDoorHas is what a file says stood shut in a field, with nothing in it but
// what the door would have taken out of there: an address, and beside an icon its
// kind; the addresses of a link's card; a cell's files, some of them elsewhere; a
// template's schedule. Nothing for anything else: a step that sends, said to be a
// color, would be put back by whoever was told of a color.
func keptAsDoorHas(place heldFieldPlace, value json.RawMessage) json.RawMessage {
	said := map[string]any{}
	if json.Unmarshal(value, &said) != nil {
		return nil
	}
	was := map[string]any{}
	keep := func(fields ...string) {
		for _, field := range fields {
			if words, _ := said[field].(string); words != "" {
				was[field] = words
			}
		}
	}
	switch {
	case place.Of == "template" && place.Last == "repeat":
		if repeat, _ := said["repeat"].(map[string]any); repeat != nil {
			return broughtJSON(map[string]any{"repeat": repeat})
		}
		return nil
	case place.Of == "row":
		if files, _ := said["value"].([]any); files != nil {
			was["value"] = files
		}
	case place.Of == "text":
		keep("link", "iconUrl", "imageUrl")
	default:
		if keep(place.Last); was[place.Last] != nil {
			keep(place.Last + "Type")
		}
	}
	if len(broughtAddresses(was, func(path []string) bool { return path[len(path)-1] == "link" })) == 0 {
		return nil
	}
	return broughtJSON(was)
}

// heldBeside takes out of a line what it says stood shut beside its fields.
func (line *broughtLine) heldBeside() []heldInArchive {
	kept, there := line.value[heldFieldsKey]
	if !there {
		return line.beside
	}
	delete(line.value, heldFieldsKey)
	line.beside = []heldInArchive{}
	list, _ := kept.([]any)
	for _, raw := range list {
		held := heldInArchive{}
		if json.Unmarshal(broughtJSON(raw), &held) == nil && len(held.Value) > 0 && held.Value[0] == '{' {
			line.beside = append(line.beside, held)
		}
	}
	return line.beside
}

// broughtAddresses are the addresses in a value that would be reached by
// themselves.
func broughtAddresses(value any, words func([]string) bool) []string {
	addresses := []string{}
	if raw, encoded := value.(json.RawMessage); encoded {
		var read any
		_ = json.Unmarshal(raw, &read)
		value = read
	}
	bringin.Shut(value, words, func(_ []string, address string) any { addresses = append(addresses, address); return "" })
	return addresses
}

// repeats keeps a template's schedule apart: it makes pages by itself.
func (line *broughtLine) repeats() {
	repeat, there := line.value["repeat"]
	if !there || repeat == nil || !line.gate.Shut {
		return
	}
	delete(line.value, "repeat")
	line.hold("repeat", broughtHeld{
		What: bringin.HeldAutomation, Name: mapString(line.value, "name"), Record: "template", RecordID: line.id, Path: "repeat",
		Value: broughtJSON(map[string]any{"repeat": repeat}), Page: line.host(),
	})
}

// broughtTextGate takes the addresses of icons and pictures out of the words of
// a page's text document, which a line of its own holds: a link's card in a
// line. A link is pressed, and stays.
func broughtTextGate(tx *sql.Tx, sequence int, pageID string) func(string, []crdt.Delta) error {
	return func(blockID string, deltas []crdt.Delta) error {
		gate, settled, err := loadBroughtGate(tx)
		if err != nil || !settled || !gate.Shut {
			return err
		}
		line := &broughtLine{gate: gate, kind: workspaceExportItemYgo, id: blockID, page: broughtPlace{workspaceExportItemPage, pageID}}
		for index := range deltas {
			at := strconv.Itoa(index)
			if len(deltas[index].Attributes) > 0 {
				line.addresses("text", blockID, at, map[string]any(deltas[index].Attributes), nil)
			}
			if _, words := deltas[index].Insert.(string); !words && deltas[index].Insert != nil {
				holder := map[string]any{"insert": deltas[index].Insert}
				line.addresses("text", blockID, at, holder, nil)
				deltas[index].Insert = holder["insert"]
			}
		}
		return line.keep(tx, sequence)
	}
}

// keep writes what the door took out of a line beside the lines.
func (line *broughtLine) keep(tx *sql.Tx, sequence int) error {
	if line.failed != nil {
		return line.failed
	}
	for _, held := range line.held {
		encoded, err := json.Marshal(held)
		if err != nil {
			return workspaceImportInputError()
		}
		page := line.page
		if held.Page.ID != "" {
			page = held.Page
		}
		// A line named twice is refused as its name is (storeWorkspaceImportArchiveEntity).
		if _, err := tx.Exec(`INSERT OR IGNORE INTO brought_held (id, sequence, kind, source_id, page_kind, page_id, held_json) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			held.ID, sequence, line.kind, line.id, page.Kind, page.ID, string(encoded)); err != nil {
			return workspaceImportStorageErrorAt(err, "archive-gate-held")
		}
	}
	return nil
}
