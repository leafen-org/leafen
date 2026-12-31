//go:build wasip1

// Checklists people tick off together. What it shows is how an app shares
// something set up in it with other Leafens (the manifest's share): give gives a
// list out, and take takes one in. host.go and the host_*.go beside it are the
// SDK's helper, which pack.sh brings in.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
)

func main() {}

type item struct {
	Text string `json:"text"`
	// Who does it is one of the app's people, by their account's ID, "" for no one.
	Who    string `json:"who"`
	Ticked bool   `json:"ticked,omitempty"`
}

type checklist struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Items []item `json:"items"`
	// Picture is a file of the app's, and Shown its pass for the screen.
	Picture string    `json:"picture,omitempty"`
	Shown   *passFile `json:"shown,omitempty"`
}

func newID() string {
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	return hex.EncodeToString(id)
}

func text(raw json.RawMessage) (read string) {
	_ = json.Unmarshal(raw, &read)
	return read
}

// read is every list, or the one an ID names.
func read(id string) ([]checklist, error) {
	kept, err := rows(`SELECT id, title, picture FROM lists WHERE ? IN ('', id) ORDER BY title, id`, id)
	if err != nil {
		return nil, err
	}
	lists, at := []checklist{}, map[string]int{}
	for _, row := range kept {
		at[text(row[0])] = len(lists)
		lists = append(lists, checklist{ID: text(row[0]), Title: text(row[1]), Picture: text(row[2]), Items: []item{}})
	}
	kept, err = rows(`SELECT list, text, who, ticked_by FROM items WHERE ? IN ('', list) ORDER BY list, at`, id)
	for _, row := range kept {
		if index, held := at[text(row[0])]; held {
			lists[index].Items = append(lists[index].Items, item{Text: text(row[1]), Who: text(row[2]), Ticked: text(row[3]) != ""})
		}
	}
	return lists, err
}

// keep writes a list whole, in the place of the one with its ID.
func keep(list checklist) error {
	steps := []sqlStep{
		sqlExec(`INSERT INTO lists (id, title, picture) VALUES (?, ?, ?) ON CONFLICT (id) DO UPDATE SET title = excluded.title, picture = excluded.picture`, list.ID, list.Title, list.Picture),
		sqlExec(`DELETE FROM items WHERE list = ?`, list.ID),
	}
	for index, each := range list.Items {
		steps = append(steps, sqlExec(`INSERT INTO items (list, at, text, who) VALUES (?, ?, ?, ?)`, list.ID, index, each.Text, each.Who))
	}
	_, err := sqlBatch(steps...)
	return err
}

// lists answers them all, and whether whoever asks manages the app: they alone share one.
//
//go:wasmexport lists
func lists() int32 {
	person := readTold().Person
	all, err := read("")
	if err != nil {
		return fail(err.Error())
	}
	for index, list := range all {
		if list.Picture == "" {
			continue
		}
		if given, err := passFiles(false, list.Picture); err == nil && len(given) == 1 {
			all[index].Shown = &given[0]
		}
	}
	return output(map[string]any{"lists": all, "manages": person != nil && person.Manages})
}

//go:wasmexport save
func save() int32 {
	list := checklist{}
	if err := json.Unmarshal(readTold().Input, &list); err != nil || strings.TrimSpace(list.Title) == "" {
		return fail("A checklist has a title.")
	}
	if list.ID == "" {
		list.ID = newID()
	}
	if list.Picture != "" {
		if err := fileKeep(list.Picture, "", ""); err != nil {
			return fail(err.Error())
		}
	}
	if err := keep(list); err != nil {
		return fail(err.Error())
	}
	return output(map[string]string{"id": list.ID})
}

//go:wasmexport tick
func tick() int32 {
	run, asked := readTold(), struct {
		List string `json:"list"`
		At   int    `json:"at"`
		On   bool   `json:"on"`
	}{}
	if json.Unmarshal(run.Input, &asked) != nil || run.Person == nil {
		return fail("Which line?")
	}
	by := ""
	if asked.On {
		by = run.Person.ID
	}
	if err := exec(`UPDATE items SET ticked_by = ? WHERE list = ? AND at = ?`, by, asked.List, asked.At); err != nil {
		return fail(err.Error())
	}
	return output(map[string]bool{"ok": true})
}

//go:wasmexport remove
func remove() int32 {
	asked := struct {
		ID string `json:"id"`
	}{}
	if json.Unmarshal(readTold().Input, &asked) != nil {
		return fail("Which checklist?")
	}
	found, err := read(asked.ID)
	if err == nil && asked.ID != "" && len(found) == 1 {
		if err = exec(`DELETE FROM lists WHERE id = ?`, asked.ID); err == nil && found[0].Picture != "" {
			err = fileTrash(found[0].Picture)
		}
	}
	if err != nil {
		return fail(err.Error())
	}
	return output(map[string]bool{"ok": true})
}

// shared is what of a list goes to other Leafens, version 1 of it: its lines and
// who does each, and its picture. What was ticked, and by whom, stays here.
type shared struct {
	Title   string `json:"title"`
	Items   []item `json:"items"`
	Picture string `json:"picture,omitempty"`
}

// give is the manifest's share.setups[].out. The people in what it gives go as
// roles, which Leafen sees to: it finds each by their ID.
//
//go:wasmexport give
func give() int32 {
	asked := shareAsked{}
	_ = json.Unmarshal(readTold().Input, &asked)
	found, err := read(asked.ID)
	if err != nil {
		return fail(err.Error())
	}
	if asked.ID == "" || len(found) != 1 {
		return fail("There is no such checklist any more.")
	}
	list := found[0]
	for index := range list.Items {
		list.Items[index].Ticked = false
	}
	given := shareGiven{Title: list.Title, Data: shared{Title: list.Title, Items: list.Items, Picture: list.Picture}}
	if list.Picture != "" {
		given.Files = []string{list.Picture}
	}
	return output(given)
}

// take is its in: a list someone was given comes in as one more. While it runs
// the app has its own data and files alone, whatever else its manifest asks for.
//
//go:wasmexport take
func take() int32 {
	came := shareCame{}
	if err := json.Unmarshal(readTold().Input, &came); err != nil {
		return fail(err.Error())
	}
	if came.Undo != "" {
		if err := exec(`DELETE FROM lists WHERE id = ?`, came.Undo); err != nil {
			return fail(err.Error())
		}
		return output(map[string]bool{"ok": true})
	}
	given := shared{}
	if err := shareRead(came, &given); err != nil || strings.TrimSpace(given.Title) == "" {
		return fail("This isn't a checklist.")
	}
	list := checklist{ID: newID(), Title: given.Title, Items: given.Items, Picture: given.Picture}
	if err := keep(list); err != nil {
		return fail(err.Error())
	}
	return output(shareTaken{Opens: list.ID, Ref: list.ID})
}
