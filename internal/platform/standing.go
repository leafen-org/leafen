package platform

import "errors"

// How an installed app stands — the version installed, who may use it,
// whether it is stopped — is kept twice: in platform.db for the next start,
// and in memory, where every request reads it (installed). Two of these may
// change at one moment: the platform stops an app by itself, refused too
// often or revoked by a catalog, as the administrator gives it to a group or
// installs its next version. So every change goes through here, one at a
// time and from how the app stands by then: what is written and what is held
// stay the same, and no change takes back another's.

// errOtherwise is a change that no longer fits how the app stands.
var errOtherwise = errors.New("the app stands otherwise now")

// change makes a change of how the app installed under a slug stands. write
// is given the app as it stands, nil where none is installed; it writes the
// change to platform.db and answers the app as it stands from then on, nil
// for one removed. Where it fails, nothing changes. Every other change waits
// for it, a stop among them, so it only writes: what takes longer, as an
// app's own steps may, comes before. Everyone's open screens hear of it once
// it stands.
func (service *Service) change(slug string, write func(now *installed) (*installed, error)) (*installed, error) {
	next, err := service.changeOne(slug, write)
	if err == nil {
		service.appsChanged()
	}
	if err == nil && next != nil {
		service.readySoon(next)
	}
	return next, err
}

func (service *Service) changeOne(slug string, write func(now *installed) (*installed, error)) (*installed, error) {
	service.changing.Lock()
	defer service.changing.Unlock()
	now, _ := service.app(slug)
	next, err := write(now)
	if err != nil {
		return nil, err
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if next == nil {
		delete(service.apps, slug)
	} else {
		service.apps[slug] = next
	}
	return next, nil
}
