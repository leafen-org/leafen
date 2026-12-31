package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A service beside the documents invites people too — to a messenger
// workspace, to a folder shared from the drive — and its invitations let
// someone in where sign-up is closed as the documents' do
// (signup_invitations.go): the service asks for an invitation's link
// (account.Checks.InviteAddress), and the link opens the server's sign-in
// screen with a code of the invitation's, which makes an account, or is
// taken by one, as an email invitation's code is. One to an address stands
// for that address alone, and proves it on the whole server only as the
// server mailed it (invitation_mail_mark.go); one without an address is a
// link many may use, and proves none.
//
// The server keeps the code — its hash, and sealed for the link to be given
// again (invitation_codes_at_rest.go) — with how long it works; whether the
// invitation still waits only its service knows, which is asked each time
// (service_invitations_asked.go) and told who came by it. What the code
// gives beyond an account is the service's.
const (
	serviceInvitationTokenPrefix = "svi_"
	serviceInvitationsTable      = "leafen_service_invitations"
	// How long an invitation's ID, the name of what it is to and the place it
	// leads to may be.
	maxServiceInvitationID       = 200
	maxServiceInvitationPlace    = 200
	maxServiceInvitationNextPath = 1024
	// A link past its time is remembered a day more, as the limits on
	// invitation mails count a day back (inviteMailTimes).
	serviceInvitationKeptPast = 24 * time.Hour
	// serviceInvitationSameEnd is how far apart two ends of a link are one.
	serviceInvitationSameEnd = 2 * time.Second
	// maxServiceInvitationsPruned is how many such links making one forgets.
	maxServiceInvitationsPruned = 100
)

// serviceInvitation is a service's invitation as its link's code finds it.
type serviceInvitation struct {
	TokenHash string `db:"token_hash"`
	Service   string `db:"service"`
	SourceID  string `db:"source_id"`
	Email     string `db:"email"`
	InviterID string `db:"inviter_id"`
	// ByOwner is the inviter's letting people in as one who runs what it is
	// to (account.AddressInvitation.ByOwner), whose mail keeps an owner's
	// limits (invitation_mail_line.go).
	ByOwner   bool   `db:"by_owner"`
	Place     string `db:"place"`
	Next      string `db:"next"`
	ExpiresAt int64  `db:"expires_at"`
	// Timed is the service's saying itself how long the link works
	// (account.AddressInvitation.Lifetime), which the one it has then follows.
	Timed bool `db:"-"`
}

const serviceInvitationColumns = `[[token_hash]], [[service]], [[source_id]], [[email]], [[inviter_id]], [[by_owner]], [[place]], [[next]], [[expires_at]]`

// join is the invitation as an account it let in keeps it (account_joins.go).
func (invitation serviceInvitation) join() accountJoin {
	kind := accountJoinServiceLink
	if invitation.Email != "" {
		kind = accountJoinServiceEmail
	}
	return accountJoin{Kind: kind, Service: invitation.Service, InviterID: invitation.InviterID}
}

// ended is why the invitation lets no one in once it doesn't: a link was
// turned off, or is past its time; one to an address was withdrawn, taken or
// is past its time, where its service says how it ended (asked), and keeps one
// line of every way otherwise, as the documents' email invitations do.
func (invitation serviceInvitation) ended(past bool, asked serviceInvitationsAsked) error {
	switch {
	case asked.end == account.InvitationTakenOut:
		return invitationEnded{nameInvitationTakenOut}
	case invitation.Email == "" && !past:
		return invitationEnded{inviteLinkOff}
	case asked.end == account.InvitationWithdrawn:
		return invitationEnded{nameInvitationWithdrawn}
	case asked.end == account.InvitationTaken:
		return invitationEnded{nameInvitationUsed}
	case past && (asked.told || invitation.Email == ""):
		return invitationEnded{inviteLinkExpired}
	}
	return invitationEnded{serviceInvitationUnusable}
}

// loadServiceInvitation is the invitation a code opens; a code no
// invitation has says so.
func loadServiceInvitation(app core.App, token string) (serviceInvitation, error) {
	invitation := serviceInvitation{}
	err := app.DB().NewQuery(`SELECT ` + serviceInvitationColumns + ` FROM {{` + serviceInvitationsTable + `}} WHERE [[token_hash]] = {:hash}`).
		Bind(dbx.Params{"hash": invitationCodeHash(token)}).One(&invitation)
	if errors.Is(err, sql.ErrNoRows) {
		return serviceInvitation{}, invitationEnded{inviteLinkUnknown}
	}
	return invitation, err
}

