package v3

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/servicelinks"
)

// Links to the drive in other services, in the words every service's links
// share (internal/servicelinks): a file or folder put into a conversation is
// a link, and the file stays here, once, opened by each person as the drive
// lets them. Another service asks what links show a person (LinkCards), who of
// some people can't open one (LinkReach), and has the one who put it there give
// those people access within their own (LinkShare), by the drive's own rules.
// Someone who can't open it asks its owner from the drive's page, as anywhere.

// linkTarget is the item an address names: a file (/drive/file/d/ID/…, or an
// editor's /office/KIND/d/ID/…) or a folder or shared drive
// (/drive/folders/ID), with or without the server's address before it.
func linkTarget(address string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return "", false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	switch {
	case len(parts) >= 4 && parts[0] == "drive" && parts[1] == "file" && parts[2] == "d":
		return parts[3], parts[3] != ""
	case len(parts) >= 4 && parts[0] == "office" && parts[2] == "d":
		return parts[3], parts[3] != ""
	case len(parts) >= 3 && parts[0] == "drive" && parts[1] == "folders":
		return parts[2], parts[2] != ""
	}
	return "", false
}

// LinkClaims says whether an address is a drive item's: a file's, a folder's
// or shared drive's, or a file's in its office editor.
func LinkClaims(address string) bool {
	_, ours := linkTarget(address)
	return ours
}

// LinkCards are what links show a person, one card for each address, in its
// order: an address that isn't the drive's, or a thing they can't open, is a
// card they can't open.
func (api *API) LinkCards(ctx context.Context, viewerID string, addresses []string) ([]servicelinks.Card, error) {
	cards := make([]servicelinks.Card, len(addresses))
	person, acts, err := api.linkPerson(ctx, viewerID)
	if err != nil || !acts {
		return cards, err
	}
	for at, address := range addresses {
		id, ours := linkTarget(address)
		if !ours {
			continue
		}
		if cards[at], err = api.cardOf(ctx, person, id); err != nil {
			return nil, err
		}
	}
	return cards, nil
}

// linkPerson is a person as the drive takes them on a request of their own,
// for what a link shows them and whether it reaches them: one who hasn't
// opened the drive yet is taken as their first request would take them — of
// the organization, holding what was shared with their account, its groups
// and its audiences, and what waited for their address (waitingFor) —
// without making them a member. The drive answers them
// on their own screens, so the switch for outside apps (Drive SDK) is not
// asked. False for one who may act no more, or whose drive is turned off.
func (api *API) linkPerson(ctx context.Context, userID string) (member, bool, error) {
	people, err := api.linkPeople(ctx, []string{userID})
	person, acts := people[userID]
	return person, acts, err
}

