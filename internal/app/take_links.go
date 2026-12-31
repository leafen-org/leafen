package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// A take link lets other Leafens take what someone keeps here: a page, a
// workspace, a channel, files, an app, or several of them at once
// (internal/bringin). It gives what they were as its maker saw what would go,
// and nothing written since, unless they have it follow them; one of what is
// on the web gives what the web shows, as it is now (take_links_gift.go).
// Turned off, it gives nothing from that moment, a download on its way is
// cut, and its file leaves the disk; on again is another link.
//
// It stands as its maker stands: whoever may no longer share the thing, or
// whose account is closed, has their link give nothing until they may again
// (take_links_standing.go). Publishing a page to the web is apart from it,
// neither turning the other on.
//
// The token is found by its hash and kept sealed for its maker to copy again,
// as an invitation's code is (invitation_codes_at_rest.go).

var takeLinkTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

var (
	errTakeLinkInvalid = errors.New(errorCodeTakeLinkInvalid)
	// errTakeLinkGone is a link that gives nothing: turned off, never made,
	// of a thing deleted or no longer its maker's to share. Which of them it
	// is is told to no one but its maker.
	errTakeLinkGone = errors.New(errorCodeTakeLinkOff)
	errTakeLinkBusy = errors.New(errorCodeTakeLinkPacking)
	// errTakeLinkChanged is a link that doesn't give what a window showed any more.
	errTakeLinkChanged = errors.New(errorCodeTakeLinkChanged)
	// errTakeLinkUnpublished is a link of what was on the web, whose file its
	// maker makes anew without saying it goes though it isn't any more.
	errTakeLinkUnpublished = errors.New(errorCodeTakeLinkUnpublished)
	// errTakeLinkNotFound is a link its maker has none of by that ID.
	errTakeLinkNotFound = errors.New(errorCodeTakeLinkNotFound)
)

type storedTakeLink struct {
	ID          string `db:"id"`
	Owner       string `db:"owner"`
	ShareID     string `db:"share_id"`
	TokenSealed string `db:"token_sealed"`
	ThingsJSON  string `db:"things_json"`
	RolesJSON   string `db:"roles_json"`
	Title       string `db:"title"`
	Words       string `db:"words"`
	ShapeOnly   bool   `db:"shape_only"`
	// Follows is what it gives as its things change (take_links_gift.go), and
	// RoleOfJSON which role each person is (takeLinkRoleOf).
	Follows    takeLinkFollows `db:"follows"`
	RoleOfJSON string          `db:"role_of_json"`
	State      takeLinkState   `db:"state"`
	// Failure is why its file wasn't made, with its words (takeLinkSaid).
	Failure   string `db:"error_code"`
	AboutJSON string `db:"about_json"`
	FileKey   string `db:"file_key"`
	FileBytes int64  `db:"file_bytes"`
	// FileSHA256 is what the file hashes to, and Reach and Mark how the things
	// stood just before it was begun, at MadeAt (takeStanding).
	FileSHA256 string `db:"file_sha256"`
	Reach      string `db:"reach"`
	Mark       string `db:"mark"`
	ToldAt     int64  `db:"told_at"`
	MadeAt     int64  `db:"made_at"`
	Created    int64  `db:"created"`
	Updated    int64  `db:"updated"`
}

const takeLinkColumns = `[[id]],[[owner]],[[share_id]],[[token_sealed]],[[things_json]],[[roles_json]],[[title]],[[words]],
	[[shape_only]],[[follows]],[[role_of_json]],[[state]],[[error_code]],[[about_json]],[[file_key]],[[file_bytes]],[[file_sha256]],[[reach]],[[mark]],
	[[told_at]],[[made_at]],[[created]],[[updated]]`

// takeLinkRole is a role with the person of this server's it stands for, as a
// service offers them: neither the file nor the link keeps whose it is.
type takeLinkRole struct {
	bringin.Role
	UserID string
}

func (link storedTakeLink) things() ([]bringin.Thing, error) {
	things := []bringin.Thing{}
	return things, json.Unmarshal([]byte(link.ThingsJSON), &things)
}