// admitServiceInvitation is what a service's invitation admits for email
// ("" where the caller has no address): nothing for another address than an
// invitation's own, past its time, or once its service, asked just before
// (asked), says it no longer waits.
func admitServiceInvitation(app core.App, token, email string, now time.Time, asked serviceInvitationsAsked) (signupAdmission, error) {
	invitation, err := loadServiceInvitation(app, token)
	if err != nil {
		return signupAdmission{}, err
	}
	if invitation.Email != "" && invitation.Email != normalizePageShareEmail(email) {
		return signupAdmission{}, invitation.ended(false, serviceInvitationsAsked{})
	}
	if invitation.ExpiresAt <= now.UnixMilli() {
		return signupAdmission{}, invitation.ended(true, asked)
	}
	if asked.err != nil {
		return signupAdmission{}, asked.err
	}
	if !asked.waits(invitation) {
		return signupAdmission{}, invitation.ended(false, asked)
	}
	return signupAdmission{Invited: true, ProvesEmail: invitation.Email != "", Join: invitation.join()}, nil
}

// inviteServiceAddress makes the link of a service's invitation, or finds the
// one it has (account.Checks.InviteAddress). It never reads whether the
// address has an account, so neither its answer nor its time says so.
func inviteServiceAddress(ctx context.Context, app core.App, invitation account.AddressInvitation, now time.Time) (string, error) {
	service, invites := invitingService(invitation.Service)
	if !invites {
		return "", fmt.Errorf("the %q service registered no invitations", invitation.Service)
	}
	next, err := servicePlaceOf(service, invitation.Next)
	if err != nil {
		return "", err
	}
	email := ""
	if strings.TrimSpace(invitation.Email) != "" {
		address, ok := normalizeEmailIdentity(invitation.Email)
		if !ok {
			return "", account.ErrInvitedAddress
		}
		email = address
	}
	lifetime := invitation.Lifetime
	if lifetime == 0 {
		lifetime = account.InvitationLifetime
	}
	if invitation.ID == "" || len(invitation.ID) > maxServiceInvitationID || lifetime < 0 {
		return "", fmt.Errorf("the %s service's invitation has no ID of 1 to %d bytes, or a time before now", service.Name, maxServiceInvitationID)
	}
	if acts, err := accountMayAct(app, invitation.By); err != nil {
		return "", err
	} else if !acts {
		return "", fmt.Errorf("the %s service's invitation is sent by no account that may act", service.Name)
	}
	token := ""
	err = app.RunInTransaction(func(txApp core.App) error {
		token, err = ensureServiceInvitation(ctx, txApp, serviceInvitation{
			Service: service.Name, SourceID: invitation.ID, Email: email, InviterID: invitation.By, ByOwner: invitation.ByOwner,
			Place: notificationEmailLine(invitation.To, maxServiceInvitationPlace), Next: next, ExpiresAt: now.Add(lifetime).UnixMilli(),
			Timed: invitation.Lifetime != 0,
		}, now)
		return err
	})
	if err != nil {
		return "", err
	}
	return "/login?next=" + url.QueryEscape(next) + "#invitation=" + token, nil
}

