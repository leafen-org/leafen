package app

import (
	"context"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// A link of what is put on the web gives what the web shows from then on, not
// from when someone next takes by it: where no one did until publishing was
// turned off, it would go back to what its maker saw before, which may be more
// than the web ever showed, where it has to stop (takeLinkStandingOf). So the
// links are looked over as sharing changes and as a site's pages are all found,
// and a link whose window says it goes with its site is kept so there and then
// (answerTakeLink). Looking them over takes a while after that, longer the more
// links there are and the larger what they share: so they are once more in the
// very change that takes a site down, or a page off it (keepTakeLinksWithSites).

const takeLinkSitesStoreKey = "leafen.takeLinkSites"

// takeLinksHearSites has the links looked over soon, for what is on the web by
// now; nothing where the server isn't up.
func takeLinksHearSites(app core.App) {
	wake, ok := app.Store().Get(takeLinkSitesStoreKey).(chan struct{})
	if !ok {
		return
	}
	select {
	case wake <- struct{}{}:
	default:
	}
}

// startTakeLinkSites looks the links over as the server starts, for what was
// published as the last one stopped, and as it is told to, until ctx ends.
func startTakeLinkSites(ctx context.Context, app core.App) {
	wake := make(chan struct{}, 1)
	app.Store().Set(takeLinkSitesStoreKey, wake)
	go runGuardedLoop(ctx, app, "take links of what is published", make(chan struct{}), func(ctx context.Context, done chan struct{}) {
		defer close(done)
		for {
			if err := followTakeLinkSites(ctx, app); err != nil && ctx.Err() == nil {
				app.Logger().Warn("take links of what is published weren't all looked over", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-wake:
			}
		}
	})
}

// followTakeLinkSites has every link whose things are all on the web by now go with their site.
func followTakeLinkSites(ctx context.Context, app core.App) error {
	links := []storedTakeLink{}
	if err := app.DB().NewQuery(`SELECT ` + takeLinkColumns + ` FROM {{leafen_take_links}} WHERE [[follows]]!='site' AND [[state]]!='off'`).All(&links); err != nil {
		return err
	}
	var failed error
	for _, link := range links {
		if err := ctx.Err(); err != nil {
			return errors.Join(failed, err)
		}
		standing, err := takeLinkStandingOf(ctx, app, link)
		if err == nil {
			_, err = followTakeLinkSite(app, link, standing)
		}
		if err != nil && !errors.Is(err, errTakeLinkGone) {
			failed = errors.Join(failed, fmt.Errorf("take link %s: %w", link.ID, err))
		}
	}
	return failed
}

// keepTakeLinksWithSites has every link whose things a site shows now go with
// it, in the change that is about to take the site down or a page off it: read
// there, nothing comes between. Only the pages are on the web as they go to
// another Leafen, whoever may share them by now.
func keepTakeLinksWithSites(txApp core.App) error {
	links := []storedTakeLink{}
	if err := txApp.DB().NewQuery(`SELECT ` + takeLinkColumns + ` FROM {{leafen_take_links}} WHERE [[follows]]!='site' AND [[state]]!='off'`).All(&links); err != nil {
		return err
	}
	asked := map[bringin.Thing]bool{}
	for _, link := range links {
		things, err := link.things()
		if err != nil {
			// It names nothing any more, and gives nothing: no reason to leave a site up.
			txApp.Logger().Warn("what a take link shares isn't to be read", "linkId", link.ID, "error", err)
			continue
		}
		shown := len(things) > 0
		for _, thing := range things {
			on, known := asked[thing]
			if !known {
				if on, err = pagesShownOnSite(txApp, thing); err != nil {
					return fmt.Errorf("take link %s: %w", link.ID, err)
				}
				asked[thing] = on
			}
			if shown = shown && on; !shown {
				break
			}
		}
		if shown {
			if err := keepTakeLinkWithSite(txApp, link); err != nil {
				return fmt.Errorf("take link %s: %w", link.ID, err)
			}
		}
	}
	return nil
}
