package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/filenames"
)

// A file of an app's place that goes along with a mail the app sends. The app
// manages its place, but a mail hands the file to someone for good: so it goes
// where a reader of the file could download it, and to no one a data
// protection rule keeps it from.

// Mailed is a file as a mail takes it along, Version its content's.
type Mailed struct {
	ID, Name, MimeType, Version string
	Size                        int64
}

// MailTo is whom the mail goes to: a person here, or an address.
type MailTo struct{ UserID, Address string }

// MailFile is a file of an app's place for a mail one of its runs asks for.
func (api *API) MailFile(ctx context.Context, run AppRun, id string, to MailTo) (Mailed, error) {
	db := api.store.DB()
	person, err := api.runMember(ctx, &run)
	if errors.Is(err, sql.ErrNoRows) {
		return Mailed{}, errNotFound
	}
	if err != nil {
		return Mailed{}, err
	}
	item, _, err := api.find(ctx, db, person, id, "reader")
	if err == nil && (item.Trashed || item.isFolder() || item.isShortcut()) {
		err = errNotFound
	}
	if err != nil {
		return Mailed{}, err
	}
	if err := api.mayLeave(ctx, db, item, to); err != nil {
		return Mailed{}, err
	}
	return Mailed{ID: item.ID, Name: filenames.Kept(item.Name), MimeType: item.MimeType, Version: item.HeadRevision.String, Size: item.Size.Int64}, nil
}

// OpenMailFile opens the content MailFile named as the mail goes.
func (api *API) OpenMailFile(ctx context.Context, appID string, file Mailed, to MailTo) (io.ReadCloser, error) {
	db := api.store.DB()
	item, err := loadFile(ctx, db, appSystem(appID), file.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	if in, err := api.appPlaceOf(ctx, db, item); err != nil {
		return nil, err
	} else if in != appID {
		return nil, errNotFound
	}
	if err := api.mayLeave(ctx, db, item, to); err != nil {
		return nil, err
	}
	if file.Version == "" {
		return emptyContent{strings.NewReader("")}, nil
	}
	version, err := versionOf(ctx, db, item, file.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	if api.files == nil {
		return nil, errors.New("v3: no stored files")
	}
	return api.openContent(ctx, version.key)
}

// mayLeave refuses a file that whom it goes to couldn't download as its reader:
// whom a mail is for, and the outside service an app's call sends it to, no one
// named. An address is someone outside the organization's, and no one named
// anyone there.
func (api *API) mayLeave(ctx context.Context, q querier, item *file, to MailTo) error {
	if !mayTakeContent(item, "reader") {
		return forbidden("cannotDownloadFile", "This file can't be taken out.")
	}
	kept := false
	var err error
	if to.UserID != "" {
		kept, err = api.protectedFrom(ctx, q, member{Identity: account.Identity{UserID: to.UserID}}, item)
	} else {
		var rule *protectionRule
		rule, err = api.keepingFrom(ctx, q, item, recipient{address: to.Address, outside: true})
		kept = rule != nil
	}
	if err == nil && kept {
		err = forbidden("cannotDownloadFile", "A data protection rule keeps this file from whom it goes to.")
	}
	return err
}
