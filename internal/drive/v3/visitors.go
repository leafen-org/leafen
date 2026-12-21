package v3

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
)

// Visitors: someone at an address with no account here whom an item is
// shared with, as Google lets one in by an invitation mailed to them. The
// share waits for the address (permissions.email_address), and its
// invitation is the server's (account.Checks.InviteAddress): mailed, it
// proves the address, and lets its person in where sign-up is closed, with a
// name they give. Whether an account an invitation made is a guest, no part
// of the organization, is the server's word (account.Account.Guest), until an
// administrator puts them in a unit (directory.IsGuest).
//
// Whoever comes by an invitation has the share it was for, and that alone:
// a link copied from the screen says nothing of whose the address is. What
// else waits for the address goes to the account the server has proven it of
// (takeWaitingShares), as they come or as they first open the drive.

// visitorService is the drive's name among the server's services, which the
// invitations are made under.
const visitorService = "drive"

// invite asks the person at an address to come to an item shared with them,
// by a mail of the permission's own invitation; sharing it again with the
// notice on mails a new one.
func (api *API) invite(ctx context.Context, q querier, person member, permission, fileID, address, role, message string) error {
	invitation := NewID()
	if _, err := q.ExecContext(ctx, `UPDATE permissions SET invitation = ?, invited_by = ? WHERE id = ?`, invitation, person.UserID, permission); err != nil {
		return err
	}
	return tell(ctx, q, notice{id: invitation, user: address, kind: "invitation", file: fileID, actor: person.UserID, role: role, message: message, ref: permission})
}

// invited is a share that waits for its address.
type invited struct {
	fileID, address, role, by string
	// signs is true for someone asked to sign the file.
	signs bool
}

func waitingFor(ctx context.Context, q querier, invitation string) (invited, error) {
	var share invited
	err := q.QueryRowContext(ctx, `SELECT COALESCE(p.file_id, p.drive_id), p.email_address, p.role, COALESCE(p.invited_by, ''),
		EXISTS (SELECT 1 FROM signature_signers s JOIN signature_requests q ON q.file_id = s.file_id WHERE s.permission_id = p.id AND q.status = 'PENDING')
		FROM permissions p LEFT JOIN files f ON f.id = p.file_id LEFT JOIN drives d ON d.id = p.drive_id
		WHERE p.invitation = ? AND p.user_id IS NULL AND p.email_address IS NOT NULL AND COALESCE(f.trashed, 0) = 0 AND d.deleted_time IS NULL
			AND (p.expiration_time IS NULL OR p.expiration_time > ?)`, invitation, Now()).Scan(&share.fileID, &share.address, &share.role, &share.by, &share.signs)
	return share, err
}

// Invitations is what the server asks and tells the drive of the links it
// made for its invitations.
func (api *API) Invitations() account.Invitations {
	return account.Invitations{
		Waits: func(ctx context.Context, id string) (bool, error) {
			share, err := waitingFor(ctx, api.store.DB(), id)
			if errors.Is(err, sql.ErrNoRows) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			return api.stillInvites(ctx, share)
		},
		Arrived: func(ctx context.Context, arrival account.Arrival) error {
			share, err := waitingFor(ctx, api.store.DB(), arrival.ID)
			if errors.Is(err, sql.ErrNoRows) {
				// Come before: they have it.
				return nil
			}
			if err != nil {
				return err
			}
			if arrival.New && !arrival.Company {
				if err := api.directory.Visitor(ctx, arrival.UserID); err != nil {
					return err
				}
			}
			proven, found, err := api.accountOf(ctx, share.address)
			if err != nil {
				return err
			}
			return inTransaction(ctx, api.store.DB(), func(tx querier) error {
				if err := api.giveWaiting(ctx, tx, `invitation = ?`, arrival.ID, arrival.UserID, Now()); err != nil || !found || proven != arrival.UserID {
					return err
				}
				return api.giveWaiting(ctx, tx, waitingAddress, share.address, arrival.UserID, Now())
			})
		},
	}
}

// stillInvites says whether a share that waits may still be made as it was:
// the shared drive's settings and the organization's are asked again, so one
// they have since stopped lets no one in.
func (api *API) stillInvites(ctx context.Context, share invited) (bool, error) {
	db := api.store.DB()
	sharer := member{Identity: account.Identity{UserID: share.by}}
	if err := db.QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, share.by).
		Scan(&sharer.organizationID, &sharer.rootFolderID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	item, err := loadFile(ctx, db, sharer, share.fileID)
	if err != nil {
		return false, err
	}
	wanted := permissionInput{permissionChangeWire: permissionChangeWire{Type: "user", Role: share.role, EmailAddress: share.address}}
	to := recipient{address: share.address, outside: true, shown: share.address}
	if item.Drive.Valid {
		err = api.driveAllows(ctx, db, sharer, item, wanted, to)
	}
	if err == nil {
		err = api.sharingAllows(ctx, db, sharer, item, wanted, to)
	}
	var refusal *apiError
	if errors.As(err, &refusal) {
		return false, nil
	}
	return err == nil, err
}

