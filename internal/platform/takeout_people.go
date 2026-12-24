package platform

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Who the people in an app's data are, for whoever takes it out: the app's own
// tables name them by their accounts' IDs alone. people.csv has those the app
// is about — who used it, who sent it files, and whoever's ID stands anywhere
// in its tables —, never the server's other accounts, which are none of the
// app's.

// accountIDLength is how long an account's ID is, of small letters and digits.
const accountIDLength = 15

// takenPeople are the people of an app's data as it is taken out.
type takenPeople struct {
	// accounts are the server's, by ID, and in are those of them in the data.
	accounts map[string]account.Account
	in       map[string]bool
	// gone are the accounts deleted while the app's data was kept, were those of
	// them the app had, and unknown whoever a table names as it names people,
	// whom the server knows nothing of: deleted before it kept gone.
	gone, were, unknown map[string]bool
	// may says who of them may use the app, nil for one that is removed.
	may func(ctx context.Context, userID string) (bool, error)
}

// takenPeople reads the server's accounts, and who used the app or sent it a file.
func (service *Service) takenPeople(ctx context.Context, taken takenApp, files []DriveFile) (*takenPeople, error) {
	people := &takenPeople{accounts: map[string]account.Account{}, in: map[string]bool{}, gone: map[string]bool{}, were: map[string]bool{}, unknown: map[string]bool{}}
	if taken.app != nil {
		people.may = func(ctx context.Context, userID string) (bool, error) {
			return service.mayUse(ctx, taken.app, userID), nil
		}
	}
	if service.checks.Accounts == nil {
		return nil, errors.New("the server's accounts can't be read")
	}
	for wanted := (account.AccountsWanted{Most: account.MostAccounts}); ; {
		page, err := service.checks.Accounts(ctx, wanted)
		if err != nil {
			return nil, err
		}
		for _, each := range page {
			people.accounts[each.UserID] = each
		}
		if len(page) < account.MostAccounts {
			break
		}
		wanted.After = page[len(page)-1].After()
	}
	gone, err := readNames(ctx, service.records(), `SELECT user_id FROM app_gone_people WHERE app_id = ?`, taken.id)
	if err != nil {
		return nil, err
	}
	for _, id := range gone {
		people.gone[id] = true
	}
	used, err := readNames(ctx, service.records(), `SELECT user_id FROM app_people WHERE slug = ? UNION SELECT user_id FROM calls WHERE app = ? AND user_id <> ''`,
		taken.slug, actorID(taken.id))
	if err != nil {
		return nil, err
	}
	for _, id := range used {
		people.had(id)
	}
	for _, file := range files {
		people.had(file.Person)
	}
	return people, nil
}

// keepGone keeps, as an account is deleted, its ID alone for each app whose
// data is on the server: any of them may name it, one the person never used by
// someone else's hand. Their name goes from what is recorded of the apps' calls.
func (service *Service) keepGone(ctx context.Context, userID string) error {
	for _, statement := range []string{
		`INSERT OR IGNORE INTO app_gone_people (app_id, user_id) SELECT app_id, ?1 FROM apps UNION SELECT app_id, ?1 FROM removed_apps`,
		`UPDATE calls SET user_name = '' WHERE user_id = ?1 AND user_name <> ''`,
		`UPDATE relay_calls SET user_name = '' WHERE user_id = ?1 AND user_name <> ''`,
	} {
		if _, err := service.db.ExecContext(ctx, statement, userID); err != nil {
			return err
		}
	}
	service.emptyLogSoon(filepath.Join(service.folder, FileName))
	return nil
}

// had notes someone the app had, whether or not the server still has them.
func (people *takenPeople) had(id string) {
	if len(id) != accountIDLength {
		return // no one, or someone with no account
	}
	if _, here := people.accounts[id]; here {
		people.in[id] = true
	} else {
		people.were[id] = true
	}
}

// named notes whoever's account a text names by its ID, alone or among other
// words, as in JSON.
func (people *takenPeople) named(text string) {
	if len(text) < accountIDLength {
		return
	}
	for start, at := 0, 0; at <= len(text); at++ {
		if at < len(text) && (text[at] >= 'a' && text[at] <= 'z' || text[at] >= '0' && text[at] <= '9' || text[at] >= 'A' && text[at] <= 'Z') {
			continue
		}
		if at-start == accountIDLength {
			if id := text[start:at]; people.gone[id] {
				people.were[id] = true
			} else if _, here := people.accounts[id]; here {
				people.in[id] = true
			}
		}
		start = at + 1
	}
}

// A column names people where those the server knows stand in it, and at most
// strangersEach times as many it doesn't: one of a page's IDs, or of all kinds
// of things', has many more. strangersKept bounds how many are held of one.
const (
	strangersEach = 10
	strangersKept = 100_000
)

// takenColumn is a column of a table as it is taken out: the IDs that stand in
// it alone, people's and those of no one the server knows.
type takenColumn struct{ people, strangers map[string]bool }

// alone notes a value of a column that is an account's ID and nothing else.
func (people *takenPeople) alone(column *takenColumn, text string) {
	if len(text) != accountIDLength || strings.ContainsFunc(text, func(letter rune) bool { return (letter < 'a' || letter > 'z') && (letter < '0' || letter > '9') }) {
		return
	}
	if column.people == nil {
		column.people, column.strangers = map[string]bool{}, map[string]bool{}
	}
	if _, here := people.accounts[text]; here || people.gone[text] || people.were[text] {
		column.people[text] = true
	} else if len(column.strangers) < strangersKept {
		column.strangers[text] = true
	}
}