func (link storedTakeLink) roles() ([]bringin.Role, error) {
	roles := []bringin.Role{}
	return roles, json.Unmarshal([]byte(link.RolesJSON), &roles)
}

// newTakeLinkToken is a token no one guesses, 43 letters of base64url.
func newTakeLinkToken() string {
	random := make([]byte, 32)
	_, _ = rand.Read(random)
	return base64.RawURLEncoding.EncodeToString(random)
}

func takeLinkTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// loadTakeLink is one of a person's links by its ID; an ended one is none.
func loadTakeLink(app core.App, owner, id string) (storedTakeLink, error) {
	link := storedTakeLink{}
	err := app.DB().NewQuery(`SELECT ` + takeLinkColumns + ` FROM {{leafen_take_links}}
		WHERE [[id]]={:id} AND [[owner]]={:owner} AND [[state]]!='off'`).Bind(dbx.Params{"id": id, "owner": owner}).One(&link)
	if errors.Is(err, sql.ErrNoRows) {
		return link, errTakeLinkNotFound
	}
	return link, err
}

// loadTakeLinkByToken is the link a token opens.
func loadTakeLinkByToken(app core.App, token string) (storedTakeLink, error) {
	if !takeLinkTokenPattern.MatchString(token) {
		return storedTakeLink{}, errTakeLinkGone
	}
	link := storedTakeLink{}
	err := app.DB().NewQuery(`SELECT ` + takeLinkColumns + ` FROM {{leafen_take_links}}
		WHERE [[token_sha256]]={:hash} AND [[state]]!='off'`).Bind(dbx.Params{"hash": takeLinkTokenHash(token)}).One(&link)
	if errors.Is(err, sql.ErrNoRows) {
		return link, errTakeLinkGone
	}
	return link, err
}

// listTakeLinks are a person's links, the newest first: all of them, or
// those of one thing alone, which its share window shows.
func listTakeLinks(app core.App, owner string, thing bringin.Thing) ([]storedTakeLink, error) {
	links := []storedTakeLink{}
	of, params := "", dbx.Params{"owner": owner, "most": takeLinkListWindow}
	if thing.Kind != "" || thing.ID != "" {
		of = ` AND EXISTS (SELECT 1 FROM json_each([[things_json]]) [[thing]]
			WHERE json_extract([[thing]].[[value]], '$.kind')={:kind} AND json_extract([[thing]].[[value]], '$.id')={:thing})`
		params["kind"], params["thing"] = thing.Kind, thing.ID
	}
	err := app.DB().NewQuery(`SELECT ` + takeLinkColumns + ` FROM {{leafen_take_links}}
		WHERE [[owner]]={:owner} AND [[state]]!='off'` + of + ` ORDER BY [[created]] DESC,[[id]] LIMIT {:most}`).Bind(params).All(&links)
	return links, err
}

// takeLinkIdentity is whom a link's maker is to a service while no request
// of theirs is in hand.
func takeLinkIdentity(app core.App, owner string) (account.Identity, error) {
	user, err := app.FindRecordById("users", owner)
	if err != nil {
		return account.Identity{}, err
	}
	return account.Identity{UserID: user.Id, Name: user.GetString("name"), Email: visibleAccountEmail(user.Email())}, nil
}

// takeOffers asks each thing's service what of it would go, as its maker
// may share it, or — public — as the web shows it, with one set of roles over
// all of them: someone who is in two of the things goes as one role.
func takeOffers(ctx context.Context, by account.Identity, things []bringin.Thing, shapeOnly, public bool) ([]bringin.Offer, []takeLinkRole, error) {
	offers := make([]bringin.Offer, 0, len(things))
	for _, thing := range things {
		filler, known := bringInOf(thing.Kind)
		if !known {
			return nil, nil, refuse(errTakeLinkInvalid, "%.80q isn't a kind this server shares", thing.Kind)
		}
		if !filler.On {
			return nil, nil, refuse(errTakeLinkInvalid, "%s is turned off on this server", filler.Name)
		}
		offer, err := filler.Offer(ctx, by, thing, shapeOnly, public)
		if err != nil {
			return nil, nil, err
		}
		offers = append(offers, offer)
	}
	return offers, joinTakeRoles(offers), nil
}

