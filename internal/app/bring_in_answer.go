package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// A bringing in as its windows read it (contracts/bring-in-wire.json).

// saysBringIn is a kept reason in its reader's language, and by its words' name for a screen that has them.
func saysBringIn(kept, language string) (*bringInSaid, error) {
	if kept == "" {
		return nil, nil
	}
	said, err := readKept[keptBringInSaid](kept)
	if err != nil {
		return nil, err
	}
	return saidOfBringIn(said, language), nil
}

func saidOfBringIn(said keptBringInSaid, language string) *bringInSaid {
	return &bringInSaid{Code: said.Code, Means: said.Why.Means, Of: said.Why.Of, Text: said.Why.In(language)}
}

// answers reads one for its person. While they are asked, each part says where
// it would go by itself; full has what came in shut counted too.
func (host *bringInHost) answers(ctx context.Context, by account.Identity, bring storedBringIn, parts []storedBringInPart, language string, full bool) (bringIn, error) {
	answer := bringIn{ID: bring.ID, State: bring.State, Roles: []bringin.Role{}, Earlier: []bringInEarlier{}, Parts: []bringInPart{}}
	source, err := host.source(bring)
	if err != nil {
		// dropped read: only whether it is of Leafen's list; sealed with a key this server lost, the rest is said all the same
		host.app.Logger().Warn("where an import is from couldn't be opened", "bringIn", bring.ID, "error", err)
	}
	answer.From = bringInFrom{File: source.File != "" || bring.FromOrigin == "", Listed: source.Listed}
	answer.From.Host, answer.From.Secure = bring.cameFrom()
	if answer.Failure, err = saysBringIn(bring.FailureJSON, language); err != nil {
		return answer, err
	}
	if task := host.tasks.of(bringInFileTask(bring.ID)); task != nil && task.size.Load() > 0 {
		answer.File = &bringInFile{Got: task.got.Load(), Size: task.size.Load()}
	}
	_, answer.Packing = host.packing.Load(bring.ID)
	if bring.AboutJSON == "" {
		return answer, nil
	}
	about, err := readKept[bringin.About](bring.AboutJSON)
	if err != nil {
		return answer, err
	}
	answer.About = &about
	if bring.State == bringInAsking {
		if bring.BeforeJSON != "" {
			before, err := readKept[bringin.About](bring.BeforeJSON)
			if err != nil {
				return answer, err
			}
			answer.Before = &before
		}
		if answer.ReviewedInstead, err = host.saysReviewedInstead(about, language); err != nil {
			return answer, err
		}
	}
	if bring.ShareID != "" {
		if err := host.app.DB().NewQuery(`SELECT [[id]],[[ended]] AS [[at]] FROM {{leafen_bring_ins}} WHERE [[owner]]={:owner} AND [[share_id]]={:share}
				AND [[state]]='done' AND [[id]]!={:id} ORDER BY [[ended]] DESC LIMIT 10`).
			Bind(dbx.Params{"owner": bring.Owner, "share": bring.ShareID, "id": bring.ID}).All(&answer.Earlier); err != nil {
			return answer, err
		}
	}
	entries := []*reviewedEntry{}
	for _, said := range about.Parts {
		at := slices.IndexFunc(parts, func(part storedBringInPart) bool { return part.N == said.N })
		part := storedBringInPart{Kind: said.Kind, Version: said.Version, State: bringInPartNew}
		switch {
		case at < 0:
		case bring.State != bringInAsking && bring.State != bringInReading:
			part = parts[at]
		case parts[at].Kind == said.Kind:
			// Chosen before its link gave something else: only where it was to go stands.
			part.Place = parts[at].Place
		}
		each, err := host.answersPart(ctx, bringInAsked{by, bring, language, full}, said, part)
		if err != nil {
			return answer, err
		}
		answer.Parts = append(answer.Parts, each.bringInPart)
		answer.Shut += each.shut
		entries = append(entries, each.entry)
	}
	answer.ReviewedTitle, answer.Roles = reviewedTitle(entries, language), rolesToShow(about.Roles, entries, language)
	return answer, nil
}

// bringInAsked is who reads a bringing in, and how.
type bringInAsked struct {
	by       account.Identity
	bring    storedBringIn
	language string
	full     bool
}

type bringInPartAnswered struct {
	bringInPart
	shut int
	// entry is what Leafen's list has of it, nil for one that wasn't reviewed.
	entry *reviewedEntry
}

