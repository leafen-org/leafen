package servicemount

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-drive/drive"
	"leafen.org/leafen/leafen-drive/drive/sheetrows"
	v3 "leafen.org/leafen/leafen-drive/drive/v3"
	"leafen.org/leafen/leafen-messenger/messenger"
)

// mountedMessenger is the messenger as it was mounted, which the drive,
// mounted after it, hands its office sheets (handSheets).
var mountedMessenger *messenger.Service

// handSheets hands the messenger the drive's office sheets: a workflow's
// step adds a row to one, as the person the run acts for (v3's
// sheet_rows.go), and its builder lists them and their columns.
func handSheets(drives *drive.Service) {
	if mountedMessenger == nil {
		return
	}
	mountedMessenger.UseSheets(messenger.Sheets{
		Files: func(ctx context.Context, who account.Identity, words string) ([]messenger.SheetFile, bool, error) {
			found, err := drives.SheetFiles(ctx, who, words)
			if err != nil {
				return nil, false, sheetRefusal(err)
			}
			files := make([]messenger.SheetFile, 0, len(found.Files))
			for _, one := range found.Files {
				files = append(files, messenger.SheetFile{ID: one.ID, Name: one.Name})
			}
			return files, found.Incomplete, nil
		},
		Tabs: func(ctx context.Context, who account.Identity, fileID string) ([]messenger.SheetTab, error) {
			found, err := drives.SheetTabs(ctx, who, fileID)
			if err != nil {
				return nil, sheetRefusal(err)
			}
			tabs := make([]messenger.SheetTab, 0, len(found))
			for _, one := range found {
				columns := make([]string, 0, len(one.Columns))
				for _, column := range one.Columns {
					columns = append(columns, column.Name)
				}
				tabs = append(tabs, messenger.SheetTab{Name: one.Name, Columns: columns})
			}
			return tabs, nil
		},
		Outside: func(ctx context.Context, userID, fileID string) (string, bool, error) {
			name, outside, err := drives.SheetOutside(ctx, userID, fileID)
			return name, outside, sheetRefusal(err)
		},
		Append: func(ctx context.Context, userID, fileID, sheet string, values map[string]string) error {
			return sheetRefusal(drives.AppendSheetRow(ctx, userID, fileID, sheet, values))
		},
	})
}

// sheetRefusal is why the drive adds no row as the messenger says it.
func sheetRefusal(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, drive.ErrOff):
		return messenger.SheetRefusal("drive_off")
	case errors.Is(err, v3.ErrSheetNotFound):
		return messenger.SheetRefusal("sheet_not_found")
	case errors.Is(err, v3.ErrSheetDenied):
		return messenger.SheetRefusal("sheet_not_allowed")
	case errors.Is(err, v3.ErrSheetEditing):
		return messenger.SheetRefusal("sheet_in_use")
	case errors.Is(err, v3.ErrSheetBusy):
		return messenger.SheetRefusal("sheet_busy")
	case errors.Is(err, v3.ErrSheetTooLarge), errors.Is(err, sheetrows.ErrTooLarge):
		return messenger.SheetRefusal("sheet_too_large")
	case errors.Is(err, v3.ErrSheetKind), errors.Is(err, sheetrows.ErrNotWorkbook), errors.Is(err, sheetrows.ErrNoSheet), errors.Is(err, sheetrows.ErrNoColumns):
		return messenger.SheetRefusal("invalid_sheet")
	}
	return err
}
