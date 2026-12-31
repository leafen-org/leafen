package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// How what someone shares stands (bringin.Service's Stands), asked each time
// its link is taken from: whether they may share it still, and whether it is as
// it was. Nothing of the apps' is ever on the web, so none of it is public.
//
// Of an app it is which package is installed.

// markOf is one word for several, another for any other.
func markOf(parts ...string) string {
	raw, _ := json.Marshal(parts)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (service *Service) appStands(ctx context.Context, by account.Identity, id string) (bringin.Standing, error) {
	app, err := service.sharesApp(ctx, by, id)
	if err == nil {
		err = app.unshared()
	}
	if err != nil {
		return bringin.Standing{}, err
	}
	how := "package"
	if from := app.source; from.Kind == sourceCatalog && from.Reviewed {
		how = "listed"
	} else if app.unkept {
		how = "repo " + from.Repo + " " + from.Tag
	}
	return bringin.Standing{Reach: markOf(app.whole.ID), Mark: markOf(app.whole.ID, app.whole.Version, app.digest, app.signedBy, how)}, nil
}

// setupStands says only that they may share it still. What it is now its app
// alone knows, which would run each time someone takes by the link: so its link
// gives what it was when it was made, until it is made again (Kind.Follows).
func (service *Service) setupStands(ctx context.Context, by account.Identity, id string) (bringin.Standing, error) {
	app, setup, which, err := service.sharesSetup(ctx, by, id)
	if err != nil {
		return bringin.Standing{}, err
	}
	return bringin.Standing{Reach: markOf(app.whole.ID, setup.Key, which)}, nil
}
