package v3

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
)

// LinkAsker refuses one who asks about the drive's links from another
// service — what they show them, who can't open one — where the drive refuses
// their own requests (person): a person whose drive is turned off, an
// agent's or app's key where the organization keeps apps from the drive
// (Drive SDK), an installed app the person's unit keeps from it (appAllows).
// A refusal is a servicelinks.Refusal; any other error is a read that failed.
func (api *API) LinkAsker(ctx context.Context, asker account.Identity) error {
	err := api.serviceAllows(ctx, asker.UserID, asker.Key())
	if err == nil && asker.App.ID != "" {
		err = api.appAllows(ctx, asker.UserID, asker.App.ID)
	}
	var said *apiError
	if errors.As(err, &said) {
		return linkRefusal(said)
	}
	return err
}
