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
	// end is how the invitation a code opens stands for whoever opened it,
	// where it lets no one in and its service says (told).
	end  account.InvitationEnd
	told bool
	err  error
	// vouched is that whoever sent the invitation is one of the company's
	// people (invitationVouches).
	vouched bool
	// join is the invitation a sign-up goes by, as it was found then, with
	// whether it lets in someone from outside (askNewcomerInvitations), and
	// joinErr why that couldn't be read.
	join    accountJoin
	joinErr error
	// address is the one the sign-up goes by, without a code.
	address string
}

// lettingIn is the invitation that let someone in, with whether they are
// from outside by it. Another than was asked of, which came in the instant
// between, goes by what the documents know.
func (asked serviceInvitationsAsked) lettingIn(app core.App, join accountJoin) (accountJoin, error) {
	known := asked.join
	known.FromOutside = false
	if asked.joinErr == nil && known == join {
		return asked.join, nil
	}
	outside, err := newcomerFromOutside(context.Background(), app, join, asked.address, noServiceStandings)
	join.FromOutside = outside
	return join, errors.Join(asked.joinErr, err)
}

// newcomerFromOutside says whether what someone new came by lets them in
// from outside, and nothing of the company's waits for the address they are
// let in by, where they came by that alone, which proves it theirs. Whoever
// has a code may not be whom it was sent to.
func newcomerFromOutside(ctx context.Context, app core.App, join accountJoin, address string, ask askStandings) (bool, error) {
	outside, err := letInFromOutside(ctx, app, join, ask)
	if err != nil || !outside {
		return false, err
	}
	awaited, err := awaitedByCompany(ctx, app, address, ask)
	return err == nil && !awaited, err
}

// askNewcomerInvitations asks the services' part of what someone signs up
// by, a code's token or their address (askServiceInvitations), and whether
// whoever lets them in by it is from outside, which the services say too.
func askNewcomerInvitations(ctx context.Context, app core.App, token, email string) serviceInvitationsAsked {
	asked := askServiceInvitations(ctx, app, token, email)
	if token = strings.TrimSpace(token); token == "" {
		asked.address = email
		asked.join, asked.joinErr = admittedAddressJoin(app, email, asked)
	} else {
		invited, err := invitedAddress(app, token)
		if invited == "" {
			invited = email
		}
		admission := signupAdmission{}
		if err == nil {
			admission, err = resolveSignupAdmission(app, token, invited, time.Now(), asked)
		}
		// dropped read: a code that lets no one in, or can't be read, is refused where it is taken, with why
		if err == nil {
			asked.join = admission.Join
		}
	}
	if asked.joinErr == nil {
		asked.join.FromOutside, asked.joinErr = newcomerFromOutside(ctx, app, asked.join, asked.address, askServiceStandings)
	}
	return asked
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
	return askServiceInvitationsFor(ctx, app, token, email, "")
}

// askServiceInvitationsFor asks them for the account that opens the code
// signed in ("" for someone with none).
func askServiceInvitationsFor(ctx context.Context, app core.App, token, email, userID string) serviceInvitationsAsked {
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
		if err == nil && token != "" && (!waits || invitation.ExpiresAt <= time.Now().UnixMilli()) {
			asked.end, asked.told, err = serviceInvitationEnd(ctx, invitation, userID)
		}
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
	for _, service := range servicesOn() {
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

// serviceInvitationEnd asks the invitation's service, which just answered
// whether it waits, how one that lets no one in stands for whoever opened
// it; false from one that doesn't say (account.Invitations.Ended).
func serviceInvitationEnd(ctx context.Context, invitation serviceInvitation, userID string) (account.InvitationEnd, bool, error) {
	service, mounted := invitingService(invitation.Service)
	if !mounted || service.Invitations.Ended == nil {
		return "", false, nil
	}
	end, err := answerInTime(ctx, func(ctx context.Context) (account.InvitationEnd, error) {
		return service.Invitations.Ended(ctx, invitation.SourceID, userID)
	})
	return end, err == nil, err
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
