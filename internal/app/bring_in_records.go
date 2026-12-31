package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// A bringing in as it is kept: one line for the whole, one for each part the
// person was asked of. All that goes on through a start is in them.

// A part chosen is still to be looked through; one running was, and is on its way in or, once
// its bringing in is over or it has a failure, on its way to where it ends.

type storedBringIn struct {
	ID          string       `db:"id"`
	Owner       string       `db:"owner"`
	JobID       string       `db:"job_id"`
	FromOrigin  string       `db:"from_origin"`
	LinkCipher  string       `db:"link_cipher"`
	ShareID     string       `db:"share_id"`
	AboutJSON   string       `db:"about_json"`
	BeforeJSON  string       `db:"before_json"`
	State       bringInState `db:"state"`
	PeopleJSON  string       `db:"people_json"`
	FileKey     string       `db:"file_key"`
	FileSHA256  string       `db:"file_sha256"`
	FailureJSON string       `db:"failure_json"`
	Created     int64        `db:"created"`
	Updated     int64        `db:"updated"`
	Ended       int64        `db:"ended"`
}

// cameFrom is the server whose link brought it, its name and port, and
// whether its address is an https one: "" for a file its person had.
func (bring storedBringIn) cameFrom() (string, bool) {
	from, err := url.Parse(bring.FromOrigin)
	if err != nil {
		return "", false
	}
	return from.Host, from.Scheme == "https"
}

type storedBringInPart struct {
	BringIn         string           `db:"bring_in"`
	N               int              `db:"n"`
	Kind            string           `db:"kind"`
	Version         int              `db:"version"`
	SHA256          string           `db:"sha256"`
	Place           string           `db:"place"`
	TakeJSON        string           `db:"take_json"`
	State           bringInPartState `db:"state"`
	WaitsJSON       string           `db:"waits_json"`
	TurnState       string           `db:"turn_state"`
	BroughtJSON     string           `db:"brought_json"`
	FailureJSON     string           `db:"failure_json"`
	Done            int              `db:"done"`
	Total           int              `db:"total"`
	ReviewedID      string           `db:"reviewed_id"`
	ReviewedVersion string           `db:"reviewed_version"`
	OpenedAt        int64            `db:"opened_at"`
	RevokedAt       int64            `db:"revoked_at"`
}

// keptBringInSaid is a reason as it is kept, for a screen to say in its reader's language.
type keptBringInSaid struct {
	Code string     `json:"code"`
	Why  meant.Line `json:"why"`
}

// bringInWaits is what a part waits for, and since when.
type bringInWaits struct {
	Need          *bringin.Need `json:"need,omitempty"`
	Administrator bool          `json:"administrator,omitzero"`
	Since         int64         `json:"since"`
	Asked         int64         `json:"asked,omitzero"`
}

// bringInTurnState is where a part is between its turns: whether it was looked
// through, what its service gave last, and what was found in it that wasn't said.
type bringInTurnState struct {
	Looked bool              `json:"looked,omitzero"`
	State  json.RawMessage   `json:"state,omitempty"`
	Unsaid *bringin.Contents `json:"unsaid,omitempty"`
}

func loadBringIn(app core.App, id string) (storedBringIn, []storedBringInPart, error) {
	bring, parts := storedBringIn{}, []storedBringInPart{}
	if err := app.DB().NewQuery(`SELECT [[id]],[[owner]],[[job_id]],[[from_origin]],[[link_cipher]],[[share_id]],[[about_json]],[[before_json]],[[state]],[[people_json]],
			[[file_key]],[[file_sha256]],[[failure_json]],[[created]],[[updated]],[[ended]] FROM {{leafen_bring_ins}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": id}).One(&bring); err != nil {
		return bring, nil, err
	}
	err := app.DB().NewQuery(`SELECT [[bring_in]],[[n]],[[kind]],[[version]],[[sha256]],[[place]],[[take_json]],[[state]],[[waits_json]],[[turn_state]],[[brought_json]],
			[[failure_json]],[[done]],[[total]],[[reviewed_id]],[[reviewed_version]],[[opened_at]],[[revoked_at]]
		FROM {{leafen_bring_in_parts}} WHERE [[bring_in]]={:id} ORDER BY [[n]]`).Bind(dbx.Params{"id": id}).All(&parts)
	return bring, parts, err
}

// anyBringIn is one by its ID, whoever's it is.
func anyBringIn(app core.App, id string) (storedBringIn, []storedBringInPart, error) {
	bring, parts, err := loadBringIn(app, id)
	if errors.Is(err, sql.ErrNoRows) {
		return bring, nil, errBringInNotFound
	}
	return bring, parts, err
}

// readKept reads JSON this server wrote itself, "" for nothing kept.
func readKept[T any](kept string) (T, error) {
	var value T
	if kept == "" {
		return value, nil
	}
	return value, json.Unmarshal([]byte(kept), &value)
}

// brought is what the part became. One that never came to its end has no Ref at
// all, by which its service knows to find what it made of it by its name
// (bringin.Service.Undo): kept as JSON's null, it would be something.
func (part storedBringInPart) brought() (bringin.Brought, error) {
	brought, err := readKept[bringin.Brought](part.BroughtJSON)
	if string(brought.Ref) == "null" {
		brought.Ref = nil
	}
	return brought, err
}

// aboutPart is what a file says of its part n.
func aboutPart(about bringin.About, n int) (bringin.Part, bool) {
	for _, part := range about.Parts {
		if part.N == n {
			return part, true
		}
	}
	return bringin.Part{}, false
}

// moveBringIn writes what changed of a bringing in, as long as it is where it was
// found: a person may have given it up meanwhile. It says whether it was.
func moveBringIn(app core.App, bring storedBringIn, changed dbx.Params) (bool, error) {
	changed["updated"] = time.Now().UnixMilli()
	return changedOne(app.DB().Update(bringInsTable, changed, dbx.HashExp{"id": bring.ID, "state": bring.State}).Execute())
}

// keepBringInPart writes what changed of a part. What its service made is kept
// whatever became of the whole meanwhile, for it to be found again.
func keepBringInPart(app core.App, part storedBringInPart, changed dbx.Params) error {
	_, err := app.DB().Update(bringInPartsTable, changed, dbx.HashExp{"bring_in": part.BringIn, "n": part.N}).Execute()
	return err
}

func changedOne(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

func keptJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	return string(raw), err
}
