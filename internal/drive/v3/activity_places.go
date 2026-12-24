package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// held is a folder an item was in, itself or by the folders between them, from
// a time until another, "" for one it is in still: meanwhile the folder's
// sharing was the item's, and a change of it is told in the item's history.
type held struct {
	Folder string `json:"folder"`
	From   string `json:"from"`
	Until  string `json:"until"`
}

// heldMost bounds the places read of one item: one that has gone about more
// than anyone moves one is told of the latest.
const heldMost = 1000

// heldBy reads where an item has been, from its history and its folders' own:
// the folder it is in and those it left, and those above each at the time, up
// to the first that keeps its own sharing (limited access). An item that keeps
// its own has none.
func heldBy(ctx context.Context, q querier, id string) ([]held, error) {
	type below struct {
		held
		depth int
	}
	var all []held
	read := map[string][]held{}
	// The latest first, so those past the bound are the oldest.
	for next := []below{{held: held{Folder: id}}}; len(next) > 0 && len(all) < heldMost; {
		at := next[0]
		next = next[1:]
		places, known := read[at.Folder]
		if !known {
			var err error
			if places, err = placesOf(ctx, q, at.Folder); err != nil {
				return nil, err
			}
			read[at.Folder] = places
		}
		for _, place := range places {
			place.From = max(place.From, at.From)
			if at.Until != "" && (place.Until == "" || place.Until > at.Until) {
				place.Until = at.Until
			}
			if place.Until != "" && place.Until <= place.From {
				continue
			}
			all = append(all, place)
			if at.depth < maxDepth {
				next = append(next, below{held: place, depth: at.depth + 1})
			}
		}
	}
	return all, nil
}

// placesOf are the folders an item itself has been in, the latest first, none
// for one that keeps its own sharing or isn't there. What was put elsewhere
// with no move told — it left a folder that went in the trash — is where it is
// now, and in the folder it left too.
func placesOf(ctx context.Context, q querier, id string) ([]held, error) {
	var parent sql.NullString
	var made string
	var limited bool
	err := q.QueryRowContext(ctx, `SELECT parent_id, created_time, inherited_permissions_disabled FROM files WHERE id = ?`, id).Scan(&parent, &made, &limited)
	if errors.Is(err, sql.ErrNoRows) || err == nil && limited {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT time, action, COALESCE(parent_id, ''), detail FROM activities
		WHERE file_id = ? AND action IN ('create', 'move') ORDER BY time DESC, id DESC LIMIT ?`, id, heldMost)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []placed
	for rows.Next() {
		var at placed
		if err := rows.Scan(&at.time, &at.action, &at.folder, &at.detail); err != nil {
			return nil, err
		}
		all = append(all, at)
	}
	return placesFrom(parent, made, all), rows.Err()
}

// placed is an action that put an item somewhere: making it, or a move.
type placed struct{ time, action, folder, detail string }

// placesFrom are the folders an item has been in, from the one it is in, when
// it was made and what put it where, the latest first.
func placesFrom(parent sql.NullString, made string, all []placed) []held {
	var places []held
	until, left := "", ""
	add := func(folder, from string) {
		if folder != "" {
			places = append(places, held{Folder: folder, From: from, Until: until})
		}
	}
	for first, at := range all {
		from, folder := "", at.folder
		if at.action == "move" {
			from, folder = foldersMoved(at.detail, folder)
		}
		if first == 0 && parent.Valid && parent.String != folder {
			add(parent.String, at.time)
		}
		add(folder, at.time)
		until, left = at.time, from
		if at.action == "create" {
			// Before it was made it was nowhere.
			made, left = at.time, ""
			break
		}
	}
	switch {
	case until == "":
		// Nothing is told of where it has been: it is where it was made.
		add(parent.String, made)
	case left != "":
		add(left, made)
	}
	return places
}

// foldersMoved are the folders a move names: the one it took its item out of
// and the one it put it in, that being the one given where it names none.
func foldersMoved(detail, given string) (from, to string) {
	type folder struct {
		DriveItem struct {
			Name string `json:"name"`
		} `json:"driveItem"`
	}
	var told struct {
		Removed []folder `json:"removedParents"`
		Added   []folder `json:"addedParents"`
	}
	if to = given; json.Unmarshal([]byte(detail), &told) != nil {
		return "", to
	}
	if len(told.Added) > 0 {
		to = strings.TrimPrefix(told.Added[0].DriveItem.Name, "items/")
	}
	if len(told.Removed) > 0 {
		from = strings.TrimPrefix(told.Removed[0].DriveItem.Name, "items/")
	}
	return from, to
}
