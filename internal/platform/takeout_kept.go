package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// How a bundle of an app's data taken out is made behind its request, how long
// it stays, and what a start makes of those the server had as it stopped.

// runTakeout begins the making of a bundle behind the request. The caller holds mu.
func (service *Service) runTakeout(held *heldTakeout) error {
	all, opening := service.takeouts, service.openings.Now()
	held.Tries++
	if err := held.write(); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(opening)
	held.stop = stop
	all.held[held.ID] = held
	opening.Go("an app's data taken out", func() {
		defer stop()
		// The server's stop doesn't wait for one: it is made anew as the server starts again.
		ended := make(chan struct{})
		defer close(ended)
		go func() {
			select {
			case <-opening.Stopping():
				stop()
			case <-ended:
			}
		}()
		made, err := takeoutHolds{}, error(nil)
		var parts []takeoutPart
		moment := time.Time{}
		held.waits.Store(true)
		select {
		case all.one <- struct{}{}:
			held.waits.Store(false)
			if !guarded("an app's data taken out", func() { made, parts, moment, err = service.makeTakeout(ctx, held) }) {
				err = errors.New("the making stopped on a defect")
			}
			<-all.one
		case <-ctx.Done():
			err = ctx.Err()
		}
		if opening.Over() && ctx.Err() != nil {
			// Stopped as the server was told to stop, which isn't a try that broke.
			held.clear()
			held.Tries--
			// dropped write: it counts as a try then
			_ = held.write()
			return
		}
		service.endTakeout(held, made, parts, moment, err)
	})
	return nil
}

// endTakeout has a bundle say it is made, or why it isn't.
func (service *Service) endTakeout(held *heldTakeout, made takeoutHolds, parts []takeoutPart, moment time.Time, err error) {
	all := service.takeouts
	all.mu.Lock()
	defer all.mu.Unlock()
	if all.held[held.ID] != held {
		return // let go of meanwhile, its folder with it
	}
	held.takeoutHolds, held.Parts, held.Moment = made, parts, moment
	held.State, held.Ends = takeoutReady, time.Now().UTC().Add(takeoutLife)
	if err == nil {
		err = held.write()
	}
	if err != nil {
		held.State, held.Why, held.Parts = takeoutFailed, reasonFailed, nil
		if errors.Is(err, errTakeoutDisk) {
			held.Why = reasonDiskLow
		}
		panicLog.Error("leafen app's data wasn't taken out", "service", Name, "app", held.AppID, "error", err)
		held.clear()
		// dropped write: it is gone with the next start then, as one half made
		_ = held.write()
	} else {
		service.noteTakeout(service.openings.Now(), held.takeout, didTakeOut, 0)
	}
	service.letGoAt(held, held.Ends)
	service.tellTakenOut(held.takeout)
}

// tellTakenOut tells whoever asked for a bundle that it is made, or isn't,
// where it took long enough for them to have gone on to something else.
func (service *Service) tellTakenOut(kept takeout) {
	if service.checks.TellPeople == nil || time.Since(kept.At) < takeoutTold {
		return
	}
	kind, slug := account.AppDataReady, kept.Slug
	if kept.State == takeoutFailed {
		kind = account.AppDataFailed
	}
	if _, held := service.app(slug); !held {
		slug = "" // removed: its data is in the list alone
	}
	opening := service.openings.Now()
	target := adminPage(slug) + "&export=" + url.QueryEscape("app:"+kept.Slug)
	if service.managesHanded(opening, kept.AppID, kept.UserID) {
		// Whoever it was passed on to has it in the window of its management, over its own page.
		target = Prefix + kept.Slug + "/" + manageAsked
	}
	opening.Go("telling that an app's data was taken out", func() {
		defer guardedExit("telling that an app's data was taken out")
		// dropped write: the window says the same once it is opened again
		_ = service.checks.TellPeople(opening, []string{kept.UserID}, account.AppNotice{Kind: kind, Key: kept.ID, Names: kept.Names, Target: target})
	})
}

