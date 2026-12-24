package v3

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/internal/searchengine"
)

// What a search of the drive finds: the index asked for what the person may
// see, narrowed by what else the query says.

// findText answers fullText contains: the items whose name, description or
// text hold the words, or the phrase a text in double quotes is, the best
// match first — in the folder the query lists, or else among those the
// person may find: their own, and what they see of others' — until there
// are as many as a listing takes; past that, or while the index hasn't read
// the last changes, the answer says the search is incomplete, in the API's own
// field for it. A list of apps' places, which asked says, finds what is in
// these alone.
func (api *API) findText(ctx context.Context, person member, asked *placeAsk) textFinder {
	return func(text string, in within) ([]string, bool, error) {
		index := api.searchIndex()
		if index == nil {
			return nil, false, nil
		}
		// A phrase's words of Korean are found side by side, a particle joined
		// to the last ("사과나무 심기" finds "사과나무 심기에").
		query := searchengine.Query{PhraseRule: searchengine.PhraseInRun}
		trimmed := strings.TrimSpace(text)
		if len(trimmed) > 1 && strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
			query.Phrases = []string{strings.Trim(trimmed, `"`)}
		} else {
			query.Words = strings.Fields(trimmed)
		}
		if len(query.Words) == 0 && len(query.Phrases) == 0 {
			return nil, false, nil
		}
		behind, err := api.catchUpTurn(ctx, time.Now().Add(catchUpWait))
		if err != nil {
			return nil, false, err
		}
		db := api.store.DB()
		seen, err := api.sightOf(ctx, db, person)
		if err != nil {
			return nil, false, err
		}
		folder := in.folder
		if folder == "" {
			folder = in.under
		}
		if places, err := asked.of(ctx, folder); err != nil {
			return nil, false, err
		} else if len(places) > 0 {
			seen = &sight{domains: "[]", drives: idsOfPlaces(places)}
		}
		// What the organization may find, where the query doesn't name a folder or the person's own.
		var discovered []string
		if in.folder == "" && !in.mine {
			if discovered, err = discoveredFolders(ctx, db, seen.domains); err != nil {
				return nil, false, err
			}
		}
		places := in.places(person, seen, discovered)
		if in.under != "" && in.folder == "" {
			if places, err = in.placesUnder(ctx, db); err != nil {
				return nil, false, err
			}
		}
		lists, more := make([][]string, 0, len(places)), false
		for _, place := range places {
			place.Words, place.Phrases, place.PhraseRule, place.Since, place.Until = query.Words, query.Phrases, query.PhraseRule, in.since, in.until
			place.Order, place.Limit = searchengine.Relevant, foundMost+1
			// One that read as far as a search goes found what it lists of
			// the first it read: the answer says the search is incomplete.
			hits, err := index.Find(ctx, place)
			if errors.Is(err, searchengine.ErrCut) {
				more = true
			} else if err != nil {
				return nil, false, err
			}
			if len(hits) > foundMost {
				hits, more = hits[:foundMost], true
			}
			ids := make([]string, len(hits))
			for at, hit := range hits {
				ids[at] = strings.TrimPrefix(hit.ID, alonePrefix)
			}
			lists = append(lists, ids)
		}
		// The index may be behind what someone may see now: what they may
		// find is asked of the drive.
		found, names, err := seen.among(ctx, db, person, inOrder(lists), in.folder, discovered)
		if err != nil {
			return nil, false, err
		}
		if len(lists) > 1 {
			found = byName(query, found, names)
		}
		if len(found) > foundMost {
			found, more = found[:foundMost], true
		}
		return found, behind || more, nil
	}
}

// within is what the rest of a query says of every item it selects, which
// the index narrows a search by, so the items it lists at most (foundMost)
// are among those asked for: without it a common word's newest thousands
// would fill the list and the few of an older month, or of a kind, be missed.
type within struct {
	folder       string
	since, until time.Time // when the item last changed: from since, before until
	kinds        []string  // one of these MIME types
	mine         bool      // the person's own alone
	under        string    // a folder they are in at any depth
}

// kindsMost is how many kinds a search asks the index for one by one; a
// query of more narrows what was found instead.
const kindsMost = 6

// places are the questions the index is asked: each of the folder's items,
// the person's own, what they see of others', and what the organization may
// find, in the folders discovered and shared on its own, of each kind.
func (in within) places(person member, seen *sight, discovered []string) []searchengine.Query {
	var all, alone []searchengine.Query
	switch {
	case in.folder != "":
		all = append(all, searchengine.Query{Labels: []string{folderLabel(in.folder)}})
	default:
		all = append(all, searchengine.Query{Labels: []string{ownerLabel(person.UserID)}})
		if in.mine {
			break
		}
		shared, items := seen.scopes()
		for _, id := range discovered {
			shared = append(shared, folderScope(id))
		}
		for _, scopes := range inTurns(shared, scopesMost) {
			all = append(all, searchengine.Query{Scopes: scopes})
		}
		// An item shared on its own has a second entry, which holds no kind.
		for _, scopes := range inTurns(items, scopesMost) {
			alone = append(alone, searchengine.Query{Scopes: scopes})
		}
		var domains []string
		_ = json.Unmarshal([]byte(seen.domains), &domains)
		for _, domain := range domains {
			alone = append(alone, searchengine.Query{Labels: []string{foundLabel(domain)}})
		}
	}
	return append(in.ofKinds(all), alone...)
}

