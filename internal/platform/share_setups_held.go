package platform

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/outbound"
)

// An address outside in a setup that came in is where someone elsewhere had
// the app send: to their own webhook, at a service the administrator lets this
// app reach too. So the app sends nothing there till someone who manages it
// here turned the address on (Held, Open). What it reaches otherwise goes on as
// it did.
//
// An address is held where the app could send to it by its manifest: under an
// address its relay or its screen reaches, or a mail address in an app that
// mails. One it only reads (network.web) isn't, nor is one it is told apart in
// pieces, which goes nowhere the administrator didn't open all the same.

// addressesIn are the addresses in a setup's data its app could send to.
func (service *Service) addressesIn(ctx context.Context, app *installed, data json.RawMessage) ([]string, error) {
	network := partOf(app.whole.Network)
	mails := partOf(network.Mail).To == mailAnyone
	if len(network.Relay) == 0 && len(network.Direct) == 0 && !mails {
		return nil, nil
	}
	settings, err := service.settingValues(ctx, app.manifest.ID)
	if err != nil {
		return nil, err
	}
	// Anywhere is where an address of it isn't given by the administrator yet.
	reached := reachedOutside{mails: mails}
	entries := []string{}
	for _, entry := range network.Relay {
		if key, named := outbound.SettingName(entry.URL); named {
			if app.whole.setting(key).Type == settingAddresses {
				continue // called by its number there alone
			}
			entry.URL = settings[key]
			reached.anywhere = reached.anywhere || entry.URL == ""
		}
		entries = append(entries, entry.URL)
	}
	for _, entry := range network.Direct {
		entries = append(entries, entry.URL)
	}
	for _, entry := range entries {
		if at, read := sentToText(entry); read {
			reached.at = append(reached.at, at)
		}
	}
	return reached.addressesIn(data), nil
}

