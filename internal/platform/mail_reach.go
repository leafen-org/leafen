package platform

import "context"

// Whom an app's mail goes to, asked by the mail as it is sent, and by an app
// before it says that one will come ("mail": true of leafen_people). Asked
// before, it is yes or no: no is for someone whose account has no address and
// someone who had enough of the app's mails alike, and which of the two it is
// stays theirs to say. It is what the app hears of the
// very mail it would send (mailSent.Left), of its own people alone, so asking
// tells it nothing that sending doesn't.

// mailGoes is the address a mail to someone goes to, and its digest; or left,
// why none does (mailSent.Left).
func (service *Service) mailGoes(ctx context.Context, app *installed, key []byte, to mailTo) (address, digest, left string, err error) {
	address = to.Email
	if to.Person != "" {
		reached, err := service.reaches(ctx, app, to.Person)
		if err != nil {
			return "", "", "", err
		}
		if !reached {
			return "", "", mailNotGiven, nil
		}
		if address, err = service.mailAddress(ctx, to.Person); err != nil {
			return "", "", "", err
		}
		if address == "" {
			return "", "", mailNone, nil
		}
	}
	digest = addressKey(key, address)
	stopped, err := service.mailStopped(ctx, app.manifest.ID, digest)
	if err != nil {
		return "", "", "", err
	}
	if stopped {
		return "", "", mailNone, nil
	}
	return address, digest, "", nil
}

// mailsReach says to which of some people a mail of the run's app goes now, as
// one asked for this moment would. Where the app sends none at all it is
// refused as that mail is (doorOpen), and so is a run someone with no account
// set going, which isn't told what became of its mail either.
func (service *Service) mailsReach(ctx context.Context, run performance, people []string) (map[string]bool, error) {
	if run.kind() == runOfGuest {
		return nil, saysNo(reasonGuests, "What someone with no account sets going isn't told whom a mail reaches.")
	}
	if err := service.doorOpen(ctx, run.app, "network.mail"); err != nil {
		return nil, err
	}
	key, err := service.mailKey(ctx)
	if err != nil {
		return nil, err
	}
	goes := make(map[string]bool, len(people))
	for _, person := range people {
		_, _, left, err := service.mailGoes(ctx, run.app, key, mailTo{Person: person})
		if err != nil {
			return nil, err
		}
		// No one's ID is no address a mail could go to either.
		goes[person] = person != "" && left == ""
	}
	return goes, nil
}
