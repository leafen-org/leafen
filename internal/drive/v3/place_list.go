package v3

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
)

// Lists of apps' places. An app's file is in no list of a person's — their
// drive, what is shared with them, recent, a search —, only in one that asks
// for a place: what is in a folder there, at one depth or any (q's in parents
// and in ancestors), one place (corpora=drive with its driveId), or every
// place the person sees something of (corpora=leafenApps). An app's own list is
// always of its place.
//
// Which items these select is said in the list's own SQL (visibleInPlaces), by
// the same rules as placeRole, which every item is still asked: a page is cut
// of what shows, and the token of the next says nothing of what doesn't.

// appsCorpus is the corpora of every app's place the person sees something of.
const appsCorpus = "leafenApps"

// placeAsk finds the places a list is of, once it is known what folder it
// names, and remembers them.
type placeAsk struct {
	api         *API
	q           querier
	person      member
	every, read bool
	driveID     string
	places      []place
}

func (api *API) placeAsk(q querier, person member, values url.Values) *placeAsk {
	asked := &placeAsk{api: api, q: q, person: person, every: person.run != nil || values.Get("corpora") == appsCorpus}
	if values.Get("corpora") == "drive" {
		asked.driveID = values.Get("driveId")
	}
	return asked
}

// of are the places a list is of, by the folder it names, "" for none; none
// for a list that is of no place.
func (asked *placeAsk) of(ctx context.Context, folder string) ([]place, error) {
	if asked.read || asked.person.run == nil && asked.person.apps == nil {
		return asked.places, nil
	}
	asked.read = true
	drive := asked.driveID
	if !asked.every {
		if folder != "" {
			in, err := idsOf(ctx, asked.q, `SELECT drive_id FROM files WHERE id = ? AND drive_id IS NOT NULL`, folder)
			if err != nil {
				return nil, err
			}
			drive = strings.Join(in, "")
		}
		// Most lists are of no app's place, and are known to be by the one drive they name.
		if drive == "" {
			return nil, nil
		}
		if app, err := asked.api.appOf(ctx, asked.q, drive); err != nil || app == "" {
			return nil, ignoring(err, sql.ErrNoRows)
		}
	}
	all, err := asked.api.placesOf(ctx, asked.q, asked.person)
	if err != nil || asked.every {
		asked.places = all
		return asked.places, err
	}
	for _, one := range all {
		if one.id == drive {
			asked.places = []place{one}
		}
	}
	return asked.places, nil
}

// openInPlaces are the folders of some places given to a person or to everyone
// who uses the app, and every folder in these that doesn't keep its access to
// itself. It takes the person and the places.
const openInPlaces = `WITH RECURSIVE open(id) AS (
	SELECT v.file_id FROM place_viewers v JOIN files f ON f.id = v.file_id
		WHERE v.user_id IN (?, '') AND f.drive_id IN (SELECT value FROM json_each(?)) AND f.mime_type = '` + FolderType + `'
	UNION SELECT c.id FROM open JOIN files c INDEXED BY files_folders ON c.parent_id = open.id
		WHERE c.mime_type = '` + FolderType + `' AND c.inherited_permissions_disabled = 0)
	SELECT id FROM open`

// notWaiting is the condition for a file the app has put in its place, or
// that the person's own run waits for.
const notWaiting = `NOT EXISTS (SELECT 1 FROM place_files w WHERE w.file_id = f.id AND w.waiting = 1 AND (? = '' OR w.person_id <> ?))`

// visibleInPlaces is the condition for the items f of some places that show to
// whom the list is for. A guest's run lists less than it reads (roleOfRun): what
// this visit sent, and what the app wrote their link's open on, never the names
// of all the app keeps.
func (api *API) visibleInPlaces(ctx context.Context, q querier, person member, places []place) (string, []any, error) {
	if run := person.run; run != nil {
		if run.Guest == nil {
			return `(+f.drive_id = ? AND ` + notWaiting + `)`, []any{person.rootFolderID, run.Person, run.Person}, nil
		}
		return `(+f.drive_id = ? AND EXISTS (SELECT 1 FROM files g LEFT JOIN place_files w ON w.file_id = g.id WHERE g.id = f.id AND (
			w.visit <> '' AND w.visit = ? OR COALESCE(w.waiting, 0) = 0 AND g.trashed = 0 AND g.mime_type <> '` + FolderType + `'
				AND ? <> '' AND json_extract(g.app_properties, '$.` + openProperty + `') = ?)))`,
			[]any{person.rootFolderID, run.Guest.Visit, run.Guest.Open, run.Guest.Open}, nil
	}
	var managed, given []string
	for _, one := range places {
		if one.manages {
			managed = append(managed, one.id)
		} else {
			given = append(given, one.id)
		}
	}
	open, err := idsOf(ctx, q, openInPlaces, person.UserID, listed(given))
	if err != nil {
		return "", nil, err
	}
	return `(` + notWaiting + ` AND (+f.drive_id IN (SELECT value FROM json_each(?))
		OR +f.drive_id IN (SELECT value FROM json_each(?)) AND f.trashed = 0 AND (
			f.inherited_permissions_disabled = 0 AND f.parent_id IN (SELECT value FROM json_each(?))
			OR EXISTS (SELECT 1 FROM place_viewers v WHERE v.file_id = f.id AND v.user_id IN (?, '')))))`,
		[]any{"", "", listed(managed), listed(given), listed(open), person.UserID}, nil
}

// looseInPlace are what a person was given in an app's place in folders they
// don't see, which the place's top shows; nil for any other folder.
func (api *API) looseInPlace(ctx context.Context, q querier, person member, folder string) ([]string, error) {
	if person.run != nil || person.apps == nil {
		return nil, nil
	}
	places, err := api.placesOf(ctx, q, person)
	if err != nil {
		return nil, err
	}
	for _, one := range places {
		if one.id != folder || one.manages {
			continue
		}
		return idsOf(ctx, q, `SELECT f.id FROM place_viewers v JOIN files f ON f.id = v.file_id WHERE v.user_id IN (?, '') AND f.drive_id = ? AND f.trashed = 0
			AND f.parent_id IS NOT NULL AND f.parent_id <> f.drive_id AND f.parent_id NOT IN (`+openInPlaces+`)`,
			person.UserID, folder, person.UserID, listed([]string{folder}))
	}
	return nil, nil
}

// partsOfPlaces are the places a list of apps' places reads its items from,
// each by the index of the kind or time the list goes by.
func (list listing) partsOfPlaces(person member) []part {
	facts := list.q.facts
	var parts []part
	for _, one := range list.places {
		parts = append(parts, part{from: `FROM files f INDEXED BY ` + facts.index("files_drive") + state + ` WHERE f.drive_id = ?` + facts.trash(),
			args: []any{person.UserID, one.id}})
	}
	return parts
}

func idsOfPlaces(places []place) []string {
	ids := make([]string, len(places))
	for at, one := range places {
		ids[at] = one.id
	}
	return ids
}
