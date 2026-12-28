package servicemount

import (
	"context"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/leafen-drive/drive"
	"leafen.org/leafen/leafen-messenger/messenger"
)

// mountPagesPeople hands the pages the server's directory: whom a page is
// shared with, and a workspace's members added from, by name or address is
// whom the drive's share dialog and the messenger's invitations offer.
func mountPagesPeople() {
	app.UseServerPeople(app.ServerPeople{
		Find: func(ctx context.Context, viewer, text string, most int) ([]app.ServerPerson, error) {
			sight, on, err := pagesSight(ctx, viewer)
			if err != nil || !on {
				return nil, err
			}
			found, err := sight.Find(ctx, text, most)
			if err != nil {
				return nil, err
			}
			people := make([]app.ServerPerson, 0, len(found))
			for _, one := range found {
				people = append(people, app.ServerPerson{ID: one.ID, Name: one.Name, Email: one.Email})
			}
			return people, nil
		},
		ByID: func(ctx context.Context, viewer, userID string) (app.ServerPerson, bool, error) {
			sight, on, err := pagesSight(ctx, viewer)
			if err != nil || !on {
				return app.ServerPerson{}, false, err
			}
			found, err := sight.ByID(ctx, userID)
			one, there := found[userID]
			return app.ServerPerson{ID: one.ID, Name: one.Name, Email: one.Email}, there, err
		},
	})
}

// pagesSight is whom viewer finds of the server's people, on while the drive
// or the messenger is: people find each other there already, and its
// administrator chooses there whether they do.
func pagesSight(ctx context.Context, viewer string) (sight directory.Sight, on bool, err error) {
	if !app.ServiceOn(drive.Name) && !app.ServiceOn(messenger.Name) {
		return directory.Sight{}, false, nil
	}
	sight, err = familyDirectory().Visible(ctx, viewer)
	return sight, true, err
}