// write keeps what a bundle says in its folder, whole or not at all.
func (held *heldTakeout) write() error {
	raw, err := json.Marshal(held.takeout)
	if err != nil {
		return err
	}
	path := filepath.Join(held.folder, takeoutAbout)
	if err := os.WriteFile(path+".new", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// clear takes all out of a bundle's folder but what it says.
func (held *heldTakeout) clear() {
	entries, _ := os.ReadDir(held.folder)
	for _, entry := range entries {
		if entry.Name() != takeoutAbout {
			_ = os.RemoveAll(filepath.Join(held.folder, entry.Name()))
		}
	}
}

// letGo ends a bundle, and its making where it is being made. The caller holds mu.
func (all *takeouts) letGo(held *heldTakeout) {
	delete(all.held, held.ID)
	if held.stop != nil {
		held.stop()
	}
	if held.ending != nil {
		held.ending.Stop()
	}
	_ = os.RemoveAll(held.folder)
}

// letGoAt has a bundle go at a time. The caller holds mu.
func (service *Service) letGoAt(held *heldTakeout, at time.Time) {
	if held.ending != nil {
		held.ending.Stop()
	}
	held.ending = time.AfterFunc(time.Until(at), func() {
		defer guardedExit("an app's data taken out let go of")
		service.takeouts.mu.Lock()
		defer service.takeouts.mu.Unlock()
		if service.takeouts.held[held.ID] == held {
			service.takeouts.letGo(held)
		}
	})
}

// dropTakeoutsEnded lets go of the bundles of an app whose people may take its
// data out no more, those being made too, as who manages it changed: what an
// administrator took out before they passed it on, or one of its managers before
// that ended.
func (service *Service) dropTakeoutsEnded(ctx context.Context, appID string) {
	all := service.takeouts
	all.mu.Lock()
	held := map[string]string{}
	for _, each := range all.held {
		if each.AppID == appID {
			held[each.ID] = each.UserID
		}
	}
	all.mu.Unlock()
	for id, userID := range held {
		// One that can't be asked stays: nothing is given of it without asking again.
		if may, err := service.mayTakeOut(ctx, appID, userID); may || err != nil {
			continue
		}
		all.mu.Lock()
		if each, there := all.held[id]; there {
			all.letGo(each)
		}
		all.mu.Unlock()
	}
}

// dropTakeoutsOf lets go of all someone took out, their account gone.
func (service *Service) dropTakeoutsOf(userID string) {
	service.takeouts.mu.Lock()
	defer service.takeouts.mu.Unlock()
	for _, held := range service.takeouts.held {
		if held.UserID == userID {
			service.takeouts.letGo(held)
		}
	}
}

// startTakeouts reads the bundles the server had as it stopped: one made is
// there still until its time, one it was making is made anew from the start,
// and what is left of any other goes.
func (service *Service) startTakeouts(ctx context.Context) {
	all, root := service.takeouts, datafiles.Scratch(service.folder, takeoutsFolder)
	all.mu.Lock()
	defer all.mu.Unlock()
	for _, held := range all.held {
		if held.ending != nil {
			held.ending.Stop()
		}
	}
	all.held = map[string]*heldTakeout{}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		held := &heldTakeout{folder: filepath.Join(root, entry.Name())}
		raw, err := os.ReadFile(filepath.Join(held.folder, takeoutAbout))
		if err == nil {
			err = json.Unmarshal(raw, &held.takeout)
		}
		if err == nil {
			// Whoever may no more, or is no one here since the server's data was replaced, leaves nothing.
			may, unread := service.mayTakeOut(ctx, held.AppID, held.UserID)
			if err = unread; !may && err == nil {
				err = errors.New("no one's here")
			}
		}
		if err != nil || held.ID != entry.Name() || held.State != takeoutMaking && !time.Now().Before(held.Ends) {
			_ = os.RemoveAll(held.folder)
			continue
		}
		if held.State != takeoutMaking {
			all.held[held.ID] = held
			service.letGoAt(held, held.Ends)
			continue
		}
		held.clear()
		if held.Tries < takeoutTries && service.runTakeout(held) == nil {
			continue
		}
		held.State, held.Why, held.Ends = takeoutFailed, reasonFailed, time.Now().UTC().Add(takeoutLife)
		all.held[held.ID] = held
		// dropped write: the next start says the same
		_ = held.write()
		service.letGoAt(held, held.Ends)
	}
}
