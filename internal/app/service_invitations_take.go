package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// takeServiceInvitation is a service's invitation opened by an account
// signed in. One to an address is taken by the account that holds it, or
// that holds none and takes it, by the rules of the documents' email
// invitations (auth_invitation_take.go); another account hears it isn't for
// it. A link many may use is any account's. Its service then hears who came
// (tellServiceArrival), and the person goes on to the invitation's place.
//
// An invitation that no longer waits still goes on there for the account
// that holds its address, with nothing told: most often that person took it
// before and opens their mail's link again, and the service's own place
// says how it stands.
func takeServiceInvitation(app core.App, user *core.Record, token string, mailed, without bool, asked serviceInvitationsAsked, now time.Time) (invitationTakeResponse, error) {
	invitation, err := loadServiceInvitation(app, token)
	if err != nil {
		return invitationTakeResponse{}, err
	}
	response := invitationTakeResponse{Place: invitation.Next}
	admission, err := resolveSignupAdmission(app, token, invitation.Email, now, asked)
	if errors.Is(err, errSignupInvitationInvalid) && invitation.Email != "" {
		if held, heldErr := accountHoldsEmail(app, user.Id, invitation.Email); heldErr != nil {
			return invitationTakeResponse{}, heldErr
		} else if held {
			return response, nil
		}
	}
	if err != nil {
		return invitationTakeResponse{}, err
	}
	response.arrived = true
	if invitation.Email == "" {
		return response, nil
	}
	taken, err := settleInvitedAddress(app, user, token, invitation.Email, admission.Join, mailed, without, asked, now)
	if taken {
		response.addressTaken = invitation.Email
	}
	return response, err
}