// joinTakeRoles numbers the people of several offers together, in the order
// they are first met, and gives each offer's roles those numbers. Two people
// the services called alike are told apart by a number after the name.
func joinTakeRoles(offers []bringin.Offer) []takeLinkRole {
	roles, of, called := []takeLinkRole{}, map[string]int{}, map[string]bool{}
	for _, offer := range offers {
		for index, offered := range offer.Roles {
			at, met := of[offered.UserID]
			if !met {
				at = len(roles)
				of[offered.UserID] = at
				role := takeLinkRole{Role: bringin.Role{ID: takeRoleID(at), Name: unusedTakeRoleName(offered.Name, called)}, UserID: offered.UserID}
				called[role.Name] = true
				roles = append(roles, role)
			}
			offer.Roles[index].Role = roles[at].Role
		}
	}
	return roles
}

func takeRoleID(at int) string { return "r" + strconv.Itoa(at+1) }

func unusedTakeRoleName(name string, called map[string]bool) string {
	for number := 2; ; number++ {
		if !called[name] {
			return name
		}
		if numbered := name + " " + strconv.Itoa(number); !called[numbered] {
			return numbered
		}
	}
}

func takeThingsProblem(things []bringin.Thing) error {
	if len(things) == 0 || len(things) > bringin.PartsMost {
		return refuse(errTakeLinkInvalid, "things names 1 to %d things to share", bringin.PartsMost)
	}
	for index, thing := range things {
		if thing.Kind == "" || thing.ID == "" || len(thing.ID) > 500 {
			return refuse(errTakeLinkInvalid, "each thing has a kind and the ID its service knows it by")
		}
		if slices.Contains(things[:index], thing) {
			return refuse(errTakeLinkInvalid, "things names %.80q twice", thing.ID)
		}
	}
	return nil
}

// newTakeLink is the link asked for, checked and kept nowhere yet, with its token.
func newTakeLink(ctx context.Context, app core.App, by account.Identity, input takeLinkCreateRequest) (storedTakeLink, string, error) {
	if err := takeThingsProblem(input.Things); err != nil {
		return storedTakeLink{}, "", err
	}
	if utf8.RuneCountInString(input.Title) > takeLinkTitleRunes || utf8.RuneCountInString(input.Words) > takeLinkWordsRunes {
		return storedTakeLink{}, "", refuse(errTakeLinkInvalid, "title is at most %d characters and words at most %d", takeLinkTitleRunes, takeLinkWordsRunes)
	}
	standing, err := askTakeStanding(ctx, by, input.Things)
	if err != nil {
		return storedTakeLink{}, "", err
	}
	follows, err := takeLinkFollowsAsked(standing, input.Follow)
	if err != nil {
		return storedTakeLink{}, "", err
	}
	offers, roles, err := takeOffers(ctx, by, input.Things, input.ShapeOnly, standing.Public)
	if err != nil {
		return storedTakeLink{}, "", err
	}
	if input.ShapeOnly && !slices.ContainsFunc(offers, func(offer bringin.Offer) bool { return offer.Shape }) {
		return storedTakeLink{}, "", refuse(errTakeLinkInvalid, "none of the things can go without its content: leave shapeOnly out")
	}
	if len(roles) > bringin.RolesMost {
		// The rest go unnamed: a person's own place in the thing, and no role of theirs.
		roles = roles[:bringin.RolesMost]
	}
	if err := nameTakeRoles(roles, input.Roles); err != nil {
		return storedTakeLink{}, "", err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = meant.OneLine(offers[0].Title, takeLinkTitleRunes)
	}
	token := newTakeLinkToken()
	sealed, err := encryptAdministratorSetting(app, cipherTakeLink, token)
	if err != nil {
		return storedTakeLink{}, "", err
	}
	things, err := json.Marshal(input.Things)
	if err != nil {
		return storedTakeLink{}, "", err
	}
	id, named, of := security.RandomString(15), []bringin.Role{}, map[string]string{}
	for _, role := range roles {
		named = append(named, role.Role)
		of[takeLinkRoleOf(id, role.UserID)] = role.ID
	}
	names, err := json.Marshal(named)
	if err != nil {
		return storedTakeLink{}, "", err
	}
	whose, err := json.Marshal(of)
	if err != nil {
		return storedTakeLink{}, "", err
	}
	now := time.Now().UnixMilli()
	link := storedTakeLink{ID: id, Owner: by.UserID, ShareID: "sh_" + security.RandomString(22), TokenSealed: sealed,
		ThingsJSON: string(things), RolesJSON: string(names), RoleOfJSON: string(whose), Follows: follows, Title: title, Words: strings.TrimSpace(input.Words),
		ShapeOnly: input.ShapeOnly, State: takeLinkPacking, Created: now, Updated: now}
	return link, token, nil
}

