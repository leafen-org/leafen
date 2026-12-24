package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// An app passed on whose managers' accounts go, or are turned off. Where a
// screen ends someone's account it asks who manages their apps next
// (soleManaged): the server's list of users, and the window a person closes
// their own account in. Every other way — a program with a key, a directory
// over SCIM, a sign-in connection, an organization's own page — goes ahead as
// it always did: the app is left with no one who manages it, no one sees its
// files, and the server's administrators are told that they may take it back.
// Nothing makes it theirs by itself.

// ableAmong are those of the people who manage an app who can log in now.
func (service *Service) ableAmong(ctx context.Context, people []string) ([]string, error) {
	able, err := service.mayManage(ctx, people)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(people), func(person string) bool { _, may := able[person]; return !may }), nil
}

// soleManaged are the apps no one but a person can manage now, whose files no
// one would see once their account went: installed ones, and those removed
// whose data is kept.
func (service *Service) soleManaged(ctx context.Context, person string) ([]managedApp, error) {
	apps, err := service.passedOn(ctx)
	if err != nil {
		return nil, err
	}
	alone := []managedApp{}
	for id, people := range apps {
		if !slices.Contains(people, person) {
			continue
		}
		able, err := service.ableAmong(ctx, slices.DeleteFunc(slices.Clone(people), func(each string) bool { return each == person }))
		if err != nil {
			return nil, err
		}
		if len(able) > 0 {
			continue
		}
		if app, kept, err := service.managedByID(ctx, id); err != nil {
			return nil, err
		} else if kept {
			alone = append(alone, app)
		}
	}
	slices.SortFunc(alone, func(one, other managedApp) int { return strings.Compare(one.slug, other.slug) })
	return alone, nil
}

// managedByID is an app by its manifest's id, installed or removed with its
// data kept; false for one of which nothing is here.
func (service *Service) managedByID(ctx context.Context, id string) (managedApp, bool, error) {
	if app := service.appByID(id); app != nil {
		return managedAs(app), true, nil
	}
	slug := ""
	err := service.records().QueryRowContext(ctx, `SELECT slug FROM removed_apps WHERE app_id = ? ORDER BY removed_at DESC LIMIT 1`, id).Scan(&slug)
	if errors.Is(err, sql.ErrNoRows) {
		return managedApp{id: id}, false, nil
	}
	if err != nil {
		return managedApp{id: id}, false, err
	}
	left, found, err := service.removedApp(ctx, slug)
	return managedApp{id: id, slug: slug, names: left.Name}, found, err
}

// managedGone is an app passed on that isn't here while some of its files are:
// its data was deleted, but a hold or a retention rule keeps them, or the server
// went back to a backup from before it was installed, and the drive didn't.
// They are still its managers' to see alone, until an administrator takes it
// back. False for any other.
func (service *Service) managedGone(ctx context.Context, id string) (managedApp, bool, error) {
	gone := managedApp{id: id}
	if _, handed, err := service.managersOf(ctx, id); err != nil || !handed || service.appByID(id) != nil {
		return gone, false, err
	}
	did, about, note := "", "", managedNote{}
	err := service.records().QueryRowContext(ctx, `SELECT did, about FROM app_management_log WHERE app_id = ? AND did IN (?, ?) AND about ->> '$.app' IS NOT NULL
		ORDER BY id DESC LIMIT 1`, id, didEmpty, didRestore).Scan(&did, &about)
	if errors.Is(err, sql.ErrNoRows) {
		return gone, false, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(about), &note)
	}
	gone.names, gone.wentBack = note.App, did == didRestore
	return gone, err == nil && note.Kept, err
}

