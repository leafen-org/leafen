package app

import (
	"bytes"
	"encoding/hex"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// What came in shut as a workspace's archive and a file shared by a link hold
// it. What someone here opened is theirs, and goes as anything else of the
// page does. Of what is shut still:
//
//   - An archive holds all of it, in the place that names it — {"held": {"id",
//     "what", "value", "to", "name"}} — and, of a field that names nothing,
//     beside its line's own fields ("heldFields", with "field"): brought back,
//     it is kept shut again, by whoever's server made the archive. A Leafen
//     from before it reads a block without an address.
//   - A file shared by a link holds none of it. Nobody passes on what they
//     didn't open: a button's step goes by its kind alone.

// heldFieldsKey are an archive's line's things that no place of it names.
const heldFieldsKey = "heldFields"

// heldInArchive is a held thing as an archive holds it.
type heldInArchive struct {
	ID    string           `json:"id"`
	What  bringin.HeldWhat `json:"what"`
	Value json.RawMessage  `json:"value"`
	To    []string         `json:"to,omitempty"`
	Name  string           `json:"name,omitempty"`
	Field string           `json:"field,omitempty"`
	Blank bool             `json:"blank,omitempty"`
}

func heldArchived(thing heldThing) heldInArchive {
	return heldInArchive{ID: thing.ID, What: thing.What, Value: thing.Value, To: thing.To, Name: thing.Name, Field: thing.Field, Blank: thing.State == bringin.HeldBlank}
}

// heldArchivedPlainly is one as values of JSON alone: a page's structure
// document holds no others, however deep in a button's steps it stands.
func heldArchivedPlainly(thing heldThing) (map[string]any, error) {
	encoded, err := json.Marshal(heldArchived(thing))
	if err != nil {
		return nil, err
	}
	plain := map[string]any{}
	return plain, json.Unmarshal(encoded, &plain)
}

// heldLeaving puts the lines of an archive, or of a file that is shared, as
// they hold what came in shut.
type heldLeaving struct {
	*heldSight
	// shares says the lines go to whoever has a link's address.
	shares bool
	// reader is who takes an archive: it holds of a row's files put away those of the cells they see.
	reader *heldReader
	fields map[string][]heldThing
}

// heldForArchive is what each line of a workspace's archive passes, made for readerID.
func heldForArchive(app core.App, readerID, workspaceID string) *heldLeaving {
	return &heldLeaving{heldSight: newHeldSight(app, workspaceID), reader: newHeldReader(app, readerID)}
}

// heldForShare is what each line of a file shared by a link passes.
func heldForShare(app core.App, workspaceID string) *heldLeaving {
	return &heldLeaving{heldSight: newHeldSight(app, workspaceID), shares: true}
}

// heldAsArchived are copies of the items that name what came in shut, as an
// archive made for readerID will hold them, for the files to go in it that
// only a thing shut names. A page's structure holds its blocks again.
func heldAsArchived(app core.App, readerID, workspaceID string, items []workspaceExportInventoryItem) ([]workspaceExportInventoryItem, error) {
	if any, err := workspaceHoldsThings(app, workspaceID); err != nil || !any {
		return nil, err
	}
	leaving, copies := heldForArchive(app, readerID, workspaceID), []workspaceExportInventoryItem{}
	for _, item := range items {
		if item.Kind == workspaceExportItemYgo {
			continue
		}
		encoded, err := json.Marshal(item.Value)
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(encoded, heldMark) {
			continue
		}
		copied := workspaceExportInventoryItem{Kind: item.Kind, Value: map[string]any{}}
		if err := json.Unmarshal(encoded, &copied.Value); err != nil {
			return nil, err
		}
		if err := leaving.line(copied); err != nil {
			return nil, err
		}
		copies = append(copies, copied)
	}
	return copies, nil
}

// line puts one line as the file holds it.
func (leaving *heldLeaving) line(item workspaceExportInventoryItem) error {
	leaving.learn(item.Value)
	leaving.leave(item.Value)
	if item.Kind == workspaceExportItemYgo {
		if err := leaving.structure(item.Value); err != nil {
			return err
		}
	}
	if !leaving.shares {
		if err := leaving.beside(item); err != nil {
			return err
		}
	}
	return leaving.failed
}

// leave turns what value names, however deep.
func (leaving *heldLeaving) leave(value any) bool {
	turned := false
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			turned = leaving.leave(item) || turned
		}
	case map[string]any:
		for key, item := range typed {
			if key != heldKey {
				turned = leaving.leave(item) || turned
			}
		}
		id := heldIDIn(typed)
		if id == "" {
			return turned
		}
		turned = true
		thing := leaving.things[id]
		delete(typed, heldKey)
		switch {
		case thing.State == bringin.HeldOpen && thing.What == bringin.HeldSends:
			for field, value := range heldStepOpened(typed, thing) {
				typed[field] = value
			}
		case thing.State == bringin.HeldOpen:
			for field, value := range heldFrameOpened(typed, thing) {
				typed[field] = value
			}
		case thing.State != bringin.HeldGone && thing.ID != "" && !leaving.shares:
			plain, err := heldArchivedPlainly(thing)
			if err != nil {
				leaving.failed = err
				return true
			}
			typed[heldKey] = plain
		}
	}
	return turned
}

// structure turns a page's structure document, a V1 update in hex, which holds
// its blocks again.
func (leaving *heldLeaving) structure(value map[string]any) error {
	state, err := hex.DecodeString(mapString(value, "structuralStateHex"))
	if err != nil || !bytes.Contains(state, []byte(heldKey)) {
		return nil
	}
	read, err := structureBlocksAsRead(state, mapString(value, "pageId"), func(block map[string]any) bool {
		content, _ := block["content"].(map[string]any)
		leaving.learn(content)
		return leaving.leave(content)
	})
	if err == nil {
		value["structuralStateHex"] = hex.EncodeToString(read)
	}
	return err
}

// beside adds a line's things that no place of it names: an automation that
// was on, an icon's address, an HTML file.
func (leaving *heldLeaving) beside(item workspaceExportInventoryItem) error {
	if leaving.fields == nil {
		rows, err := heldThingRows(leaving.app, `[[workspace_id]] = {:workspace} AND [[state]] != 'open' AND ([[field]] != '' OR [[what]] = 'automation')`,
			dbx.Params{"workspace": leaving.workspaceID}, nil)
		if err != nil {
			return err
		}
		leaving.fields = map[string][]heldThing{}
		for _, thing := range rows {
			of := thing.BlockID
			if of == "" {
				of = thing.PageID
			}
			leaving.fields[of] = append(leaving.fields[of], thing)
		}
	}
	named := []any{} // As values of JSON, whose files the archive names and holds too.
	for _, thing := range leaving.fields[mapString(item.Value, "id")] {
		if shows, err := leaving.reader.shows(heldPlace{Thing: thing}); err != nil {
			return err
		} else if shows {
			plain, err := heldArchivedPlainly(thing)
			if err != nil {
				return err
			}
			named = append(named, plain)
		}
	}
	if len(named) > 0 {
		item.Value[heldFieldsKey] = named
	}
	return nil
}