// link is an invitation's link, a path of the server's, made the first time.
func (api *API) invitationLink(ctx context.Context, invitation string) (string, invited, *file, error) {
	share, err := waitingFor(ctx, api.store.DB(), invitation)
	if err != nil {
		return "", share, nil, err
	}
	item, err := loadFile(ctx, api.store.DB(), member{}, share.fileID)
	if err != nil {
		return "", share, nil, err
	}
	if api.checks.InviteAddress == nil {
		return "", share, item, errors.New("drive: this server invites no one")
	}
	next := pageOfItem(item)
	if share.signs {
		next = signPage(item.ID)
	}
	link, err := api.checks.InviteAddress(ctx, account.AddressInvitation{Service: visitorService, ID: invitation, Email: share.address,
		By: share.by, To: item.Name, Next: next})
	return link, share, item, err
}

// signPage is where a signer signs a file.
func signPage(id string) string { return "/drive/file/d/" + id + "/sign" }

// pageOfItem is an item's page among the drive's screens.
func pageOfItem(item *file) string {
	if item.isFolder() {
		return "/drive/folders/" + item.ID
	}
	return "/drive/file/d/" + item.ID + "/view"
}

// invitationMail writes an invitation as it goes: none once the share no
// longer waits; without its link where no one elsewhere could open the
// server's address (delivery.InvitationWay), the sharer handing it on.
func (api *API) invitationMail(ctx context.Context, due delivery.Queued) (delivery.Letter, error) {
	gone := func(why string) (delivery.Letter, error) {
		return delivery.Letter{Skip: map[string]string{due.ID: why}}, nil
	}
	link, share, item, err := api.invitationLink(ctx, due.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return gone(delivery.InvitationGone)
	}
	if err != nil {
		return delivery.Letter{}, err
	}
	api.delivery.mutex.Lock()
	server := api.delivery.server
	api.delivery.mutex.Unlock()
	if server == nil {
		// A drive run without the server's delivery mails nothing.
		return gone("no_delivery")
	}
	var who, message string
	kind := "share"
	if share.signs {
		kind = "signatureRequest"
	}
	_ = api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(NULLIF(display_name, ''), email_address) FROM members WHERE user_id = ?`, share.by).Scan(&who)
	_ = api.store.DB().QueryRowContext(ctx, `SELECT message FROM notifications WHERE id = ?`, due.ID).Scan(&message)
	// In the language of who sends it: the server knows no other for someone new.
	language := api.languageOf(ctx, share.by)
	words := noticeWords[language]
	return delivery.Letter{Write: func(context.Context) (delivery.Mail, error) {
		origin := server.LinkOrigin()
		title := fmt.Sprintf(words[kind], who, item.Name)
		plain := title + "\r\n"
		if message != "" {
			plain += "\r\n" + message + "\r\n"
		}
		way, action := delivery.InvitationWay(language, origin, link, words["open"])
		return delivery.Mail{Subject: title, Plain: plain + "\r\n" + way, Language: language, Origin: origin, Action: action, Invitation: link}, nil
	}}, nil
}

// shareInvitation answers the link of a waiting share's invitation, for
// whoever could have made that share (mayGrant) to hand on where the server
// sends no mail: one copied so proves nothing of the address.
func (api *API) shareInvitation(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	db := api.store.DB()
	item, role, err := api.find(ctx, db, person, id, "reader")
	if err == nil && !mayGrant(item, role) {
		err = errInsufficient
	}
	if !api.answerFind(response, id, err) {
		return
	}
	var invitation sql.NullString
	err = db.QueryRowContext(ctx, `SELECT invitation FROM permissions WHERE id = ? AND (file_id = ? OR drive_id = ?) AND user_id IS NULL AND email_address IS NOT NULL`,
		request.PathValue("permissionId"), item.ID, item.ID).Scan(&invitation)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Permission not found: "+request.PathValue("permissionId")+".")
		return
	}
	if err == nil && !invitation.Valid {
		// Shared with no notice, it was given no invitation until now.
		invitation = sql.NullString{String: NewID(), Valid: true}
		_, err = db.ExecContext(ctx, `UPDATE permissions SET invitation = ?, invited_by = ? WHERE id = ?`, invitation.String, person.UserID, request.PathValue("permissionId"))
	}
	var link string
	if err == nil {
		link, _, _, err = api.invitationLink(ctx, invitation.String)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, written(invitationLinkWire{Link: person.origin + link}))
}
