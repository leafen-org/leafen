package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// How what a link shares stands now, asked of its services each time someone
// takes by it and again while they take (bringin.Service's Stands): whether
// its maker may share it still, whether anyone on the web sees it, whether
// less of it may be had than before, and whether it changed. It is read anew
// each time, so what is closed or taken off the web is given no more from
// that moment.

// takeStanding is how a link's things stand together.
type takeStanding struct {
	// Public says anyone on the web sees each of them, as what goes; Follows
	// that each is of a kind a link may give as it is now.
	Public, Follows bool
	// Reach and Mark change as any one thing's does (bringin.Standing).
	Reach, Mark string
	// Stopped is why the link gives nothing now, nil while it may. Refused is
	// that a service says its maker may not share one of them, or it is gone,
	// rather than that the maker's account or the service is away for now.
	Stopped *takeLinkSaid
	Refused bool
}

// askTakeStanding is how things stand to someone who shares them. A
// *bringin.Refusal is a service's no.
func askTakeStanding(ctx context.Context, by account.Identity, things []bringin.Thing) (takeStanding, error) {
	standing := takeStanding{Public: true, Follows: true}
	reaches, marks := []string{}, []string{}
	for _, thing := range things {
		filler, known := bringInOf(thing.Kind)
		if !known {
			return takeStanding{}, refuse(errTakeLinkInvalid, "%.80q isn't a kind this server shares", thing.Kind)
		}
		if !filler.On {
			return takeStanding{}, refuse(errTakeServiceOff, "%s is turned off on this server", filler.Name)
		}
		one, err := filler.Stands(ctx, by, thing)
		if err != nil {
			return takeStanding{}, err
		}
		standing.Follows = standing.Follows && filler.Kind.Follows
		standing.Public = standing.Public && one.Public && filler.Kind.Follows
		reaches, marks = append(reaches, one.Reach), append(marks, one.Mark)
	}
	standing.Reach, standing.Mark = takeMarksTogether(reaches), takeMarksTogether(marks)
	return standing, nil
}

// errTakeServiceOff is a thing whose service is turned off, which
// errTakeLinkInvalid says too as a link is made.
var errTakeServiceOff = fmt.Errorf("%w: its service is off", errTakeLinkInvalid)

func takeMarksTogether(marks []string) string {
	if !slices.ContainsFunc(marks, func(mark string) bool { return mark != "" }) {
		return ""
	}
	joined, _ := json.Marshal(marks)
	digest := sha256.Sum256(joined)
	return hex.EncodeToString(digest[:])
}

// takeLinkStandingOf is how a link stands. What couldn't be read is an error,
// never a no.
func takeLinkStandingOf(ctx context.Context, app core.App, link storedTakeLink) (takeStanding, error) {
	if acts, err := accountMayAct(app, link.Owner); err != nil {
		return takeStanding{}, err
	} else if !acts {
		return takeStanding{Stopped: &takeLinkSaid{Code: errorCodeTakeLinkFailed, Ko: "만든 사람의 계정을 쓸 수 없어 멈췄습니다.", En: "It stopped, as its maker’s account can’t be used."}}, nil
	}
	things, err := link.things()
	if err != nil {
		return takeStanding{}, err
	}
	by, err := takeLinkIdentity(app, link.Owner)
	if err != nil {
		return takeStanding{}, err
	}
	standing, err := askTakeStanding(ctx, by, things)
	var refusal *bringin.Refusal
	switch {
	case errors.As(err, &refusal):
		said := takeLinkFailure(err)
		return takeStanding{Stopped: &said, Refused: true}, nil
	case errors.Is(err, errTakeLinkInvalid):
		return takeStanding{Stopped: &takeLinkSaid{Code: errorCodeTakeLinkFailed, Ko: "이 서비스가 꺼져 있어 멈췄습니다. 서버 관리자가 켜면 이어집니다.",
			En: "It stopped, as this service is turned off. It goes on once the server’s administrator turns it on."}}, nil
	case err != nil:
		return takeStanding{}, err
	}
	if link.Follows == takeLinkWithSite && !standing.Public {
		// It never goes back to what its maker sees by itself: more would go than was on the web.
		said := takeLinkUnpublished(link.Title)
		standing.Stopped = &said
	}
	return standing, nil
}

func takeLinkUnpublished(title string) takeLinkSaid {
	return takeLinkSaid{Code: errorCodeTakeLinkUnpublished,
		Ko: fmt.Sprintf("‘%s’의 게시를 꺼서 멈췄습니다. 다시 게시하면 이어집니다.", title),
		En: fmt.Sprintf("It stopped, as “%s” isn’t published any more. It goes on once it is published again.", title)}
}

