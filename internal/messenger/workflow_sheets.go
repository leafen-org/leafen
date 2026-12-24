package messenger

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// A workflow's step that adds a row to an office sheet ("시트에 행 추가"): the
// server's drive keeps the spreadsheet, and the messenger asks it as the person
// the run acts for — who published the workflow — so the row goes only where
// they may write. The builder lists the spreadsheets they may change and a
// sheet's named columns (workflows.sheets.list, workflows.sheets.info, the
// messenger's own methods); the step gives each column its words, the run's
// values in their places, a person by name and a channel by #name.

// Sheets is the drive's office sheets as the server hands them to the
// messenger: each asked as an account, a builder's list and columns as the one
// signed in, which the drive may meet for the first time. Files says too
// whether there may be more the account may change than it gives.
type Sheets struct {
	Files  func(ctx context.Context, who account.Identity, words string) (files []SheetFile, incomplete bool, err error)
	Tabs   func(ctx context.Context, who account.Identity, fileID string) ([]SheetTab, error)
	Append func(ctx context.Context, userID, fileID, sheet string, values map[string]string) error
}

// SheetFile is a spreadsheet a person may add rows to, as the workflows
// contract writes one (contracts/messenger-workflows-wire.json).
type SheetFile = sheetFileWire

// SheetTab is a sheet of a spreadsheet, with the names its first row gives
// its columns, as the workflows contract writes one.
type SheetTab = sheetTabWire

// SheetRefusal is why the drive adds no row, as a step's error says it:
// sheet_not_found, sheet_not_allowed, sheet_in_use (someone has it open in
// an editor), sheet_busy, invalid_sheet (no such sheet, no named columns,
// not a spreadsheet), sheet_too_large (larger than a spreadsheet rows are
// added to), drive_off.
type SheetRefusal string

func (refusal SheetRefusal) Error() string { return string(refusal) }

// UseSheets hands the messenger the drive's office sheets.
func (service *Service) UseSheets(sheets Sheets) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.sheets = &sheets
}

func (service *Service) sheetsHere() *Sheets {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.sheets
}

func (w *web) registerSheets(api *slackapi.API) {
	api.Handle(workflowsSheetsListMethod, reading(w.sheetsList))
	api.Handle(workflowsSheetsInfoMethod, reading(w.sheetsInfo))
}

// refusedSheet is a drive's refusal as the messenger answers it.
func refusedSheet(err error) error {
	if refusal := SheetRefusal(""); errors.As(err, &refusal) {
		return slackapi.Refuse(string(refusal))
	}
	return err
}

// sheetsList answers the spreadsheets the caller may add rows to whose names
// have the query's words; incomplete, when there may be more than it gives,
// which more of the name finds.
func (w *web) sheetsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	sheets := w.service.sheetsHere()
	if sheets == nil || me.account.UserID == "" {
		return nil, slackapi.Refuse("drive_off")
	}
	files, incomplete, err := sheets.Files(ctx, me.account, arg(call, "query"))
	if err != nil {
		return nil, refusedSheet(err)
	}
	return slackapi.Answer(sheetsListAnswer{Files: files, Incomplete: incomplete}), nil
}

// sheetsInfo answers a spreadsheet's sheets with their named columns, for one the caller may change.
func (w *web) sheetsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	sheets := w.service.sheetsHere()
	if sheets == nil || me.account.UserID == "" {
		return nil, slackapi.Refuse("drive_off")
	}
	file := arg(call, "file")
	if file == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	tabs, err := sheets.Tabs(ctx, me.account, file)
	if err != nil {
		return nil, refusedSheet(err)
	}
	return slackapi.Answer(sheetsInfoAnswer{File: file, Sheets: tabs}), nil
}

// sheet adds the step's row to its sheet, as the run's person.
func (turn *turn) sheet(ctx context.Context, step workflowdoc.Step) error {
	sheets := turn.web.service.sheetsHere()
	if sheets == nil {
		return slackapi.Refuse("drive_off")
	}
	cells := map[string]string{}
	step.Input("cells", &cells)
	values := map[string]string{}
	for column, written := range cells {
		values[column] = turn.plainWords(ctx, written)
	}
	return refusedSheet(sheets.Append(ctx, turn.me.account.UserID, turn.word(step, "file"), turn.word(step, "sheet"), values))
}

var namedValue = regexp.MustCompile(`\{\{([a-zA-Z0-9_.-]+)\}\}`)

// plainWords are words with the run's values in their places as a sheet's
// cell shows them: a person by name, a channel by #name, the rest as words.
func (turn *turn) plainWords(ctx context.Context, written string) string {
	return strings.TrimSpace(namedValue.ReplaceAllStringFunc(written, func(found string) string {
		value := turn.state.Vars[found[2:len(found)-2]]
		ids := value.IDs()
		switch value.Type {
		case workflowdoc.User, workflowdoc.Users:
			names := []string{}
			for _, id := range ids {
				if person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, strings.Trim(id, "<@>")); err == nil {
					names = append(names, person.Name())
				}
			}
			return strings.Join(names, ", ")
		case workflowdoc.Channel, workflowdoc.Channels:
			names := []string{}
			for _, id := range ids {
				if channel, err := turn.channelOf(ctx, strings.Trim(id, "<#>")); err == nil {
					names = append(names, "#"+channel.Name)
				}
			}
			return strings.Join(names, ", ")
		}
		return value.Words()
	}))
}
