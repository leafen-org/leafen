package v3

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/drive/sheetrows"
	"leafen.org/leafen/internal/drive/wopi"
)

// What another service's step does to an office sheet, as the person it
// acts for — a messenger workflow's "시트에 행 추가": the spreadsheets they
// may change, a sheet's named columns, and a row added under its last. Each
// asks as the person is: what they may see, and change, of the drive. A row
// is a new version of the file, theirs, as an editor's save is; while
// someone has the file open in an editor it is not written, so the editor's
// next save takes no row away and the row takes nothing of the editor's.

// SheetFile is a spreadsheet a person may add rows to.
type SheetFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SheetType is the kind of spreadsheet a row is added to: an Office Open
// XML workbook, as the office's sheets are kept.
const SheetType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Why a row isn't added: no such file the person may see, one they may not
// change, one of another kind, one larger than a workbook rows are added to,
// someone editing it, or one that kept changing while the row was put in.
var (
	ErrSheetNotFound = errors.New("drive: no such spreadsheet")
	ErrSheetDenied   = errors.New("drive: the person may not change the spreadsheet")
	ErrSheetKind     = errors.New("drive: not a spreadsheet rows are added to")
	ErrSheetTooLarge = errors.New("drive: the spreadsheet is too large to add rows to")
	ErrSheetEditing  = errors.New("drive: someone has the spreadsheet open in an editor")
	ErrSheetBusy     = errors.New("drive: the spreadsheet kept changing")
)

// mostSheet is the largest workbook a row is added to.
const mostSheet = 64 << 20

// SheetList is the spreadsheets found that a person may change, and whether
// there may be more than it holds: some were not looked at, or the drive's
// own search was not whole.
type SheetList struct {
	Files      []SheetFile
	Incomplete bool
}

// Of the spreadsheets whose names have the words, the latest changed first,
// a list shows sheetsShown at most, and looks at sheetsLookedAt at most,
// sheetsPage at a time, for those the person may change: many they may only
// read, shared with them and changed lately, don't hide one they may change
// behind them, and whatever is left unlooked at is said, not taken for none.
const (
	sheetsShown    = 25
	sheetsLookedAt = 1000
	sheetsPage     = 100
)

// sheetMember is the person asking of their sheets from another service's
// screens: one who has never opened the drive is a member of it from now on,
// as opening it makes them, with what was shared with them before.
func (api *API) sheetMember(ctx context.Context, who account.Identity) (member, error) {
	person, err := api.editorMember(ctx, api.store.DB(), who.UserID)
	if !errors.Is(err, wopi.ErrToken) {
		return person, err
	}
	if _, err := api.join(ctx, who); err != nil {
		return member{}, err
	}
	if person, err = api.editorMember(ctx, api.store.DB(), who.UserID); errors.Is(err, wopi.ErrToken) {
		return member{}, ErrSheetNotFound
	}
	return person, err
}

// SheetFiles are the spreadsheets a person may change whose names have the
// words, the latest changed first.
func (api *API) SheetFiles(ctx context.Context, who account.Identity, words string) (SheetList, error) {
	person, err := api.sheetMember(ctx, who)
	if err != nil {
		return SheetList{}, err
	}
	q := "mimeType = '" + SheetType + "' and trashed = false"
	if words = strings.TrimSpace(words); words != "" {
		q += " and name contains '" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(words) + "'"
	}
	found := SheetList{Files: []SheetFile{}}
	looked := 0
	for pageToken := ""; ; {
		listed, err := api.sheetsPage(ctx, person, q, pageToken)
		if err != nil {
			return SheetList{}, err
		}
		found.Incomplete = found.Incomplete || listed.IncompleteSearch
		for at, one := range listed.Files {
			looked++
			// What the list says the person may edit — a writer's, not locked — as a row is added (sheetOf).
			if one.Capabilities.CanEdit {
				found.Files = append(found.Files, SheetFile{ID: one.ID, Name: one.Name})
			}
			if len(found.Files) == sheetsShown {
				found.Incomplete = found.Incomplete || at < len(listed.Files)-1 || listed.NextPageToken != ""
				return found, nil
			}
		}
		if listed.NextPageToken == "" {
			return found, nil
		}
		if looked >= sheetsLookedAt {
			found.Incomplete = true
			return found, nil
		}
		pageToken = listed.NextPageToken
	}
}

// sheetsListed is a page of the spreadsheets a list looks at.
type sheetsListed struct {
	Files []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Capabilities struct {
			CanEdit bool `json:"canEdit"`
		} `json:"capabilities"`
	} `json:"files"`
	NextPageToken    string `json:"nextPageToken"`
	IncompleteSearch bool   `json:"incompleteSearch"`
}