// leftManaged are those apps, for the administrators' list.
func (service *Service) leftManaged(ctx context.Context, language string) ([]managedLeft, error) {
	left := []managedLeft{}
	apps, err := service.passedOn(ctx)
	if err != nil {
		return left, err
	}
	for id := range apps {
		if _, here, err := service.managedByID(ctx, id); err != nil {
			return left, err
		} else if here {
			continue
		}
		app, found, err := service.managedGone(ctx, id)
		if err != nil {
			return left, err
		}
		if !found {
			continue
		}
		managers, err := service.managersViewed(ctx, id)
		if err != nil {
			return left, err
		}
		left = append(left, managedLeft{ID: id, Name: nameIn(app.names, language), Managers: managers, Restored: app.wentBack})
	}
	slices.SortFunc(left, func(one, other managedLeft) int { return strings.Compare(one.ID, other.ID) })
	return left, nil
}

// managedLeft is one of them as the administration shows it.
type managedLeft struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Managers managersView `json:"managers"`
	// Restored says it isn't here because the backup restored hasn't it, rather than its data having been deleted.
	Restored bool `json:"restored,omitempty"`
}

// managerDeleted takes a person whose account is deleted out of the apps they
// managed. The log keeps who they were; an app left with no one says so
// (lookForNobody).
func (service *Service) managerDeleted(ctx context.Context, departed account.Departed) error {
	apps, err := service.passedOn(ctx)
	if err != nil {
		return err
	}
	failures, went := []error{}, false
	for id, people := range apps {
		if !slices.Contains(people, departed.UserID) {
			continue
		}
		app, _, err := service.managedByID(ctx, id)
		if err == nil {
			_, _, _, err = service.changeManagers(ctx, app, "", func(now []string, handed bool) (managing, error) {
				rest := slices.DeleteFunc(slices.Clone(now), func(each string) bool { return each == departed.UserID })
				return managing{people: rest, handed: handed, did: didGone, about: managedNote{People: []managedPerson{{ID: departed.UserID, Name: departed.Name}}}}, nil
			})
		}
		failures, went = append(failures, err), true
	}
	if went {
		service.lookForNobody(ctx)
	}
	return errors.Join(failures...)
}

// endNobody looks, once something about the server's accounts changed, for
// apps whose managers can none of them log in any more, or can again.
func (service *Service) endNobody(ctx context.Context) {
	if service.checks.AccountsVersion == nil {
		return
	}
	version, err := service.checks.AccountsVersion(ctx)
	if seen := service.nobodySeen.Load(); err != nil || seen != nil && *seen == version {
		return
	}
	if service.lookForNobody(ctx) == nil {
		service.nobodySeen.Store(&version)
	}
}

// lookForNobody writes down, and tells the administrators, of each app passed
// on that no one can manage now, once for as long as it stays so.
func (service *Service) lookForNobody(ctx context.Context) error {
	service.managers.looking.Lock()
	defer service.managers.looking.Unlock()
	apps, err := service.passedOn(ctx)
	if err != nil {
		return err
	}
	failures := []error{}
	for id, people := range apps {
		able, err := service.ableAmong(ctx, people)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		said, err := service.saidNobody(ctx, id)
		if err != nil || said == (len(able) == 0) {
			failures = append(failures, err)
			continue
		}
		app, kept, err := service.managedByID(ctx, id)
		if err == nil && !kept {
			// Not here, with files of it in the drive yet.
			app, kept, err = service.managedGone(ctx, id)
		}
		if err != nil || !kept {
			failures = append(failures, err)
			continue
		}
		did, about := didNobody, managedNote{}
		if len(able) > 0 {
			did, about.People = didSomebody, service.notedPeople(ctx, able)
		}
		line, err := writeManaged(ctx, service.records(), id, did, "", about)
		if err == nil && did == didNobody {
			service.tellAdministrators(ctx, app, account.AppManageNobody, line, "")
		}
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

// saidNobody says whether the last that was written of who can manage an app is that no one can.
func (service *Service) saidNobody(ctx context.Context, appID string) (bool, error) {
	did := ""
	err := service.records().QueryRowContext(ctx, `SELECT did FROM app_management_log WHERE app_id = ? AND did IN (?, ?, ?, ?, ?, ?, ?) ORDER BY id DESC LIMIT 1`,
		appID, didNobody, didSomebody, didHand, didChange, didPass, didTake, didReturn).Scan(&did)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return did == didNobody, err
}