// keepTakeLink keeps a new link, its file to be made (take_links_pack.go).
func keepTakeLink(app core.App, link storedTakeLink, token string) error {
	return app.RunInTransaction(func(txApp core.App) error {
		if _, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_take_links}} ([[id]],[[owner]],[[share_id]],[[token_sha256]],[[token_sealed]],
				[[things_json]],[[roles_json]],[[role_of_json]],[[title]],[[words]],[[shape_only]],[[follows]],[[state]],[[created]],[[updated]])
			VALUES ({:id},{:owner},{:share},{:hash},{:sealed},{:things},{:roles},{:roleOf},{:title},{:words},{:shape},{:follows},'packing',{:now},{:now})`).
			Bind(dbx.Params{"id": link.ID, "owner": link.Owner, "share": link.ShareID, "hash": takeLinkTokenHash(token), "sealed": link.TokenSealed,
				"things": link.ThingsJSON, "roles": link.RolesJSON, "roleOf": link.RoleOfJSON, "follows": link.Follows, "title": link.Title, "words": link.Words, "shape": link.ShapeOnly, "now": link.Created}).
			Execute(); err != nil {
			return err
		}
		return queueTakeLinkPack(txApp, link)
	})
}

// nameTakeRoles gives the roles the names their maker chose, by ID; one
// they left as it was keeps the service's.
func nameTakeRoles(roles []takeLinkRole, chosen []bringin.Role) error {
	for _, role := range chosen {
		name := strings.TrimSpace(role.Name)
		if name == "" || utf8.RuneCountInString(name) > takeLinkRoleNameRunes {
			return refuse(errTakeLinkInvalid, "a role's name is 1 to %d characters", takeLinkRoleNameRunes)
		}
		for index := range roles {
			if roles[index].ID == role.ID {
				roles[index].Name = name
			}
		}
	}
	return nil
}

// takeLinkFollowsAsked is what a link of things that stand so gives as they
// change: what the web shows, where all of them are on it, else what they are
// now where its maker asked for that, else what they were.
func takeLinkFollowsAsked(standing takeStanding, follow bool) (takeLinkFollows, error) {
	switch {
	case standing.Public:
		return takeLinkWithSite, nil
	case !follow:
		return takeLinkAsMade, nil
	case !standing.Follows:
		return "", refuse(errTakeLinkInvalid, "follow is for things that can be given as they are now, and one of these can't")
	}
	return takeLinkFollowing, nil
}

// takeLinkRenewed is a link as its maker makes its file anew: it is theirs,
// isn't being made, and its things are still theirs to share. follow turns
// giving them as they are now on or off; not given it stays as it was, but
// where they are on the web by now. One of what was on the web and isn't any
// more goes on only where its maker says so (follow: false), as more may go
// than the web showed.
func takeLinkRenewed(ctx context.Context, app core.App, by account.Identity, id string, follow *bool) (storedTakeLink, error) {
	link, err := loadTakeLink(app, by.UserID, id)
	if err != nil {
		return link, err
	}
	if link.State == takeLinkPacking {
		return link, errTakeLinkBusy
	}
	things, err := link.things()
	if err != nil {
		return link, err
	}
	standing, err := askTakeStanding(ctx, by, things)
	if err != nil {
		return link, err
	}
	if follow == nil && link.Follows == takeLinkWithSite && !standing.Public {
		return link, errTakeLinkUnpublished
	}
	following := link.Follows == takeLinkFollowing
	if follow != nil {
		following = *follow
	}
	if link.Follows, err = takeLinkFollowsAsked(standing, following); err != nil {
		return link, err
	}
	_, _, err = takeOffers(ctx, by, things, link.ShapeOnly, standing.Public)
	return link, err
}

// renewTakeLink has a link's file made again of what is there now, as
// takeLinkRenewed found it. Until it is, one that gives what it was made of
// gives the file it has; one that follows its things, or did, gives none, and
// what it gave before is given to no one from here: this is how its maker
// takes back at once what they wrote by mistake.
func renewTakeLink(app core.App, renewed storedTakeLink) (link storedTakeLink, err error) {
	files := []string{}
	err = app.RunInTransaction(func(txApp core.App) error {
		if link, err = loadTakeLink(txApp, renewed.Owner, renewed.ID); err != nil {
			return err
		}
		if link.State == takeLinkPacking {
			// It is being made: of what was there as its turn began, which this
			// may be after.
			return errTakeLinkBusy
		}
		if files, err = forgetTakeLinkKept(txApp, link.ID); err != nil {
			return err
		}
		if link.Follows != takeLinkAsMade || renewed.Follows != takeLinkAsMade {
			files = append(files, link.FileKey)
			link.FileKey, link.FileBytes, link.FileSHA256 = "", 0, ""
		}
		link.Follows, link.State, link.Failure, link.Updated = renewed.Follows, takeLinkPacking, "", time.Now().UnixMilli()
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_take_links}} SET [[state]]='packing',[[follows]]={:follows},[[error_code]]='',[[mark]]='',
				[[file_key]]={:key},[[file_bytes]]={:bytes},[[file_sha256]]={:sha},[[updated]]={:now} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": link.ID, "follows": link.Follows, "key": link.FileKey, "bytes": link.FileBytes, "sha": link.FileSHA256, "now": link.Updated}).Execute(); err != nil {
			return err
		}
		return queueTakeLinkPack(txApp, link)
	})
	if err == nil {
		removeTakeLinkFiles(app, files...)
	}
	return link, err
}

// endTakeLink turns a link off: from here it gives nothing, and nothing of
// what it was brings it back.
func endTakeLink(app core.App, owner, id string) error {
	link, err := loadTakeLink(app, owner, id)
	if err != nil {
		return err
	}
	files := []string{}
	if err := app.RunInTransaction(func(txApp core.App) (err error) {
		if _, err = txApp.DB().NewQuery(`UPDATE {{leafen_take_links}} SET [[state]]='off',[[token_sealed]]='',[[about_json]]='',[[roles_json]]='[]',[[role_of_json]]='{}',
				[[error_code]]='',[[file_key]]='',[[file_bytes]]=0,[[file_sha256]]='',[[reach]]='',[[mark]]='',[[updated]]={:now}
			WHERE [[id]]={:id} AND [[owner]]={:owner}`).Bind(dbx.Params{"id": link.ID, "owner": owner, "now": time.Now().UnixMilli()}).Execute(); err != nil {
			return err
		}
		files, err = forgetTakeLinkKept(txApp, link.ID)
		return err
	}); err != nil {
		return err
	}
	takeLinkDownloads.cut(link.ID)
	takeLinkPacks.stop(link.ID)
	// A file another program has open stays until the next sweep.
	removeTakeLinkFiles(app, append(files, link.FileKey)...)
	return nil
}

// endPersonTakeLinks turns off every link a person made, as their account goes.
func endPersonTakeLinks(app core.App, owner string) error {
	links := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_take_links}} WHERE [[owner]]={:owner} AND [[state]]!='off'`).
		Bind(dbx.Params{"owner": owner}).Column(&links); err != nil {
		return err
	}
	for _, id := range links {
		if err := endTakeLink(app, owner, id); err != nil && !errors.Is(err, errTakeLinkNotFound) {
			return err
		}
	}
	return nil
}
