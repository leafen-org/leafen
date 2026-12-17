package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// Whether a service's invitation still waits only the service knows
// (account.Invitations), and it keeps that in a file of its own. So it is
// asked just before the transaction that makes or lets in an account, never
// within it: the server's one writer waits for no service, and a service
// answering from a file its own write holds, while that write waits for the
// server, holds neither up. An invitation withdrawn in the instant between
// is as one withdrawn the instant after. The service has a few seconds to
// answer; one that doesn't, or isn't there, lets no one in and the code
// stays unused, to open again once it answers.

const (
	// serviceInvitationAnswerWait is how long a service has to answer, or to
	// take in who came.
	serviceInvitationAnswerWait = 3 * time.Second
	// maxAddressServiceInvitations is how many of an address's invitations
	// are asked about when it signs up without one's link.
	maxAddressServiceInvitations = 10
	// invitationServiceAway is the cause an invitation is refused for while
	// its service doesn't answer.
	invitationServiceAway = "invitationServiceAway"
)

var errInvitationServiceAway = errors.New("an invitation's service doesn't answer")

// serviceInvitationsAsked is what services said, just now, of the
// invitations a sign-up or a sign-in goes by: those that wait, and why one
// couldn't be asked.
type serviceInvitationsAsked struct {
	waiting []serviceInvitation
	err     error
}

// waits is whether the service said the invitation, as its code finds it
// now, lets someone in.
func (asked serviceInvitationsAsked) waits(invitation serviceInvitation) bool {
	for _, waiting := range asked.waiting {
		if waiting.TokenHash == invitation.TokenHash {
			return true
		}
	}
	return false
}

// forAddress is a service's waiting invitation to an address, the one made
// last.
func (asked serviceInvitationsAsked) forAddress(email string) (serviceInvitation, bool) {
	for _, waiting := range asked.waiting {
		if waiting.Email != "" && waiting.Email == email {
			return waiting, true
		}
	}
	return serviceInvitation{}, false
}

// askServiceInvitations asks about the service's invitation the code token
// opens, or, without a code, about those to the address. A code of the
// documents' own asks no service.
func askServiceInvitations(ctx context.Context, app core.App, token, email string) serviceInvitationsAsked {
	invitations := []serviceInvitation{}
	token = strings.TrimSpace(token)
	var err error
	switch {
	case strings.HasPrefix(token, serviceInvitationTokenPrefix):
		var invitation serviceInvitation
		invitation, err = loadServiceInvitation(app, token)
		invitations = append(invitations, invitation)
	case token == "" && strings.TrimSpace(email) != "":
		err = app.DB().NewQuery(`SELECT ` + serviceInvitationColumns + ` FROM {{` + serviceInvitationsTable + `}}
			WHERE [[email]] = {:email} AND [[expires_at]] > {:now} ORDER BY [[created_at]] DESC, [[token_hash]] LIMIT {:limit}`).
			WithContext(ctx).Bind(dbx.Params{
			"email": normalizePageShareEmail(email), "now": time.Now().UnixMilli(), "limit": maxAddressServiceInvitations,
		}).All(&invitations)
	}
	if errors.Is(err, errSignupInvitationInvalid) {
		// No invitation has the code, which its reader says.
		return serviceInvitationsAsked{}
	}
	if err != nil {
		return serviceInvitationsAsked{err: err}
	}
	asked := serviceInvitationsAsked{}
	// A service that didn't answer about one of an address's invitations isn't
	// waited for again about the next.
	away := map[string]bool{}
	for _, invitation := range invitations {
		if away[invitation.Service] {
			continue
		}
		waits, err := serviceInvitationWaits(ctx, invitation)
		if err != nil {
			away[invitation.Service] = true
			logDurableJobDiagnostic(app, errorCodeSignupPolicyUnavailable, newDiagnosticReference(), "", "service_invitation.ask", invitation.Service, err)
			asked.err = fmt.Errorf("%w: %w", errInvitationServiceAway, err)
		} else if waits {
			asked.waiting = append(asked.waiting, invitation)
		}
	}
	return asked
}

// invitingService is the mounted service of a name that makes invitations.
func invitingService(name string) (Service, bool) {
	for _, service := range services {
		if service.Name == name && service.Invitations.Waits != nil {
			return service, true
		}
	}
	return Service{}, false
}

// serviceInvitationWaits asks the invitation's service whether it still lets
// someone in.
func serviceInvitationWaits(ctx context.Context, invitation serviceInvitation) (bool, error) {
	service, mounted := invitingService(invitation.Service)
	if !mounted {
		return false, errors.New("the service isn't mounted")
	}
	return answerInTime(ctx, func(ctx context.Context) (bool, error) {
		if service.Answers != nil && !service.Answers(ctx) {
			return false, errors.New("the service is off")
		}
		return service.Invitations.Waits(ctx, invitation.SourceID)
	})
}

// tellServiceArrival tells the service of the invitation the code token
// opens who came by it, once the server's write is done, whether or not the
// browser still waits. The person is in whatever the service says: a failure
// is recorded, and the link opened again tells it once more.
func tellServiceArrival(ctx context.Context, app core.App, token, userID string, made bool) {
	if !strings.HasPrefix(token, serviceInvitationTokenPrefix) {
		return
	}
	invitation, err := loadServiceInvitation(app, token)
	if err == nil {
		service, mounted := invitingService(invitation.Service)
		if mounted && service.Invitations.Arrived == nil {
			return
		}
		_, err = answerInTime(context.WithoutCancel(ctx), func(ctx context.Context) (bool, error) {
			if !mounted {
				return false, errors.New("the service isn't mounted")
			}
			company, err := ofCompany(ctx, app, userID)
			if err != nil {
				return false, err
			}
			return true, service.Invitations.Arrived(ctx, account.Arrival{ID: invitation.SourceID, UserID: userID, New: made, Company: company})
		})
	}
	if err != nil {
		logDurableJobDiagnostic(app, errorCodeSignupPolicyUnavailable, newDiagnosticReference(), "", "service_invitation.arrive", invitation.Service, err)
	}
}

// answerInTime asks a service and waits only so long, whether or not it
// minds its context; one that panics answered an error.
func answerInTime[T any](ctx context.Context, ask func(context.Context) (T, error)) (T, error) {
	asking, cancel := context.WithTimeout(ctx, serviceInvitationAnswerWait)
	defer cancel()
	type answer struct {
		said T
		err  error
	}
	answers := make(chan answer, 1)
	go func() {
		given := answer{}
		defer func() {
			if failure := recover(); failure != nil {
				given = answer{err: fmt.Errorf("the service panicked: %v", failure)}
			}
			answers <- given
		}()
		given.said, given.err = ask(asking)
	}()
	var none T
	select {
	case given := <-answers:
		return given.said, given.err
	case <-asking.Done():
		if err := ctx.Err(); err != nil {
			return none, err
		}
		return none, fmt.Errorf("the service didn't answer in %s", serviceInvitationAnswerWait)
	}
}