func (host *bringInHost) answersPart(ctx context.Context, asked bringInAsked, said bringin.Part, part storedBringInPart) (bringInPartAnswered, error) {
	by, bring, language, full := asked.by, asked.bring, asked.language, asked.full
	kind := host.kind(said.Kind)
	answer := bringInPartAnswered{bringInPart: bringInPart{N: said.N, Kind: said.Kind, Title: said.Title, Holds: said.Holds, Placed: kind.Placed, State: part.State,
		Needs: []bringin.Need{}, WaitsAdministrator: kind.Administrator, Done: part.Done, Total: part.Total, LeftOut: []bringin.LeftOut{}}}
	var err error
	if answer.Failure, err = saysBringIn(part.FailureJSON, language); err != nil {
		return answer, err
	}
	if answer.Reviewed, answer.entry, err = host.saysReviewed(said, part, language); err != nil {
		return answer, err
	}
	if answer.entry != nil {
		said.Needs = answer.entry.Needs
	}
	switch part.State {
	case bringInPartNew:
		if !kind.Known || !kind.reads(said.Version) {
			answer.State = bringInPartUnknown
			answer.Failure = saidOfBringIn(bringInFailure(bringInUnknown{needs: said.NeedsLeafen}), language)
			return answer, nil
		}
		if answer.Needs, err = host.lacks(ctx, kind, said); err != nil {
			if !errors.As(err, new(bringInUnknown)) {
				return answer, err
			}
			answer.State, answer.Needs = bringInPartUnknown, []bringin.Need{}
			answer.Failure = saidOfBringIn(bringInFailure(bringInUnknown{needs: said.NeedsLeafen}), language)
			return answer, nil
		}
		if len(answer.Needs) > 0 {
			answer.State = bringInPartNeeds
		}
		if full && kind.On && kind.Placed {
			places, err := kind.Service.Places(ctx, by, said.Kind, "")
			if err != nil {
				return answer, err
			}
			if at := slices.IndexFunc(places, func(place bringin.Place) bool { return place.ID == part.Place }); at >= 0 {
				answer.Place = &places[at]
			} else if part.Place == "" && len(places) > 0 {
				answer.Place = &places[0]
			}
		}
	case bringInPartWaiting:
		waits, err := readKept[bringInWaits](part.WaitsJSON)
		if err != nil {
			return answer, err
		}
		if waits.Need != nil {
			answer.Needs = []bringin.Need{*waits.Need}
		}
		answer.WaitsAdministrator = answer.WaitsAdministrator || waits.Administrator
	case bringInPartUndone, bringInPartLeft:
		// Put away, all but what had to stay (undoes).
		if part.BroughtJSON != "" {
			stays, err := part.brought()
			if err != nil {
				return answer, err
			}
			answer.LeftOut = append(answer.LeftOut, stays.LeftOut...)
		}
	case bringInPartIn:
		brought, err := part.brought()
		if err != nil {
			return answer, err
		}
		answer.Opens = brought.Opens
		answer.LeftOut, answer.Unsaid = append(answer.LeftOut, brought.LeftOut...), brought.Unsaid
		if full && kind.On && bring.State == bringInDone {
			held, err := kind.Service.Held(ctx, by, bring.ID, brought)
			if err != nil {
				// dropped read: how many are shut only; what is in is said all the same, and the window of what is shut says why it can't be read
				host.app.Logger().Warn("what an import keeps shut couldn't be counted", "bringIn", bring.ID, "part", part.N, "error", err)
			}
			for _, thing := range held {
				if thing.State == bringin.HeldShut {
					answer.shut += max(thing.Same, 1)
				}
			}
		}
	}
	if answer.Place == nil && part.Place != "" {
		answer.Place = &bringin.Place{ID: part.Place}
	}
	return answer, nil
}

// saysReviewed is what Leafen's list says of a part: before its bytes are here,
// by the digest its file claims — one that isn't theirs is refused as they are
// counted, and brings nothing in —, and from then on by the count.
func (host *bringInHost) saysReviewed(said bringin.Part, part storedBringInPart, language string) (*reviewedShare, *reviewedEntry, error) {
	entry, revoked, err := host.reviewedAs(said, part)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case entry != nil:
		return &reviewedShare{ID: entry.ID, Title: inLanguage(entry.Title, language), Version: entry.Version, Maker: entry.Maker}, entry, nil
	case revoked != nil:
		return &reviewedShare{ID: part.ReviewedID, Version: part.ReviewedVersion, Revoked: &reviewedTakenBack{Why: inLanguage(revoked, language), At: part.RevokedAt}}, nil, nil
	}
	return nil, nil, nil
}

// reviewedAs is a part's entry in Leafen's list, by its bytes as they were
// counted here, or as its file claims them before they came.
func (host *bringInHost) reviewedAs(said bringin.Part, part storedBringInPart) (*reviewedEntry, map[string]string, error) {
	sha256, version := part.SHA256, part.Version
	if sha256 == "" {
		sha256 = said.SHA256
	}
	return host.reviewed(said.Kind, version, sha256, said.Bytes)
}