// read notes, of a table read to its end, whoever stands where people do and
// is no one the server knows. In any other column an ID may be anything's: a
// page's, or a word as long.
func (people *takenPeople) read(columns []takenColumn) {
	for _, column := range columns {
		if len(column.strangers) > strangersEach*len(column.people) {
			continue
		}
		for id := range column.strangers {
			people.unknown[id] = true
		}
	}
}

// leftUnknown is left for someone the server knows nothing of: an account
// deleted before it kept the IDs of those, or another server's.
const leftUnknown = "unknown"

// putPeople puts people.csv in. left is empty for someone who may use the app,
// or else why not: off (their account is turned off), deleted, or not_given
// (the app isn't open to them), as an app hears of those who left it; or
// unknown. One who is deleted or unknown has no name: none is kept.
func (work *takeoutWork) putPeople(ctx context.Context) error {
	people := work.people
	// Those with a name first, by it.
	ids := slices.SortedFunc(maps.Keys(people.in), func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(people.accounts[a].Name), strings.ToLower(people.accounts[b].Name)), strings.Compare(a, b))
	})
	ids = append(ids, slices.Sorted(maps.Keys(people.were))...)
	ids = append(ids, slices.Sorted(maps.Keys(people.unknown))...)
	work.made.People = len(ids)
	return work.parts.spooled("people.csv", func(out *csvOut) error {
		out.header("id", "name", "email", "left")
		for _, id := range ids {
			each, here := people.accounts[id]
			left := ""
			switch {
			case people.unknown[id]:
				left = leftUnknown
			case !here:
				left = leftDeleted
			case each.Suspended:
				left = leftOff
			case people.may != nil:
				if may, err := people.may(ctx, id); err != nil {
					return err
				} else if !may {
					left = leftNotGiven
				}
			}
			out.text(id)
			out.known(each.Name)
			out.known(each.Email)
			out.known(left)
			if err := out.end(); err != nil {
				return err
			}
		}
		return nil
	})
}

// What the log of an app's management says of its data taken out: made ready
// for whoever asked, and a part of it downloaded.
const (
	didTakeOut = "taken_out"
	didFetch   = "fetched"
)

// takenNote is what such a line says beside who, and when.
type takenNote struct {
	// By is their name then.
	By string `json:"by,omitempty"`
	takeoutHolds
	Bytes int64 `json:"bytes,omitempty"`
	Part  int   `json:"part,omitempty"`
}

// noteTakeout writes down that a bundle was made, or a part of it downloaded.
func (service *Service) noteTakeout(ctx context.Context, kept takeout, did string, part int) {
	ctx = context.WithoutCancel(ctx)
	note := takenNote{Part: part}
	if part == 0 {
		note.takeoutHolds = kept.takeoutHolds
	}
	for at, each := range kept.Parts {
		if part == 0 || part == at+1 {
			note.Bytes += each.Bytes
		}
	}
	if service.checks.Accounts != nil {
		// dropped read: the name only
		found, _ := service.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{kept.UserID}, Most: 1})
		for _, each := range found {
			note.By = cmp.Or(each.Name, each.Email)
		}
	}
	about, _ := json.Marshal(note)
	if _, err := service.records().ExecContext(ctx, `INSERT INTO app_management_log (app_id, did, about, user_id, at) VALUES (?, ?, ?, ?, ?)`,
		kept.AppID, did, string(about), kept.UserID, stamp(appNow())); err != nil {
		panicLog.Error("leafen app's data taken out: it wasn't written down", "service", Name, "app", kept.AppID, "did", did, "error", err)
	}
}

// auditTakeout keeps the server's audit log's line of a bundle begun, part 0,
// or of a part of it downloaded. One that failed, or was let go of, keeps no
// other: nothing left the server, and whoever asked is told why.
func (service *Service) auditTakeout(ctx context.Context, kept takeout, part int) {
	line := account.Administered{What: account.AppDataTaken, App: account.AdministeredApp{ID: kept.AppID, Names: kept.Names}, To: "started"}
	if app, held := service.app(kept.Slug); held && app.manifest.ID == kept.AppID {
		line.App = app.audited()
	}
	if part > 0 {
		line.To = "downloaded"
		if len(kept.Parts) > 1 {
			line.From = fmt.Sprintf("%d/%d", part, len(kept.Parts))
		}
	}
	service.noted(context.WithoutCancel(ctx), kept.UserID, line)
}

// takenLine is one time an app's data was taken out, for whoever manages it.
type takenLine struct {
	At  string `json:"at"`
	Did string `json:"did"`
	takenNote
}

// takenShown is how many of those the window of a bundle shows.
const takenShown = 10

// takenBefore are the last times an app's data was taken out, the latest first.
func (service *Service) takenBefore(ctx context.Context, appID string) ([]takenLine, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT did, about, at FROM app_management_log WHERE app_id = ? AND did IN (?, ?) ORDER BY id DESC LIMIT ?`,
		appID, didTakeOut, didFetch, takenShown)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := []takenLine{}
	for rows.Next() {
		line, about := takenLine{}, ""
		if err := rows.Scan(&line.Did, &about, &line.At); err != nil {
			return nil, err
		}
		// dropped read: a note that doesn't read says when alone
		_ = json.Unmarshal([]byte(about), &line.takenNote)
		lines = append(lines, line)
	}
	return lines, rows.Err()
}
