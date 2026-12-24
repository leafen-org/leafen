package platform

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// Whether this server would install a package at all, by everything it can
// tell before anything is done: what the package's address holds, whose key
// signed the version it follows, what tables it brings, how far the data kept
// for it has gone, and whether a trusted list took it back. It is looked at
// before an administrator reviews a package, and before their agent's
// question about one, so no one is asked for a yes that leads nowhere; the
// install looks again (install), as what is installed may change meanwhile.

// installsHere is why a package can't be installed here, nil for one that can.
func (service *Service) installsHere(ctx context.Context, pack Package) error {
	if err := service.follows(ctx, pack); err != nil {
		return err
	}
	if err := service.tablesFit(pack); err != nil {
		return err
	}
	// dropped read: unread, the install itself says how far the data has gone
	if kept, err := stepsKept(ctx, service.appFile(pack.Manifest.Slug)); err == nil {
		return errors.Join(stepsFit(kept, len(pack.Manifest.Storage.Migrations)), service.stepsSame(ctx, pack.Manifest, kept))
	}
	return nil
}

// refusedFirst is the refusal an install of a package would answer whatever
// its administrator said, nil for one it would go on with.
func (service *Service) refusedFirst(ctx context.Context, pack Package) *account.AppRefusal {
	if err := service.installsHere(ctx, pack); err != nil {
		return installRefusal(pack, err)
	}
	return service.revokedRefusal(ctx, pack)
}

// stepsFit refuses a version that knows fewer steps than its data has taken.
func stepsFit(taken, known int) error {
	if taken > known {
		return fmt.Errorf("%w: it has %d steps and this version knows %d, and a version can't take steps back", errDataAhead, taken, known)
	}
	return nil
}

// stepsKept is how many steps the data at an app's address has taken, by a
// look of its own: the app's one connection may be long at its work.
func stepsKept(ctx context.Context, path string) (int, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	db, err := datafiles.OpenDatabase("file:" + path + "?mode=ro&_pragma=busy_timeout(1000)&_pragma=query_only(1)")
	if err != nil {
		return 0, err
	}
	defer func() { _ = db.Close() }()
	taken := 0
	return taken, db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&taken)
}

// refuseInstall says why a package isn't installed.
func refuseInstall(response http.ResponseWriter, pack Package, err error) {
	refuseAs(response, installRefusal(pack, err))
}

func installRefusal(pack Package, err error) *account.AppRefusal {
	place := Prefix + pack.Manifest.Slug + "/"
	conflict := func(code, message string) *account.AppRefusal {
		return &account.AppRefusal{Status: http.StatusConflict, Body: refusalBody(code, message)}
	}
	switch {
	case errors.Is(err, errOtherApp):
		return conflict("slug_taken", "Another app is installed at "+place+".")
	case errors.Is(err, errOtherSlug):
		return conflict("installed_elsewhere", "This app is installed already, under another slug.")
	case errors.Is(err, errKeptData):
		return conflict("slug_kept", "Another app was removed from "+place+" and its data is still kept; "+
			"this app can take the address once that data is deleted.")
	case errors.Is(err, errOtherSigner):
		return conflict("signer_changed", "Another key signed the version this one follows; it must be signed by the same one.")
	case errors.Is(err, errStepChanged):
		return conflict("step_changed", err.Error())
	case errors.Is(err, errDataAhead):
		return conflict("data_ahead", err.Error())
	}
	return &account.AppRefusal{Status: http.StatusBadRequest, Body: refusalBody("install_failed", err.Error())}
}