// needs are what a part can't come in without: what Leafen's list says of one
// it reviewed, by the list's names, else what its file says.
func (host *bringInHost) needs(said bringin.Part, part storedBringInPart) []bringin.Need {
	entry, _, err := host.reviewedAs(said, part)
	if err != nil {
		// Whether it was isn't known: it goes on as one that wasn't.
		host.app.Logger().Warn("whether a part was reviewed couldn't be read", "bringIn", part.BringIn, "part", part.N, "error", err)
	}
	if entry == nil {
		return said.Needs
	}
	return entry.Needs
}

// reviewedTitle is what Leafen's list calls all of a file, "" unless each of its
// parts is of the same entry.
func reviewedTitle(entries []*reviewedEntry, language string) string {
	if len(entries) == 0 || slices.ContainsFunc(entries, func(entry *reviewedEntry) bool { return entry == nil || entry.ID != entries[0].ID }) {
		return ""
	}
	if len(entries) == 1 {
		return inLanguage(entries[0].Title, language)
	}
	return inLanguage(entries[0].Whole, language)
}

// rolesToShow are the roles a file asks for by the names its window shows: by
// Leafen's list's where a part it reviewed has the role, by all of them where
// they call it otherwise. One the list doesn't have goes by the file's own
// name, and isn't shown at all where every part was reviewed: it would stand
// beside the review as if it were of it.
func rolesToShow(said []bringin.Role, entries []*reviewedEntry, language string) []bringin.Role {
	roles, all := []bringin.Role{}, !slices.Contains(entries, nil)
	for _, role := range said {
		names := []string{}
		for _, entry := range entries {
			if entry == nil {
				continue
			}
			if name := inLanguage(entry.Roles[role.ID], language); name != "" && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			role.Name = strings.Join(names, " · ")
		} else if all {
			continue
		}
		roles = append(roles, role)
	}
	return roles
}

// saysReviewedInstead is what Leafen's list has under the number a file goes by,
// where the file isn't that: nil for a file all of whose parts it reviewed.
func (host *bringInHost) saysReviewedInstead(about bringin.About, language string) (*reviewedShare, error) {
	entry, err := host.listed(about.Share)
	if err != nil || entry == nil {
		return nil, err
	}
	for _, part := range about.Parts {
		reviewed, _, err := host.reviewed(part.Kind, part.Version, part.SHA256, part.Bytes)
		if err != nil {
			return nil, err
		}
		if reviewed == nil {
			return &reviewedShare{ID: entry.ID, Title: inLanguage(entry.Title, language), Version: entry.Version, Maker: entry.Maker}, nil
		}
	}
	return nil, nil
}

// inLanguage is words in a language, else in English, else in any they are in.
func inLanguage(words map[string]string, language string) string {
	for _, each := range []string{language, "en"} {
		if words[each] != "" {
			return words[each]
		}
	}
	for _, each := range slices.Sorted(maps.Keys(words)) {
		return words[each]
	}
	return ""
}

// lacks are the needs of a part that aren't met here now.
func (host *bringInHost) lacks(ctx context.Context, kind bringInKind, said bringin.Part) ([]bringin.Need, error) {
	needs, lacks := said.Needs, []bringin.Need{}
	if !kind.On {
		needs = append([]bringin.Need{{Service: kind.Of}}, slices.DeleteFunc(slices.Clone(needs), func(need bringin.Need) bool { return need.Service == kind.Of })...)
	}
	for _, need := range needs {
		if met, err := host.met(ctx, need); err != nil {
			return nil, err
		} else if !met {
			lacks = append(lacks, need)
		}
	}
	return lacks, nil
}

// listBringIns are a person's, the latest first.
func listBringIns(app core.App, owner string) ([]string, error) {
	ids := []string{}
	// A file on its way among a workspace's pages is told once it is there (notion_bundle_held_fields.go).
	err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_bring_ins}} [[brought]] WHERE [[owner]]={:owner} AND NOT EXISTS (
			SELECT 1 FROM {{leafen_bundle_import_sources}} [[bundle]] JOIN {{leafen_bring_in_parts}} [[part]] ON [[part]].[[bring_in]]=[[bundle]].[[import_job_id]]
			WHERE [[bundle]].[[import_job_id]]=[[brought]].[[id]] AND json_valid([[part]].[[brought_json]])
				AND json_extract([[part]].[[brought_json]], '$.ref.workspace')=[[bundle]].[[staging_workspace_id]])
		ORDER BY [[created]] DESC,[[id]] LIMIT {:most}`).
		Bind(dbx.Params{"owner": owner, "most": bringInListWindow}).Column(&ids)
	return ids, err
}
