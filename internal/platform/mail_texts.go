package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/appengine"
)

// Text the app's people wrote for a mail that someone with no account sets
// going: where to come, a meeting's address, how to pay. Such a mail says the
// words guestsSay names and short things filled in that lead nowhere, as what
// a stranger types isn't to go to anyone in the server's name. What one of the
// app's people wrote may, whatever it holds — but the app's word for who wrote
// it isn't taken. So the platform keeps it itself, from the run of whoever
// wrote it, and the guest's run names it by its ID alone (mailAsked.Kept).
//
// It is taken in a run its person set going, at the app's screen or by their
// agent, and only where they sent that very text with it: what the app has in
// its data may be a guest's, whoever's run reads it. It stands in the app's
// file, in a table the app's SQL neither reads nor changes.

const (
	// maxMailTextID is how long an ID of the app's is, in bytes, maxKeptText a
	// text in characters, and mostKeptTexts how many of an app's are kept.
	maxMailTextID = 200
	maxKeptText   = 2_000
	mostKeptTexts = 10_000
)

// keptText is a text one of the app's people wrote, as words are filled with
// it (filled): none of what a guest's value is held to holds for it.
type keptText string

// mailTextAsked is what a worker sends leafen_mail_text.
type mailTextAsked struct {
	ID   string `json:"id"`
	Text string `json:"text,omitempty"`
	Drop bool   `json:"drop,omitempty"`
}

// asWritten is a text as it is kept, and compared with what its person sent:
// its lines ended alike, and nothing empty around it.
func asWritten(text string) string {
	return strings.TrimSpace(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(text, "\uFFFD")))
}

// mailTextKeeper is the host function leafen_mail_text for a run.
func (service *Service) mailTextKeeper(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := mailTextAsked{}
		if json.Unmarshal(payload, &asked) != nil || asked.ID == "" || asked.Drop == (asked.Text != "") {
			return nil, saysNo(reasonRequest, `leafen_mail_text takes {"id", "text"}, or {"id", "drop": true}`)
		}
		text, data := asWritten(asked.Text), run.app.data
		switch {
		case len(partOf(partOf(run.app.whole.Network).Mail).GuestsSay) == 0:
			return nil, saysNo(reasonNotDeclared, "the manifest names no words that people with no account have sent (network.mail.guestsSay): any other mail says its text itself")
		case len(asked.ID) > maxMailTextID || utf8.RuneCountInString(text) > maxKeptText:
			return nil, saysNo(reasonSize, "a text kept has an ID of at most %d bytes, and at most %d characters", maxMailTextID, maxKeptText)
		case data == nil || !data.keepsLater.Load():
			return nil, saysNo(reasonFailed, "the app's data can't keep a text")
		case asked.Drop:
			return []byte("{}"), data.dropMailText(ctx, asked.ID)
		case run.kind() != runOfPerson || run.later != nil || run.by != byPerson && run.by != byAgent:
			return nil, saysNo(reasonRequest, "a text is kept in a run its person set going, at the app's screen or by their agent")
		case text == "" || !run.sent(text):
			return nil, saysNo(reasonRequest, "a text is kept as its person wrote it: the input of the action they ran has no such text")
		}
		return []byte("{}"), data.keepMailText(ctx, asked.ID, text)
	}
}

// sent says whether what set a run going has a text in it, as one of the
// values of its input.
func (run performance) sent(text string) bool {
	raw, _ := run.told["input"].(json.RawMessage)
	input := any(nil)
	return json.Unmarshal(raw, &input) == nil && holdsText(input, text)
}

func holdsText(value any, text string) bool {
	switch value := value.(type) {
	case string:
		return asWritten(value) == text
	case []any:
		return slices.ContainsFunc(value, func(each any) bool { return holdsText(each, text) })
	case map[string]any:
		for _, each := range value {
			if holdsText(each, text) {
				return true
			}
		}
	}
	return false
}

func (data *appData) keepMailText(ctx context.Context, id, text string) error {
	return data.changeHidden(ctx, func(ctx context.Context, tx *sql.Tx) error {
		held, was := 0, ""
		err := tx.QueryRowContext(ctx, `SELECT text FROM _leafen_mail_texts WHERE id = ?`, id).Scan(&was)
		switch {
		case err == nil && was == text:
			return nil
		case err == nil:
			defer data.letGo()
		case !errors.Is(err, sql.ErrNoRows):
			return err
		case data.diskLow != nil && data.diskLow():
			return saysNo(reasonDiskLow, "%s", errDiskLow.Message)
		default:
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM _leafen_mail_texts`).Scan(&held); err != nil {
				return err
			}
			if held >= mostKeptTexts {
				return saysNo(reasonTooMany, "an app has at most %d texts kept: drop those no mail names any more", mostKeptTexts)
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO _leafen_mail_texts (id, text, at) VALUES (?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET text = excluded.text, at = excluded.at`, id, text, appNow().UnixMilli())
		return err
	})
}

func (data *appData) dropMailText(ctx context.Context, id string) error {
	return data.changeHidden(ctx, func(ctx context.Context, tx *sql.Tx) error {
		defer data.letGo()
		_, err := tx.ExecContext(ctx, `DELETE FROM _leafen_mail_texts WHERE id = ?`, id)
		return err
	})
}

// checkKept holds the texts a mail names to the rules.
func (asked mailAsked) checkKept() error {
	if len(asked.Values)+len(asked.Kept) > maxMailValues {
		return saysNo(reasonSize, "at most %d values fill words", maxMailValues)
	}
	for name, id := range asked.Kept {
		if _, twice := asked.Values[name]; twice || id == "" || len(id) > maxMailTextID {
			return saysNo(reasonRequest, "kept.%s must be the ID of a text kept (leafen_mail_text), and no name values has too", name)
		}
	}
	return nil
}

// mailTexts are the texts a mail names, by their IDs: it doesn't go without one of them.
func (service *Service) mailTexts(ctx context.Context, app *installed, asked mailAsked) (map[string]keptText, error) {
	ids := slices.Collect(maps.Values(asked.Kept))
	for _, id := range []string{partOf(asked.ICS).PlaceKept, partOf(asked.ICS).TextKept} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if app.data == nil || !app.data.keepsLater.Load() || app.data.readers == nil {
		return nil, saysNo(reasonGone, "the app keeps no text for its mails (leafen_mail_text)")
	}
	ctx, end := context.WithTimeout(ctx, mailTextLimit)
	defer end()
	reader, err := app.data.readers.take(ctx)
	if err != nil {
		return nil, saysNo(reasonBusy, "the app's data is busy")
	}
	defer app.data.readers.give(reader)
	texts := map[string]keptText{}
	for _, id := range ids {
		text := ""
		switch err := reader.conn.QueryRowContext(ctx, `SELECT text FROM _leafen_mail_texts WHERE id = ?`, id).Scan(&text); {
		case errors.Is(err, sql.ErrNoRows):
			return nil, saysNo(reasonGone, "no text is kept as %s (leafen_mail_text)", id)
		case err != nil:
			return nil, err
		}
		texts[id] = keptText(text)
	}
	return texts, nil
}

const mailTextLimit = 10 * time.Second

// withKept are the values that fill a mail's words, with the texts kept among them.
func withKept(values map[string]any, kept map[string]string, texts map[string]keptText) map[string]any {
	if len(kept) == 0 {
		return values
	}
	all := maps.Clone(values)
	if all == nil {
		all = map[string]any{}
	}
	for name, id := range kept {
		all[name] = texts[id]
	}
	return all
}
