package drive

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/sheetrows"
	v3 "leafen.org/leafen/internal/drive/v3"
)

// What another service's step does to an office sheet as a person (v3's
// sheet_rows.go), while the drive is on and its file open: the
// spreadsheets they may change, a sheet's named columns, a row added.

// ErrOff is the drive off, or its file not open yet.
var ErrOff = errors.New("drive: not on")

// SheetFiles are the spreadsheets the person may change whose names have the
// words, and whether there may be more.
func (service *Service) SheetFiles(ctx context.Context, who account.Identity, words string) (v3.SheetList, error) {
	if !service.enabled(ctx) || !service.ready() {
		return v3.SheetList{}, ErrOff
	}
	return service.api.SheetFiles(ctx, who, words)
}

// SheetTabs are a spreadsheet's sheets with the columns their first rows name.
func (service *Service) SheetTabs(ctx context.Context, who account.Identity, fileID string) ([]sheetrows.Tab, error) {
	if !service.enabled(ctx) || !service.ready() {
		return nil, ErrOff
	}
	return service.api.SheetTabs(ctx, who, fileID)
}

// AppendSheetRow adds a row under a sheet's last as the person.
func (service *Service) AppendSheetRow(ctx context.Context, userID, fileID, sheet string, values map[string]string) error {
	if !service.enabled(ctx) || !service.ready() {
		return ErrOff
	}
	return service.api.AppendSheetRow(ctx, userID, fileID, sheet, values)
}