// ensureServiceInvitation is the code of the invitation, made once: the one
// it has goes on while it works, its sender — and whether they let people in
// as its owner —, what it is to and its place as they are now. How long it
// works is as the service says now too, where it says (Timed), so a link
// given more time works that long wherever it was handed, though its first
// time passed; where the service says nothing, one past its time stays so,
// and another takes its place.
func ensureServiceInvitation(ctx context.Context, txApp core.App, invitation serviceInvitation, now time.Time) (string, error) {
	kept := struct {
		Email     string `db:"email"`
		Sealed    string `db:"token_cipher"`
		ExpiresAt int64  `db:"expires_at"`
	}{}
	key := dbx.Params{"service": invitation.Service, "source": invitation.SourceID}
	err := txApp.DB().NewQuery(`SELECT [[email]], [[token_cipher]], [[expires_at]] FROM {{` + serviceInvitationsTable + `}}
		WHERE [[service]] = {:service} AND [[source_id]] = {:source}`).WithContext(ctx).Bind(key).One(&kept)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err == nil && kept.Email != invitation.Email {
		return "", fmt.Errorf("the %s service's invitation names another address under the same ID", invitation.Service)
	}
	if err == nil && (invitation.Timed || kept.ExpiresAt > now.UnixMilli()) {
		ends := kept.ExpiresAt
		// Said as a time from now, the same end comes out a little off each time.
		if invitation.Timed && max(ends-invitation.ExpiresAt, invitation.ExpiresAt-ends) > serviceInvitationSameEnd.Milliseconds() {
			ends = invitation.ExpiresAt
		}
		if _, err := txApp.DB().NewQuery(`UPDATE {{` + serviceInvitationsTable + `}}
			SET [[inviter_id]] = {:inviter}, [[by_owner]] = {:owner}, [[place]] = {:place}, [[next]] = {:next}, [[expires_at]] = {:ends}
			WHERE [[service]] = {:service} AND [[source_id]] = {:source}
				AND ([[inviter_id]] <> {:inviter} OR [[by_owner]] <> {:owner} OR [[place]] <> {:place} OR [[next]] <> {:next} OR [[expires_at]] <> {:ends})`).
			WithContext(ctx).Bind(dbx.Params{
			"service": invitation.Service, "source": invitation.SourceID, "inviter": invitation.InviterID,
			"owner": invitation.ByOwner, "place": invitation.Place, "next": invitation.Next, "ends": ends,
		}).Execute(); err != nil {
			return "", err
		}
		return openInvitationCode(txApp, kept.Sealed)
	}
	// Links past their time, and the one this takes the place of, go.
	if _, err := txApp.DB().NewQuery(`DELETE FROM {{` + serviceInvitationsTable + `}} WHERE [[rowid]] IN (
			SELECT [[rowid]] FROM {{` + serviceInvitationsTable + `}} WHERE [[expires_at]] <= {:past} ORDER BY [[expires_at]] LIMIT {:limit})`).
		WithContext(ctx).Bind(dbx.Params{
		"past": now.Add(-serviceInvitationKeptPast).UnixMilli(), "limit": maxServiceInvitationsPruned,
	}).Execute(); err != nil {
		return "", err
	}
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	token := serviceInvitationTokenPrefix + base64.RawURLEncoding.EncodeToString(random)
	sealed, err := sealInvitationCode(txApp, token)
	if err != nil {
		return "", err
	}
	_, err = txApp.DB().NewQuery(`INSERT INTO {{` + serviceInvitationsTable + `}}
			([[token_hash]], [[token_cipher]], [[service]], [[source_id]], [[email]], [[inviter_id]], [[by_owner]], [[place]], [[next]], [[expires_at]], [[created_at]])
		VALUES ({:hash}, {:sealed}, {:service}, {:source}, {:email}, {:inviter}, {:owner}, {:place}, {:next}, {:expires}, {:now})
		ON CONFLICT ([[service]], [[source_id]]) DO UPDATE SET [[token_hash]] = excluded.[[token_hash]],
			[[token_cipher]] = excluded.[[token_cipher]], [[inviter_id]] = excluded.[[inviter_id]], [[by_owner]] = excluded.[[by_owner]],
			[[place]] = excluded.[[place]], [[next]] = excluded.[[next]],
			[[expires_at]] = excluded.[[expires_at]], [[created_at]] = excluded.[[created_at]], [[mailed_item]] = ''`).WithContext(ctx).Bind(dbx.Params{
		"hash": invitationCodeHash(token), "sealed": sealed, "service": invitation.Service, "source": invitation.SourceID,
		"email": invitation.Email, "inviter": invitation.InviterID, "owner": invitation.ByOwner, "place": invitation.Place, "next": invitation.Next,
		"expires": invitation.ExpiresAt, "now": now.UnixMilli(),
	}).Execute()
	return token, err
}

// servicePlaceOf is a place of the service's own an invitation leads to, or of
// one that runs on it (Service.Needs), as a drive file's in the office: a
// path under its prefix, with its query, never another address nor a path
// that climbs out of it; its first screen for none.
func servicePlaceOf(service Service, next string) (string, error) {
	if next == "" {
		return service.Prefix, nil
	}
	place, err := url.Parse(next)
	under := func(prefix string) bool {
		return strings.HasPrefix(next, prefix) && strings.HasPrefix(path.Clean(place.Path)+"/", prefix)
	}
	if err != nil || len(next) > maxServiceInvitationNextPath || strings.Contains(next, "\\") ||
		!under(service.Prefix) && !slices.ContainsFunc(mountedServices, func(one Service) bool { return one.Needs == service.Name && under(one.Prefix) }) {
		return "", fmt.Errorf("the %s service's invitation leads outside its own path %s", service.Name, service.Prefix)
	}
	return next, nil
}

// describeServiceInvitation is what the first screen says of a service's
// invitation: what it is to, the service, and who sent one to an address. A
// link anyone may have been given names no one, as a workspace's doesn't.
func describeServiceInvitation(app core.App, invitation serviceInvitation, response *signupInvitationResponse) error {
	response.WorkspaceName, response.Place = invitation.Place, invitation.Next
	response.Service, response.ServiceName = invitation.Service, serviceTitle(invitation.Service)
	if invitation.Email == "" {
		return nil
	}
	inviter, err := app.FindRecordById("users", invitation.InviterID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil {
		response.InviterName = strings.TrimSpace(inviter.GetString("name"))
	}
	return err
}

// serviceTitle is what people call a service, in the server's own words
// (Service.Title), on or off, or its name where it gave none or isn't
// mounted.
func serviceTitle(name string) string {
	for _, service := range mountedServices {
		if service.Name == name && service.Title != "" {
			return service.Title
		}
	}
	return name
}
