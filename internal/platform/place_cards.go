package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/appengine"
)

// What an app says of the places in it that are its guests' (guests.places), to
// whoever is sent a link to one: what it is called, a line on it, and whether
// search engines may list it. Leafen keeps it, in the app's own file beside its
// data, and reads it as the page at that place is asked for (link_card.go): a
// messenger that looks at a link runs nothing of the app.
//
// It is read by anyone who has the address, or tries it, so to say something of
// a place is to say that it is there. One the app says nothing of is as one
// that isn't. What is true of them all, such as that no search engine is to
// list them, is said once of every place that begins so ("status/"), and
// stands for one that isn't there as for one that is.
//
// It stands in the server's name on a card beside a link, so no one without an
// account has it written: a run of theirs keeps none.

const (
	// placeCardText is how long a line on a place is, as an app's own on itself.
	placeCardText = maxDescription
	// placeCardsMost is how many places an app says something of.
	placeCardsMost = 10_000
	// placeCardLimit is how long the page waits for what is said of its place,
	// where the app's data is busy.
	placeCardLimit = 2 * time.Second
)

// placeCardAsked is what a worker sends leafen_place_card.
type placeCardAsked struct {
	Place string `json:"place"`
	placeCard
	Drop bool `json:"drop,omitempty"`
}

// placeCard is what is said of a place: Search is nil where the app doesn't say.
type placeCard struct {
	Title  string `json:"title,omitempty"`
	Text   string `json:"text,omitempty"`
	Search *bool  `json:"search,omitempty"`
}

func (card placeCard) empty() bool { return card.Title == "" && card.Text == "" && card.Search == nil }

// placeCardKeeper is the host function leafen_place_card for a run. What is said
// is kept whether the app is open by its address now or not; it is told only
// while it is.
func (service *Service) placeCardKeeper(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, guests, data := placeCardAsked{}, partOf(run.app.whole.Guests), run.app.data
		if json.Unmarshal(payload, &asked) != nil || asked.Place == "" || asked.Drop != asked.placeCard.empty() {
			return nil, saysNo(reasonRequest, `leafen_place_card takes {"place"} with "title", "text" or "search", or {"place", "drop": true}`)
		}
		// On one line, and with nothing in it that turns the line's way.
		card := placeCard{Title: oneLine(asked.Title), Text: oneLine(asked.Text), Search: asked.Search}
		switch {
		case len(guests.Places) == 0:
			return nil, saysNo(reasonNotDeclared, "the manifest names no places for guests (guests.places)")
		case len(asked.Place) > maxNoticeOpen:
			return nil, saysNo(reasonSize, "a place is at most %d bytes", maxNoticeOpen)
		case data == nil || !data.keepsLater.Load():
			return nil, saysNo(reasonFailed, "the app's data can't keep what is said of a place")
		case asked.Drop:
			// One the manifest names no more is let go of too.
			return []byte("{}"), data.dropPlaceCard(ctx, asked.Place)
		case !guests.holds(asked.Place):
			return nil, saysNo(reasonRequest, "%q is none of the places the manifest names for guests (guests.places)", asked.Place)
		case card.empty():
			return nil, saysNo(reasonRequest, "a place's title and text have letters in them")
		case utf8.RuneCountInString(card.Title) > cardTitleMost:
			return nil, saysNo(reasonSize, "a place's title is at most %d characters", cardTitleMost)
		case utf8.RuneCountInString(card.Text) > placeCardText:
			return nil, saysNo(reasonSize, "a place's text is at most %d characters", placeCardText)
		}
		return []byte("{}"), data.keepPlaceCard(ctx, asked.Place, card)
	}
}

func (data *appData) keepPlaceCard(ctx context.Context, place string, card placeCard) error {
	return data.changeHidden(ctx, func(ctx context.Context, tx *sql.Tx) error {
		was, search := placeCard{}, sql.NullBool{}
		err := tx.QueryRowContext(ctx, `SELECT title, text, search FROM _leafen_place_cards WHERE place = ?`, place).Scan(&was.Title, &was.Text, &search)
		says := sql.NullBool{}
		if card.Search != nil {
			says = sql.NullBool{Bool: *card.Search, Valid: true}
		}
		switch {
		case err == nil && was.Title == card.Title && was.Text == card.Text && search == says:
			return nil
		case err == nil:
			defer data.letGo()
		case !errors.Is(err, sql.ErrNoRows):
			return err
		case data.diskLow != nil && data.diskLow():
			return saysNo(reasonDiskLow, "%s", errDiskLow.Message)
		default:
			held := 0
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM _leafen_place_cards`).Scan(&held); err != nil {
				return err
			}
			if held >= placeCardsMost {
				return saysNo(reasonTooMany, "an app says something of at most %d places: drop what it says of those that are no more", placeCardsMost)
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO _leafen_place_cards (place, title, text, search, at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (place) DO UPDATE SET title = excluded.title, text = excluded.text, search = excluded.search, at = excluded.at`,
			place, card.Title, card.Text, says, appNow().UnixMilli())
		return err
	})
}

func (data *appData) dropPlaceCard(ctx context.Context, place string) error {
	return data.changeHidden(ctx, func(ctx context.Context, tx *sql.Tx) error {
		defer data.letGo()
		_, err := tx.ExecContext(ctx, `DELETE FROM _leafen_place_cards WHERE place = ?`, place)
		return err
	})
}

// placeCardAt is what an app says of a place, and for what it doesn't say of it
// itself, what it says of every place that begins so, the longest beginning first.
func (service *Service) placeCardAt(ctx context.Context, app *installed, place string) (placeCard, error) {
	said := placeCard{}
	if place == "" || !partOf(app.manifest.Guests).holds(place) || app.data == nil || !app.data.keepsLater.Load() || app.data.readers == nil {
		return said, nil
	}
	places := []string{place}
	for index, each := range place {
		if each == '/' && index+1 < len(place) {
			places = append(places, place[:index+1])
		}
	}
	names, err := json.Marshal(places)
	if err != nil {
		return said, err
	}
	ctx, end := context.WithTimeout(ctx, placeCardLimit)
	defer end()
	reader, err := app.data.readers.take(ctx)
	if err != nil {
		return said, err
	}
	defer app.data.readers.give(reader)
	rows, err := reader.conn.QueryContext(ctx, `SELECT title, text, search FROM _leafen_place_cards
		WHERE place IN (SELECT value FROM json_each(?)) ORDER BY length(place) DESC`, string(names))
	if err != nil {
		return said, err
	}
	defer rows.Close()
	for rows.Next() {
		each, search := placeCard{}, sql.NullBool{}
		if err := rows.Scan(&each.Title, &each.Text, &search); err != nil {
			return said, err
		}
		if said.Title == "" {
			said.Title = each.Title
		}
		if said.Text == "" {
			said.Text = each.Text
		}
		if said.Search == nil && search.Valid {
			said.Search = &search.Bool
		}
	}
	return said, rows.Err()
}