// sheetsPage is a page of the spreadsheets q finds, as the drive's own list
// answers it, as it answers the person's screens.
func (api *API) sheetsPage(ctx context.Context, person member, q, pageToken string) (sheetsListed, error) {
	asked := url.Values{"q": {q}, "pageSize": {strconv.Itoa(sheetsPage)}, "orderBy": {"modifiedTime desc"}, "corpora": {"allDrives"},
		"includeItemsFromAllDrives": {"true"}, "supportsAllDrives": {"true"}, "fields": {"nextPageToken,incompleteSearch,files(id,name,capabilities(canEdit))"}}
	if pageToken != "" {
		asked.Set("pageToken", pageToken)
	}
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, Root+"files?"+asked.Encode(), nil)
	answer := httptest.NewRecorder()
	api.listFiles(answer, request, person)
	if answer.Code != http.StatusOK {
		return sheetsListed{}, errors.New("drive: the spreadsheets can't be listed: " + answer.Body.String())
	}
	var listed sheetsListed
	if err := json.Unmarshal(answer.Body.Bytes(), &listed); err != nil {
		return sheetsListed{}, err
	}
	return listed, nil
}

// sheetOf is a spreadsheet the person may change, its role, and its newest bytes.
func (api *API) sheetOf(ctx context.Context, q querier, person member, fileID string) (*file, string, []byte, error) {
	item, role, err := api.find(ctx, q, person, fileID, "reader")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		return nil, "", nil, ErrSheetNotFound
	}
	if err != nil {
		return nil, "", nil, err
	}
	if locked, _ := item.locked(); locked || !atLeast(role, "writer") {
		return nil, "", nil, ErrSheetDenied
	}
	if item.MimeType != SheetType || !item.HeadRevision.Valid {
		return nil, "", nil, ErrSheetKind
	}
	var key string
	if err := q.QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&key); err != nil {
		return nil, "", nil, err
	}
	opened, err := api.openContent(ctx, key)
	if err != nil {
		return nil, "", nil, err
	}
	defer opened.Close()
	data, err := io.ReadAll(io.LimitReader(opened, mostSheet+1))
	if err != nil {
		return nil, "", nil, err
	}
	if len(data) > mostSheet {
		return nil, "", nil, ErrSheetTooLarge
	}
	return item, role, data, nil
}

// SheetTabs are a spreadsheet's sheets, each with the columns its first row
// names, for a person who may change it.
func (api *API) SheetTabs(ctx context.Context, who account.Identity, fileID string) ([]sheetrows.Tab, error) {
	person, err := api.sheetMember(ctx, who)
	if err != nil {
		return nil, err
	}
	_, _, data, err := api.sheetOf(ctx, api.store.DB(), person, fileID)
	if err != nil {
		return nil, err
	}
	tabs, err := sheetrows.TabsApart(ctx, data)
	if errors.Is(err, sheetrows.ErrTooLarge) {
		return nil, fmt.Errorf("%w: %w", ErrSheetTooLarge, err)
	}
	return tabs, err
}

// AppendSheetRow adds a row under a sheet's last, its values by the names
// of its columns, as the person: the spreadsheet's newest version, theirs.
// One changed meanwhile is read again, a few times at most; one someone has
// open in an editor isn't written at all.
func (api *API) AppendSheetRow(ctx context.Context, userID, fileID, sheet string, values map[string]string) error {
	db := api.store.DB()
	person, err := api.editorMember(ctx, db, userID)
	if err != nil {
		return ErrSheetNotFound
	}
	for range 3 {
		if lock, err := api.currentLock(ctx, db, fileID, ""); err != nil {
			return err
		} else if lock != "" {
			return ErrSheetEditing
		}
		item, _, data, err := api.sheetOf(ctx, db, person, fileID)
		if err != nil {
			return err
		}
		written, err := sheetrows.AppendApart(ctx, data, sheet, values)
		if errors.Is(err, sheetrows.ErrTooLarge) {
			return fmt.Errorf("%w: %w", ErrSheetTooLarge, err)
		}
		if err != nil {
			return err
		}
		// Stored first, outside the change's transaction, as an editor's save is (PutFile).
		request := httptest.NewRequestWithContext(ctx, http.MethodPut, "/", nil)
		stored, err := api.putContent(request, bytes.NewReader(written), int64(len(written)), item.MimeType, item.Name)
		if err != nil {
			return err
		}
		changed, same := false, false
		err = api.withTransaction(ctx, func(tx *sql.Tx) error {
			now, role, err := api.find(ctx, tx, person, fileID, "reader")
			if err != nil {
				return err
			}
			if lock, err := api.currentLock(ctx, tx, fileID, ""); err != nil {
				return err
			} else if lock != "" {
				return ErrSheetEditing
			}
			if locked, _ := now.locked(); locked || !atLeast(role, "writer") {
				return ErrSheetDenied
			}
			if now.HeadRevision != item.HeadRevision {
				changed = true
				return nil
			}
			_, same, err = api.saveFromEditor(ctx, tx, person, now, role, stored, now.MimeType, savedKind)
			return err
		})
		if err != nil || changed || same {
			api.letGo(request, stored)
		}
		if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.Is(err, wopi.ErrNotFound) {
			return ErrSheetNotFound
		}
		if err != nil || !changed {
			return err
		}
	}
	return ErrSheetBusy
}

// withTransaction runs a change in one transaction, kept when it returns no error.
func (api *API) withTransaction(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}