// linkPeople are some people as linkPerson takes each, by their account IDs,
// those left out who may act no more or whose drive is turned off: what the
// drive and the server know of them is read of all at once.
func (api *API) linkPeople(ctx context.Context, userIDs []string) (map[string]member, error) {
	taken, people := map[string]*member{}, map[string]member{}
	for _, userID := range userIDs {
		if api.checks.MayAct != nil {
			if may, err := api.checks.MayAct(ctx, userID); err != nil {
				return nil, err
			} else if !may {
				continue
			}
		}
		taken[userID] = &member{Identity: account.Identity{UserID: userID}, groups: &inGroups{}, domains: &inDomains{}, blocks: &blocks{}}
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT user_id, organization_id, root_folder_id, display_name, email_address FROM members
		WHERE user_id IN (SELECT value FROM json_each(?))`, listed(slices.Collect(maps.Keys(taken))))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var one member
		if err := rows.Scan(&one.UserID, &one.organizationID, &one.rootFolderID, &one.Name, &one.Email); err != nil {
			return nil, err
		}
		person := taken[one.UserID]
		person.organizationID, person.rootFolderID, person.Name, person.Email = one.organizationID, one.rootFolderID, one.Name, one.Email
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var unopened []*member
	for _, person := range taken {
		if person.organizationID == "" {
			unopened = append(unopened, person)
		}
	}
	if len(unopened) > 0 {
		organization, err := api.directory.Organization(ctx)
		if err != nil {
			return nil, err
		}
		for _, person := range unopened {
			person.organizationID = organization.ID
		}
		if err := api.waitingFor(ctx, unopened); err != nil {
			return nil, err
		}
	}
	for userID, person := range taken {
		if err := api.serviceAllows(ctx, userID, false); err != nil {
			var refused *apiError
			if errors.As(err, &refused) {
				continue
			}
			return nil, err
		}
		people[userID] = *person
	}
	return people, nil
}

// waitingFor gives people who haven't opened the drive yet what was shared
// with their addresses before the server proved them theirs, as the first
// request of each does (takeWaitingShares): it is theirs already, and a link
// judges them by it. Most drives hold no such share, and then nothing is
// asked; nor is anything written but for those something waits for.
func (api *API) waitingFor(ctx context.Context, people []*member) error {
	db := api.store.DB()
	var some bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM permissions WHERE type = 'user' AND user_id IS NULL
		AND email_address IS NOT NULL)`).Scan(&some); err != nil || !some || api.checks.Accounts == nil {
		return err
	}
	by, addresses := map[string]*member{}, []string{}
	for _, person := range people {
		by[person.UserID] = person
	}
	for asked := range slices.Chunk(slices.Collect(maps.Keys(by)), account.MostAccounts) {
		found, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: asked, Most: len(asked)})
		if err != nil {
			return err
		}
		for _, each := range found {
			if person := by[each.UserID]; person != nil && each.Proven {
				person.Name, person.Email = each.Name, each.Email
				addresses = append(addresses, each.Email)
			}
		}
	}
	waited, err := idsOf(ctx, db, `SELECT DISTINCT LOWER(email_address) FROM permissions INDEXED BY permissions_waiting
		WHERE type = 'user' AND user_id IS NULL AND email_address COLLATE NOCASE IN (SELECT value FROM json_each(?))`, listed(addresses))
	if err != nil || len(waited) == 0 {
		return err
	}
	for _, person := range people {
		if !slices.Contains(waited, strings.ToLower(person.Email)) {
			continue
		}
		if err := api.labelWrite(ctx, func(ctx context.Context, tx *sql.Tx) error {
			return api.takeWaitingShares(ctx, tx, person.Identity, Now())
		}); err != nil {
			return err
		}
	}
	return nil
}

// linkRoles are the drive's roles as links say them: whoever may change it is
// a writer.
var linkRoles = map[string]servicelinks.Role{"owner": servicelinks.Writer, "organizer": servicelinks.Writer, "fileOrganizer": servicelinks.Writer,
	"writer": servicelinks.Writer, "commenter": servicelinks.Commenter, "reader": servicelinks.Reader}

// cardOf is an item's card, by its ID, for a person. One in the trash says so
// (Gone) to someone who can open it, as its page shows it under the trash's
// banner.
func (api *API) cardOf(ctx context.Context, person member, id string) (servicelinks.Card, error) {
	card := servicelinks.Card{}
	db := api.store.DB()
	item, role, err := api.find(ctx, db, person, id, "reader")
	if errors.Is(err, errNotFound) {
		return api.driveCard(ctx, person, id)
	}
	if err != nil {
		return card, err
	}
	resource, err := api.resourceOf(ctx, person, item, role, nil)
	if err != nil {
		return card, err
	}
	card.Kind, card.ID, card.CanOpen, card.Role, card.Gone = "file", id, true, linkRoles[role], item.Trashed
	card.Title, card.MimeType, card.Thumbnail = resource.Name, resource.MimeType, resource.ThumbnailLink
	if card.MimeType == FolderType {
		card.Kind = "folder"
	}
	if modified, err := time.Parse(time.RFC3339, resource.ModifiedTime); err == nil {
		card.Modified = modified
	}
	if len(resource.Owners) > 0 {
		card.Owner = resource.Owners[0].DisplayName
	}
	// One in the trash is asked about no more, as a page in the trash isn't;
	// the drive's own sharing window still changes who has it.
	card.CanShare = resource.Capabilities.CanShare && !item.Trashed
	return card, nil
}

