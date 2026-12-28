package platform

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
)

// Invitations an app sends in the name of one of its people. A date in a mail
// (leafen_mail's ics) names who organizes it, by their ID: the reader's
// calendar then asks them to accept, and their answers go to the organizer's
// own mail. That gives a person's name and mail address to whoever is
// invited, so it is one of what an app does as its person (uses.invitations):
// the administrator reads it before the app is installed, each person lets it
// or not in the one window they let an app in, and takes it back there. The
// app never learns the address. Where they don't let it, the date goes along
// as one nobody organizes: the mail matters more than the asking.

// invitations is what letting it means, as each person reads it.
var invitations = account.AppService{Name: account.AppInvitations, Title: "Invitations",
	Says: func(account.AppMay) meant.Line { return meant.InvitationsShowYourAddress }}

// invites says whether the manifest has the app send invitations in its people's names.
func (manifest Manifest) invites() bool {
	return manifest.Uses.Services[account.AppInvitations] == account.AppChanges
}

func (manifest Manifest) checkInvitations() error {
	may, asked := manifest.Uses.Services[account.AppInvitations]
	switch {
	case !asked:
		return nil
	case may != account.AppChanges:
		return errors.New(`uses.invitations is "change": the app sends invitations in its person's name`)
	case partOf(manifest.Network).Mail == nil:
		return errors.New("uses.invitations are sent by mail: the manifest says whom the app mails (network.mail)")
	}
	return nil
}

// organizer is who a date in a mail is from, as whoever gets it reads them:
// its organizer's name and mail address where they let the app invite in their
// name, may use it still, and the address is known to be theirs — proven, or
// given them by the administrator or the company, and not one they only typed
// —, else the app's name alone.
func (service *Service) organizer(ctx context.Context, app *installed, userID, name string) (delivery.Sender, error) {
	none := delivery.Sender{Name: name}
	if userID == "" || !app.manifest.invites() || service.checks.Accounts == nil {
		return none, nil
	}
	if reached, err := service.reaches(ctx, app, userID); err != nil || !reached {
		return none, err
	}
	held, err := service.allowed(ctx, app, userID)
	if err != nil || held[account.AppInvitations] != account.AppChanges {
		return none, err
	}
	found, err := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil || len(found) != 1 || !plainAddress(found[0].Email) ||
		!slices.ContainsFunc(found[0].Vouched, func(each string) bool { return strings.EqualFold(each, found[0].Email) }) {
		return none, err
	}
	called := oneLine(found[0].Name)
	if called == "" {
		called = found[0].Email
	}
	return delivery.Sender{Name: called, Address: found[0].Email}, nil
}
