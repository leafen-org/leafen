package messenger

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/storedfiles"
)

// maxTombPhoto is the most of a deleted person's photo the messenger keeps.
const maxTombPhoto = 5 << 20

// errNotOpen is a question the messenger can't answer while its file isn't
// open (under maintenance, or before the server started): an account
// deletion waits for it rather than leaving the messenger without its
// tombstone.
var errNotOpen = errors.New("messenger: its file isn't open")

// UseStoredFiles hands the messenger its area of the server's large-file
// folder (storedfiles.Register with HoldsStored), where it keeps files'
// bytes and deleted people's photos.
func (service *Service) UseStoredFiles(area storedfiles.Area) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.files = &area
}

// HoldsStored says whether the messenger's records point to bytes of its
// area; while its file isn't open it keeps them all.
func (service *Service) HoldsStored(ctx context.Context, key string) (bool, error) {
	data := service.Data()
	if data == nil {
		return false, errNotOpen
	}
	return data.Holds(ctx, key)
}

// Departure is what the messenger says and does as an account is deleted:
// it keeps the account while a legal hold names the person or they are a
// primary owner, and once the account goes the person reads as a deactivated
// user with the name and photo they had, everything they wrote still theirs.
func (service *Service) Departure() account.Departure {
	return account.Departure{Keep: service.keep, Leave: service.leave}
}

func (service *Service) keep(ctx context.Context, userID string) (account.Keep, error) {
	data := service.Data()
	if data == nil {
		return account.Kept, errNotOpen
	}
	keeping, err := data.Keeping(ctx, userID, time.Now())
	switch {
	case err != nil:
		return account.Kept, err
	case keeping.LegalHold:
		return account.KeptForLegalHold, nil
	case keeping.PrimaryOwnerOf != "":
		// The refusal leads to where the workspace is handed on.
		return account.KeptForOwnership.Of(0, adminAddress(keeping.PrimaryOwnerOf, "transferOwnership")), nil
	}
	return account.Kept, nil
}

func (service *Service) leave(ctx context.Context, departed account.Departed) error {
	data := service.Data()
	if data == nil {
		return errNotOpen
	}
	known, photo, err := data.Departing(ctx, departed.UserID)
	if err != nil || !known {
		return err
	}
	key := ""
	if !photo && departed.Photo != nil {
		if key, err = service.keepPhoto(ctx, departed); err != nil {
			return err
		}
	}
	// The workspaces they were in, whose @admins and @owners they leave.
	user, err := data.UserOfAccount(ctx, departed.UserID)
	if err != nil {
		return err
	}
	places, err := data.MemberOf(ctx, user.PK)
	if err != nil {
		return err
	}
	if err := data.Depart(ctx, departed.UserID, departed.Name, key, time.Now()); err != nil {
		return err
	}
	service.mu.RLock()
	live, web := service.live, service.web
	service.mu.RUnlock()
	if live != nil {
		live.Drop(departed.UserID)
	}
	if web == nil || len(places) == 0 {
		return nil
	}
	ids := make([]string, 0, len(places))
	for _, place := range places {
		ids = append(ids, place.ID)
	}
	return web.leftPlaces(ctx, caller{data: data, user: user, workspace: places[0]}, ids...)
}

// keepPhoto puts a departing person's photo in the messenger's area, ""
// when the account has none left.
func (service *Service) keepPhoto(ctx context.Context, departed account.Departed) (string, error) {
	service.mu.RLock()
	area := service.files
	service.mu.RUnlock()
	if area == nil {
		return "", nil
	}
	body, _, err := departed.Photo(ctx)
	if err != nil || body == nil {
		return "", err
	}
	defer body.Close()
	// The bytes alone are kept; what kind of image they are is read from
	// them when they are shown.
	image, err := io.ReadAll(io.LimitReader(body, maxTombPhoto+1))
	if err != nil {
		return "", err
	}
	if len(image) > maxTombPhoto {
		return "", nil
	}
	stored, err := area.Put(ctx, bytes.NewReader(image), int64(len(image)))
	if err != nil {
		return "", err
	}
	return stored.Key, nil
}
