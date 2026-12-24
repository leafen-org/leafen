package platform

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/directory"
)

// Whom an app may be told of: the people the server's directory lets the
// person it works for find, by the very rule the drive's share dialog goes by
// (internal/directory's Visible), or in what it does by itself whom anyone
// here finds. Every way an app hears of people it doesn't already know goes
// through findsFor, and is told their ID and name alone.

// peopleSource is the server's directory as the platform asks it, and whether
// the drive, whose departments it keeps, is on.
type peopleSource struct {
	directory *directory.Directory
	drive     func(context.Context) bool
}

// UseDirectory hands the platform the server's directory. Without it no app
// is told of anyone.
func (service *Service) UseDirectory(shared *directory.Directory, driveOn func(context.Context) bool) {
	service.peopleFrom = peopleSource{directory: shared, drive: driveOn}
}

var errNoDirectory = errors.New("the server's people can't be read now")

// finds is whom a person finds.
func (service *Service) finds(ctx context.Context, userID string) (directory.Sight, error) {
	if service.peopleFrom.directory == nil {
		return directory.Sight{}, errNoDirectory
	}
	return service.peopleFrom.directory.Visible(ctx, userID)
}

// findsFor is whom a run finds: its person's own, or for one that is the
// app's whom anyone finds. A run someone with no account set going finds no one.
func (service *Service) findsFor(ctx context.Context, run performance) (directory.Sight, error) {
	switch kind := run.kind(); {
	case kind == runOfGuest:
		return directory.Sight{}, saysNo(reasonGuests, "What someone with no account sets going is told of no one here.")
	case kind == runOfPerson:
		return service.finds(ctx, run.person.UserID)
	case service.peopleFrom.directory == nil:
		return directory.Sight{}, errNoDirectory
	}
	return service.peopleFrom.directory.VisibleToApps(ctx)
}

// named is leafen_people for one run, which has the names of those people too
// where it asks for them ("names": true): of each the run finds, whether or
// not they may use the app, so one who left has none. A call that doesn't ask
// is answered as it always was (standing).
func (service *Service) named(run performance) appengine.HostFunc {
	standing := service.standing(run.app)
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := struct {
			People []string `json:"people"`
			Names  bool     `json:"names"`
		}{}
		if json.Unmarshal(payload, &asked) != nil || !asked.Names || len(asked.People) > maxStandingPeople {
			return standing(ctx, payload)
		}
		sight, err := service.findsFor(ctx, run)
		if err != nil {
			return nil, err
		}
		may, err := service.reachesAmong(ctx, run.app, asked.People)
		if err != nil {
			return nil, err
		}
		found, err := sight.ByID(ctx, asked.People...)
		if err != nil {
			return nil, err
		}
		names := make(map[string]string, len(found))
		for id, person := range found {
			names[id] = person.Name
		}
		return json.Marshal(map[string]any{"may": may, "names": names})
	}
}

// unitsReady says why the drive's departments can't be read here now, "" where
// they can: the drive is off, or people here don't find each other.
func (service *Service) unitsReady(ctx context.Context) string {
	if service.peopleFrom.directory == nil || service.peopleFrom.drive == nil || !service.peopleFrom.drive(ctx) {
		return reasonNotSet
	}
	if finding, err := service.peopleFrom.directory.Finding(ctx); err != nil {
		return reasonFailed
	} else if !finding {
		return reasonNotSet
	}
	return ""
}

// A list an app reads on goes on from where the directory's own ends, which
// names an account by its address: sealed, so that the app holds it without
// learning one.

func (service *Service) listSeal() (cipher.AEAD, error) {
	key := sha256.Sum256(append([]byte("leafen-app-list-v1\n"), service.screenKey...))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (service *Service) sealAfter(after string) (string, error) {
	seal, err := service.listSeal()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, seal.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(seal.Seal(nonce, nonce, []byte(after), nil)), nil
}

// openAfter is a sealed place in a list, false for one this server didn't give.
func (service *Service) openAfter(sealed string) (string, bool) {
	held, err := base64.RawURLEncoding.DecodeString(sealed)
	seal, failed := service.listSeal()
	if err != nil || failed != nil || len(held) < seal.NonceSize() {
		return "", false
	}
	after, err := seal.Open(nil, held[:seal.NonceSize()], held[seal.NonceSize():], nil)
	return string(after), err == nil
}