// placesUnder are the questions for what is in a folder at any depth: each
// folder of it, or, in a shared drive, whose items stand in the index under
// the drive, the whole drive. Which of them the person may see, and which
// are in the folder, is asked of what is found.
func (in within) placesUnder(ctx context.Context, q querier) ([]searchengine.Query, error) {
	drive, err := idsOf(ctx, q, `SELECT drive_id FROM files WHERE id = ? AND drive_id IS NOT NULL`, in.under)
	if err != nil {
		return nil, err
	}
	if len(drive) > 0 {
		return in.ofKinds([]searchengine.Query{{Scopes: []string{driveScope(drive[0])}}}), nil
	}
	folders, err := idsOf(ctx, q, foldersDown, in.under)
	if err != nil {
		return nil, err
	}
	for at, id := range folders {
		folders[at] = folderScope(id)
	}
	var all []searchengine.Query
	for _, scopes := range inTurns(folders, scopesMost) {
		all = append(all, searchengine.Query{Scopes: scopes})
	}
	return in.ofKinds(all), nil
}

// ofKinds asks each place for each of the query's kinds, where they are few.
func (in within) ofKinds(all []searchengine.Query) []searchengine.Query {
	if len(in.kinds) == 0 || len(in.kinds) > kindsMost {
		return all
	}
	var places []searchengine.Query
	for _, place := range all {
		for _, kind := range in.kinds {
			place.Labels = append(place.Labels[:len(place.Labels):len(place.Labels)], kindLabel(kind))
			places = append(places, place)
			place.Labels = place.Labels[:len(place.Labels)-1]
		}
	}
	return places
}

// foundMost is how many items one search finds at most, and scopesMost how
// many places one question to the index names.
const (
	foundMost  = 5000
	scopesMost = 500
)

// scopes are the places others' items the person sees are in, and apart
// from them the items shared on their own.
func (seen *sight) scopes() (scopes, items []string) {
	for _, id := range seen.drives {
		scopes = append(scopes, driveScope(id))
	}
	for _, id := range seen.folders {
		scopes = append(scopes, folderScope(id))
	}
	for _, id := range seen.items {
		items = append(items, itemScope(id))
	}
	for _, id := range seen.beside {
		scopes = append(scopes, folderScope(id))
	}
	return scopes, items
}

// among keeps the items the person may find now, in their order, with their
// names: in the folder, when there is one.
func (seen *sight) among(ctx context.Context, q querier, person member, ids []string, folder string, discovered []string) ([]string, map[string]string, error) {
	me, names := person.UserID, map[string]string{}
	in := func(sets ...[]string) map[string]bool {
		all := map[string]bool{}
		for _, set := range sets {
			for _, id := range set {
				all[id] = true
			}
		}
		return all
	}
	drives, folders, items := in(seen.drives), in(seen.folders, discovered), in(seen.items)
	rows, err := q.QueryContext(ctx, `SELECT f.id, f.name, f.parent_id, COALESCE(f.owner_id, ''), COALESCE(f.drive_id, ''),
		EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = f.id AND `+foundByAll+`)
		FROM json_each(?) j CROSS JOIN files f ON f.id = j.value WHERE f.parent_id IS NOT NULL`, seen.domains, Now(), listed(ids))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, parent, owner, drive string
		var found bool
		if err := rows.Scan(&id, &name, &parent, &owner, &drive, &found); err != nil {
			return nil, nil, err
		}
		if folder != "" && parent == folder || folder == "" && (owner == me || drives[drive] || folders[parent] || items[id] || found) {
			names[id] = name
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	found := ids[:0]
	for _, id := range ids {
		if _, kept := names[id]; kept {
			found = append(found, id)
		}
	}
	return found, names, nil
}

// byName puts those holding the search's words in their names first, the
// best of them first, as the index does within one place.
func byName(query searchengine.Query, found []string, names map[string]string) []string {
	ranking := searchengine.NewRanking(query)
	for _, id := range found {
		ranking.Add(searchengine.Field{Text: searchengine.Fold(names[id]), Weight: 1})
	}
	ranked := make([]string, 0, len(found))
	for _, at := range ranking.Order() {
		ranked = append(ranked, found[at])
	}
	return ranked
}

// inTurns cuts a list into ones of at most so many.
func inTurns(all []string, most int) [][]string {
	var turns [][]string
	for len(all) > 0 {
		turn := all[:min(len(all), most)]
		turns, all = append(turns, turn), all[len(turn):]
	}
	return turns
}

// inOrder puts the matches of several places together, the best of each
// first, then the next of each: each place's are in their own order, and the
// index gives no measure to set one place's beside another's.
func inOrder(lists [][]string) []string {
	var all []string
	known := map[string]bool{}
	for at, left := 0, true; left; at++ {
		left = false
		for _, list := range lists {
			if at >= len(list) {
				continue
			}
			left = true
			if !known[list[at]] {
				known[list[at]] = true
				all = append(all, list[at])
			}
		}
	}
	return all
}