// holdAddresses keeps shut the addresses in a setup that is about to come in.
func (service *Service) holdAddresses(ctx context.Context, app *installed, id, name string, data json.RawMessage) error {
	addresses, err := service.addressesIn(ctx, app, data)
	if err != nil {
		return err
	}
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, address := range addresses {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO addresses_held (brought, address, app_id, name) VALUES (?, ?, ?, ?)`, id, address, app.manifest.ID, name); err != nil {
			return err
		}
	}
	return service.heldKept(tx)
}

// heldKept keeps what is shut now, and has the screens that stand open told: a page around one follows what it reaches (screen_ways.go).
func (service *Service) heldKept(tx *sql.Tx) error {
	err := tx.Commit()
	if err == nil {
		service.waysMoved.all()
	}
	return err
}

// dropAddresses lets go of what a setup's addresses were held by, as it goes or didn't come in.
func (service *Service) dropAddresses(ctx context.Context, id string) error {
	_, err := service.records().ExecContext(ctx, `DELETE FROM addresses_held WHERE brought = ?`, id)
	return err
}

// heldAddress is an address a setup brought, as platform.db has it.
type heldAddress struct {
	brought, address, name string
	open                   bool
}

func (service *Service) heldAddresses(ctx context.Context, appID string) ([]heldAddress, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT brought, address, name, opened_at != '' FROM addresses_held WHERE app_id = ? ORDER BY brought, address`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	held := []heldAddress{}
	for rows.Next() {
		each := heldAddress{}
		if err := rows.Scan(&each.brought, &each.address, &each.name, &each.open); err != nil {
			return nil, err
		}
		held = append(held, each)
	}
	return held, rows.Err()
}

// errAddressBrought is the no of an address that came in with a setup and that no one here turned on.
var errAddressBrought = saysNo(reasonNotApproved, "This address came with something someone imported, and nobody who manages the app turned it on yet.")

// broughtShut is why an app sends nothing to an address, nil where it may: a
// setup brought it, and it isn't on. What is on opens an address where it says
// as much of it as the one that is shut, or more. On for one setup it is on for
// the app, which can't tell for which it sends.
func (service *Service) broughtShut(ctx context.Context, appID string, to sentTo) error {
	held, err := service.heldAddresses(ctx, appID)
	if err != nil {
		return err
	}
	shut, open := []sentTo{}, []sentTo{}
	for _, each := range held {
		if at, read := sentToText(each.address); read && at.holds(to) {
			if each.open {
				open = append(open, at)
			} else {
				shut = append(shut, at)
			}
		}
	}
	for _, at := range shut {
		if !slices.ContainsFunc(open, at.holds) {
			return errAddressBrought
		}
	}
	return nil
}

// besideShut says whether an address an app's screen reaches by itself has one below it that is shut.
func besideShut(held []heldAddress, entry string) bool {
	at, read := sentToText(entry)
	return read && slices.ContainsFunc(held, func(each heldAddress) bool {
		to, read := sentToText(each.address)
		return read && !each.open && at.covers(to)
	})
}

// heldID is what one of them goes by: each address is one thing to turn on.
func heldID(address string) string {
	sum := sha256.Sum256([]byte(address))
	return hex.EncodeToString(sum[:12])
}

// setupHeld are the addresses a setup brought, to those who manage the app, to
// whoever brought it in, and to the server's administrator, who turns them off
// (turnHeld) and is told no name of it where the app was passed on to another:
// an address may be a key of its own, and nobody else is told it.
func (service *Service) setupHeld(ctx context.Context, by account.Identity, id string, brought bringin.Brought) ([]bringin.Held, error) {
	ref := setupRef{}
	if brought.Kind != bringin.KindSetup || json.Unmarshal(brought.Ref, &ref) != nil {
		return nil, nil
	}
	manages, administers, err := service.turnsHeld(ctx, ref.App, by.UserID)
	theirs := manages || ref.By != "" && ref.By == by.UserID
	if err != nil || !theirs && !administers {
		return nil, err
	}
	app, installed := service.installedByID(ref.App)
	addresses, err := service.heldAddresses(ctx, ref.App)
	if err != nil {
		return nil, err
	}
	lines := []bringin.Held{}
	for _, each := range addresses {
		if each.brought != broughtID(id, brought.N) {
			continue
		}
		state, where := bringin.HeldShut, ref.App
		if each.open || slices.ContainsFunc(addresses, func(other heldAddress) bool { return other.open && other.address == each.address }) {
			state = bringin.HeldOpen
		}
		if !installed {
			state = bringin.HeldGone
		} else {
			where = app.manifest.NameIn(service.language(ctx, by.UserID))
		}
		line := bringin.Held{ID: heldID(each.address), What: bringin.HeldSends, State: state, Where: where,
			To: []string{each.address}, Sends: []meant.Line{meant.ShareSetupSends(meant.Name(where))}, Same: 1}
		if theirs {
			line.Name, line.At = each.name, brought.Opens
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// turnsHeld says whether someone manages an app, and whether they administer
// the server, an app of which may be passed on to others (managesApp).
func (service *Service) turnsHeld(ctx context.Context, appID, userID string) (manages, administers bool, err error) {
	if manages, err = service.managesApp(ctx, appID, userID); err != nil || service.checks.Administrator == nil {
		return manages, false, err
	}
	administers, err = service.checks.Administrator(ctx, userID)
	return manages, administers, err
}

// turnHeld turns addresses a setup brought on for the app, as one of those who
// manage it may, or off again wherever else they came with, as the server's
// administrator may too.
func (service *Service) turnHeld(ctx context.Context, by account.Identity, id string, brought bringin.Brought, ids []string, on bool) error {
	ref := setupRef{}
	if brought.Kind != bringin.KindSetup || len(ids) == 0 {
		return nil
	}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		return err
	}
	manages, administers, err := service.turnsHeld(ctx, ref.App, by.UserID)
	if err != nil {
		return err
	}
	if !manages && (on || !administers) {
		name := ref.App
		if app, held := service.installedByID(ref.App); held {
			name = app.manifest.NameIn(service.language(ctx, by.UserID))
		}
		return shareRefused("setup_opened_by_manager", meant.ShareSetupOpenedByManager(meant.Name(name)))
	}
	addresses, err := service.heldAddresses(ctx, ref.App)
	if err != nil {
		return err
	}
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, each := range addresses {
		if each.brought != broughtID(id, brought.N) || !slices.Contains(ids, heldID(each.address)) {
			continue
		}
		change, values := `UPDATE addresses_held SET opened_by = ?, opened_at = ? WHERE app_id = ? AND address = ? AND brought = ?`, []any{by.UserID, stamp(appNow()), ref.App, each.address, each.brought}
		if !on {
			change, values = `UPDATE addresses_held SET opened_by = '', opened_at = '' WHERE app_id = ? AND address = ?`, []any{ref.App, each.address}
		}
		if _, err := tx.ExecContext(ctx, change, values...); err != nil {
			return err
		}
	}
	return service.heldKept(tx)
}