// followTakeLinkSite has a link of what is on the web by now give what the
// web shows: nothing goes then that anyone couldn't see. What was made of
// what its maker sees goes at once, and what is being made of it is none of
// the link's by the time it is: one that follows is made as it is asked for,
// and stands as made meanwhile, not as waiting for that.
func followTakeLinkSite(app core.App, link storedTakeLink, standing takeStanding) (storedTakeLink, error) {
	if link.Follows == takeLinkWithSite || !standing.Public || standing.Stopped != nil {
		return link, nil
	}
	if err := keepTakeLinkWithSite(app, link); err != nil {
		return link, err
	}
	return loadStandingTakeLink(app, link.ID)
}

// keepTakeLinkWithSite is that change of a link, by itself or in one under
// way: what the link gave leaves the disk once it is kept.
func keepTakeLinkWithSite(app core.App, link storedTakeLink) error {
	return app.RunInTransaction(func(txApp core.App) error {
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_take_links}} SET [[follows]]='site',[[file_key]]='',[[file_bytes]]=0,[[file_sha256]]='',[[mark]]='',[[reach]]='',
				[[state]]=CASE [[state]] WHEN 'packing' THEN 'on' ELSE [[state]] END,[[updated]]={:now} WHERE [[id]]={:id} AND [[follows]]={:follows}`).
			Bind(dbx.Params{"id": link.ID, "follows": link.Follows, "now": time.Now().UnixMilli()}).Execute(); err != nil {
			return err
		}
		files, err := forgetTakeLinkKept(txApp, link.ID)
		if err != nil {
			return err
		}
		txApp.TxInfo().OnComplete(func(failed error) error {
			if failed == nil {
				removeTakeLinkFiles(app, append(files, link.FileKey)...)
			}
			return nil
		})
		return nil
	})
}

// loadStandingTakeLink is a link by its ID, whoever's it is.
func loadStandingTakeLink(app core.App, id string) (storedTakeLink, error) {
	link := storedTakeLink{}
	found, err := queryOne(app.DB().NewQuery(`SELECT `+takeLinkColumns+` FROM {{leafen_take_links}} WHERE [[id]]={:id} AND [[state]]!='off'`).
		Bind(dbx.Params{"id": id}), &link)
	if err == nil && !found {
		err = errTakeLinkGone
	}
	return link, err
}

// takeLinkRoleOf is how a link keeps whose role is whose: by a digest of its
// ID and theirs, which says nothing outside it, or once their account is gone.
func takeLinkRoleOf(linkID, userID string) string {
	digest := sha256.Sum256([]byte(linkID + "\x00" + userID))
	return hex.EncodeToString(digest[:16])
}

// takeRolesGiven gives each person the role they go as: the one the link knows
// them by, or — someone new in what it shares — the next, numbers never being
// used again.
type takeRolesGiven struct {
	linkID string
	// named are the link's roles so far, and of whose each is (takeLinkRoleOf).
	named []bringin.Role
	of    map[string]string
	// given are those that went into this file.
	given map[string]bool
	// offered names someone new by where they are in it, asked once; unnamed
	// what they are called where that isn't known.
	offered func() map[string]string
	unnamed string
	called  map[string]string
}

func (roles *takeRolesGiven) role(userID string) string {
	if userID == "" {
		return ""
	}
	key := takeLinkRoleOf(roles.linkID, userID)
	if id, known := roles.of[key]; known {
		roles.given[id] = true
		return id
	}
	if len(roles.named) >= bringin.RolesMost {
		// Past that they are in it with no role of theirs.
		return ""
	}
	if roles.called == nil {
		roles.called = roles.offered()
	}
	taken := map[string]bool{}
	for _, role := range roles.named {
		taken[role.Name] = true
	}
	name := strings.TrimSpace(roles.called[userID])
	if name == "" {
		name = fmt.Sprintf(roles.unnamed, len(roles.named)+1)
	}
	role := bringin.Role{ID: takeRoleID(len(roles.named)), Name: unusedTakeRoleName(name, taken)}
	roles.named, roles.of[key], roles.given[role.ID] = append(roles.named, role), role.ID, true
	return role.ID
}

// used are the roles that went into the file, in their order.
func (roles *takeRolesGiven) used() []bringin.Role {
	used := []bringin.Role{}
	for _, role := range roles.named {
		if roles.given[role.ID] {
			used = append(used, role)
		}
	}
	return used
}