// driveCard is the card of a shared drive an ID names, or of nothing the
// person can open.
func (api *API) driveCard(ctx context.Context, person member, id string) (servicelinks.Card, error) {
	db := api.store.DB()
	var name string
	err := db.QueryRowContext(ctx, `SELECT name FROM drives WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return servicelinks.Card{}, nil
	}
	if err != nil {
		return servicelinks.Card{}, err
	}
	role, err := api.memberRole(ctx, db, person, id)
	if err != nil || role == "" {
		return servicelinks.Card{}, err
	}
	return servicelinks.Card{Kind: "shared_drive", ID: id, CanOpen: true, Role: linkRoles[role], CanShare: role == "organizer",
		Title: name, MimeType: FolderType}, nil
}

// LinkReach is those of some people, by their account IDs, who can't open
// what an address names — all of them where it isn't the drive's.
func (api *API) LinkReach(ctx context.Context, address string, people []string) ([]string, error) {
	id, ours := linkTarget(address)
	if !ours {
		return people, nil
	}
	cant := []string{}
	known, err := api.linkPeople(ctx, people)
	if err != nil {
		return nil, err
	}
	for _, userID := range people {
		opens := false
		if person, acts := known[userID]; acts {
			if opens, err = api.linkOpens(ctx, person, id); err != nil {
				return nil, err
			}
		}
		if !opens {
			cant = append(cant, userID)
		}
	}
	return cant, nil
}

// linkRefusal is a Drive API refusal as links say it.
func linkRefusal(said *apiError) servicelinks.Refusal {
	reason := servicelinks.Failed
	switch said.reason {
	case "notFound":
		reason = servicelinks.NoAccount
	case "insufficientFilePermissions", "forbidden", "cannotShareTeamDriveTopFolderWithAnyoneOrDomains", "domainPolicy":
		reason = servicelinks.NotPermitted
	case "shareOutNotPermitted", "shareInNotPermitted", "publishOutNotPermitted", "teamDrivesSharingRestrictionNotAllowed",
		"cannotShareTeamDriveWithNonGoogleAccounts", "dlpRestricted", "blocked":
		reason = servicelinks.Policy
	case "sharingLimitExceeded":
		reason = servicelinks.Full
	}
	return servicelinks.Refusal{Reason: reason, Code: said.reason, Message: said.message}
}

// LinkShare has whoever put a link somewhere give some people a role on what
// it names — reader, commenter or writer — as sharing it from the drive does,
// though it only ever adds: one who opens it already as that or more is left
// as they are, and one with less on it is raised, keeping when it ends:
// by the organization's sharing settings, data protection and trust rules
// and who blocked whom, and no more than they may give. Opening a file to
// more people is what the drive asks a person before their agent or app
// does it, so a share no one said yes to is refused (Unasked). It answers
// those who can open it now and why each other couldn't be given it; a
// refusal of the whole share is a servicelinks.Refusal.
func (api *API) LinkShare(ctx context.Context, share servicelinks.Share) (servicelinks.Shared, error) {
	if !share.Yes() {
		return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.Unasked,
			Message: "Sharing opens it to more people: its person is asked first."}
	}
	id, ours := linkTarget(share.Address)
	if !ours {
		return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.Deleted, Code: "notFound", Message: "File not found."}
	}
	switch share.Role {
	case servicelinks.Reader, servicelinks.Commenter, servicelinks.Writer:
	default:
		return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.Failed, Code: "invalidSharingRequest",
			Message: "A link is shared as reader, commenter or writer."}
	}
	actor := share.Actor
	person, err := api.join(ctx, actor)
	if err != nil {
		return servicelinks.Shared{}, err
	}
	refused := func(err error) (servicelinks.Shared, error) {
		var said *apiError
		if errors.As(err, &said) {
			return servicelinks.Shared{}, linkRefusal(said)
		}
		return servicelinks.Shared{}, err
	}
	if err := api.serviceAllows(ctx, person.UserID, actor.Key()); err != nil {
		return refused(err)
	}
	if actor.App.ID != "" {
		if err := api.appAllows(ctx, person.UserID, actor.App.ID); err != nil {
			return refused(err)
		}
	}
	db := api.store.DB()
	// The one who shares sees what they share: one gone is Deleted, one they
	// can't open isn't theirs to give.
	item, err := loadFile(ctx, db, person, id)
	if errors.Is(err, sql.ErrNoRows) {
		return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.Deleted, Code: "notFound", Message: "File not found: " + id + "."}
	}
	if err != nil {
		return servicelinks.Shared{}, err
	}
	if role, err := api.role(ctx, db, person, item); err != nil || role == "" {
		if err != nil {
			return servicelinks.Shared{}, err
		}
		return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: "notFound", Message: "File not found: " + id + "."}
	}
	// Its card asks nothing of one in the trash (cardOf); a question asked
	// before it went there shares it no more.
	if item.Trashed {
		return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.Deleted, Code: "fileTrashed",
			Message: "A file in the trash shares as it is until it's restored."}
	}
	byID := map[string]account.Account{}
	for asked := range slices.Chunk(share.People, account.MostAccounts) {
		accounts, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: asked, Most: len(asked)})
		if err != nil {
			return servicelinks.Shared{}, err
		}
		for _, one := range accounts {
			byID[one.UserID] = one
		}
	}
	shared := servicelinks.Shared{Given: []string{}, Refused: map[string]servicelinks.Refusal{}}
	holders, err := api.linkPeople(ctx, share.People)
	if err != nil {
		return servicelinks.Shared{}, err
	}
	var giving []account.Account
	for _, userID := range share.People {
		if holder, acts := holders[userID]; acts {
			card, err := api.cardOf(ctx, holder, id)
			if err != nil {
				return servicelinks.Shared{}, err
			}
			if card.CanOpen && atLeast(string(card.Role), string(share.Role)) {
				shared.Given = append(shared.Given, userID)
				continue
			}
		}
		one, known := byID[userID]
		if !known || one.Email == "" {
			shared.Refused[userID] = servicelinks.Refusal{Reason: servicelinks.NoAccount, Code: "notFound", Message: "No account of this server has this ID."}
			continue
		}
		giving = append(giving, one)
	}
	if err := api.linkHasRoom(ctx, db, id, giving); err != nil {
		return servicelinks.Shared{}, err
	}
	for _, one := range giving {
		userID := one.UserID
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return servicelinks.Shared{}, err
		}
		_, err = api.grantOn(ctx, tx, person, id, permissionInput{permissionChangeWire: permissionChangeWire{Type: "user", Role: string(share.Role), EmailAddress: one.Email},
			account: userID, notify: share.Notify, raiseOnly: true}, false, false)
		if err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
		var said *apiError
		switch {
		case err == nil:
			shared.Given = append(shared.Given, userID)
		case errors.As(err, &said):
			shared.Refused[userID] = linkRefusal(said)
		case errors.Is(err, errInsufficient):
			return servicelinks.Shared{}, servicelinks.Refusal{Reason: servicelinks.NotPermitted, Code: "insufficientFilePermissions",
				Message: "The user does not have sufficient permissions for this file."}
		default:
			return servicelinks.Shared{}, err
		}
	}
	if len(shared.Given) > 0 {
		api.indexSoon()
	}
	return shared, nil
}
