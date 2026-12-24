package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Whom a list's item is given to and what they hear of it. An item is on the
// activity of someone it was given to only if they could open its list then:
// one who couldn't hears nothing, not even its name, and one given the list
// later isn't told of what was given before. While it is theirs they hear of
// what changes in it, unless they chose what to hear.

const (
	assignedKey = "list:"
	updatedKey  = "listupdate:"
	toldOfItem  = `SELECT EXISTS (SELECT 1 FROM activity WHERE user = ? AND key = ? AND key != '')`
)

// NoteAssigned puts an item someone was named in (an assignee, a person in a
// column that tells them) on their activity, if they may open its list.
func (w *Writer) NoteAssigned(person string, actor int64, file File, item string, at time.Time) error {
	user, err := w.UserNumber(person)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if opens, err := w.OpensFile(user, file.PK); err != nil || !opens {
		return err
	}
	detail, err := json.Marshal(map[string]string{"list": file.ID, "item": item})
	if err != nil {
		return err
	}
	return w.putActivity(user, Activity{Key: assignedKey + item, Kind: ActivityListItem, Actor: actor, Detail: string(detail), At: at.UnixMicro()})
}

// ToldOfItem says whether someone was told that an item is theirs, as this
// write leaves it.
func (w *Writer) ToldOfItem(user int64, item string) (bool, error) {
	var told bool
	err := w.row(toldOfItem, user, assignedKey+item).Scan(&told)
	return told, err
}

// ToldOfItem says whether someone was told that an item is theirs.
func (store *Store) ToldOfItem(ctx context.Context, user int64, item string) (bool, error) {
	var told bool
	err := store.db.QueryRowContext(ctx, toldOfItem, user, assignedKey+item).Scan(&told)
	return told, err
}

// NoteUnassigned takes an item that is no longer someone's off their
// activity; whether it was there.
func (w *Writer) NoteUnassigned(user int64, item string) (bool, error) {
	result, err := w.exec(`DELETE FROM activity WHERE user = ? AND key = ? AND key != ''`, user, assignedKey+item)
	if err != nil {
		return false, err
	}
	gone, err := result.RowsAffected()
	if gone > 0 {
		w.noticeTo(user)
	}
	return gone > 0, err
}
