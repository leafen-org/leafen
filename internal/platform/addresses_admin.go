package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// What the server's administrators write in a list of an app's (addresses.go),
// in Server admin › Apps or in a window of Leafen's over the app's own screen
// (platform-web/src/addresses.ts). A line opens the server's network to an app
// at one address, so it is written by a press of theirs alone: neither their
// agent nor an app misled by what it read writes one, whoever's yes it has.

// leadsWithin is how long an address an administrator writes is looked up.
const leadsWithin = 5 * time.Second

// addressWritten is what an administrator writes: a line anew with no number,
// or in place of the one that has it; or the one to take out of the list.
type addressWritten struct {
	App     string   `json:"app"`
	Setting string   `json:"setting"`
	Number  int      `json:"number"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Allow   []string `json:"allow"`
	Remove  bool     `json:"remove"`
}

const addressTakes = `This takes {"app": "app:<slug>", "setting": "<the list's key>", "name": "…", "address": "https://…", "allow": ["read"]}, with "number" to change one there is, or {"app", "setting", "number", "remove": true}.`

// adminAddress writes an address into a list of an app's, or changes or removes one of it.
func (service *Service) adminAddress(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	if !pressed(identity) {
		refuse(response, http.StatusForbidden, "address_person_only",
			"Only the server's administrator, pressing it on a Leafen screen, writes an address for an app: a key or an app doesn't.")
		return
	}
	asked := addressWritten{}
	if err := readJSON(request, &asked); err != nil || asked.Number < 0 || asked.Remove && asked.Number == 0 {
		refuse(response, http.StatusBadRequest, "address_invalid", addressTakes)
		return
	}
	ctx, written, leads, no := request.Context(), outbound.Listed{}, outbound.Leads{}, (*outbound.Unlisted)(nil)
	if !asked.Remove {
		read, err := outbound.ReadListed(asked.Address)
		if err != nil {
			refuse(response, http.StatusBadRequest, "address_invalid", err.Error()+".")
			return
		}
		// Looked up before anything waits for it.
		within, done := context.WithTimeout(ctx, leadsWithin)
		written = read
		leads, no = written.Leads(within)
		done()
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	setting := app.manifest.setting(asked.Setting)
	if setting.Type != settingAddresses {
		refuse(response, http.StatusNotFound, "address_no_list", "The app declares no such list of addresses.")
		return
	}
	values, err := service.settingValues(ctx, app.manifest.ID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "address_unsaved", "The address wasn't saved.")
		return
	}
	lines, before, had := listLines(setting.Key, values), listLine{}, false
	if at := slices.IndexFunc(lines, func(line listLine) bool { return line.Number == asked.Number }); at >= 0 {
		before, had = lines[at], true
	}
	if asked.Number > 0 && !had {
		refuse(response, http.StatusNotFound, "address_not_found", "The list has no such address any more.")
		return
	}
	line := listLine{Number: asked.Number, Name: oneLine(strings.TrimSpace(asked.Name)), Address: written.Address, Inside: leads.Inside, Here: leads.Here,
		Allow: slices.DeleteFunc(slices.Clone(outbound.Mays), func(may string) bool { return !slices.Contains(asked.Allow, may) })}
	if !asked.Remove {
		if had && before.Address == line.Address && no != nil && no.Why == outbound.UnlistedUnfound {
			// Its name leads nowhere just now: the line is called something else all the same.
			line.Inside, line.Here, no = before.Inside, before.Here, nil
		}
		if refused := lineRefusal(setting, line, asked.Allow, written.Site(), no); refused != nil {
			refuseAs(response, refused)
			return
		}
		switch {
		case had && before.Address == line.Address && line.Inside && !before.Inside:
			refuse(response, http.StatusConflict, "address_moved_inside",
				"The address leads inside this server's network now, and didn't as it was written: remove it from the list and add it again if the app is to go there.")
			return
		case !had && len(lines) >= listMost:
			refuse(response, http.StatusConflict, "address_too_many", "A list holds at most "+strconv.Itoa(listMost)+" addresses.")
			return
		}
	}
	number, err := service.keepLine(ctx, app, setting, lines, line, asked.Remove, identity.UserID)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "address_unsaved", "The address wasn't saved.")
		return
	}
	name := line.Name
	if asked.Remove {
		name = before.Name
	}
	uncertified := false
	if had && !asked.Remove && before.same(line) {
		nothingChanged(ctx)
	} else {
		// By what the line is called, and never where it goes.
		service.notedGiven(ctx, identity.UserID, account.AppSetting, app, append(calledIn(setting.Name, setting.Key), map[string]string{"en": name}), had, !asked.Remove)
		service.didWithHanded(ctx, managedAs(app), didAddress, identity.UserID, managedNote{})
		if had && (asked.Remove || before.Address != line.Address || slices.ContainsFunc(before.Allow, func(may string) bool { return !slices.Contains(line.Allow, may) })) {
			endTrusted(app, before.host())
			key := lineKey(setting.Key, before.Number)
			uncertified = !asked.Remove && len(app.manifest.trusted(key, linesIn(setting.Key, values))) > 0 && before.place() != line.place()
		}
	}
	service.answerConnections(response, ctx, app, identity, map[string]any{"number": number, "certificateDropped": uncertified})
}

// lineRefusal is why an administrator's line isn't one of a list's, nil for one that is.
func lineRefusal(setting settingPart, line listLine, allow []string, site bool, no *outbound.Unlisted) *account.AppRefusal {
	refused := func(code, message string) *account.AppRefusal {
		return &account.AppRefusal{Status: http.StatusBadRequest, Body: refusalBody(code, message)}
	}
	switch {
	case line.Name == "" || len([]rune(line.Name)) > listNameRunes:
		return refused("address_name", "An address of the list has a name of at most "+strconv.Itoa(listNameRunes)+" letters.")
	case len(line.Allow) == 0 || len(line.Allow) != len(allow) || len(line.may(setting)) != len(line.Allow):
		return refused("address_allow", "allow is what the app may do at the address, of what it asks: "+strings.Join(setting.Allow, ", ")+".")
	case !site && !slices.Equal(line.Allow, []string{outbound.MayPort}):
		return refused("address_port_only", "At a host and a port the app only looks whether the port is open: write a site's address, with https:// or http://, for it to read or send there.")
	case no != nil:
		return refused("address_"+no.Why, no.Error()+".")
	}
	return nil
}

// keepLine writes a line of a list, with the next number where it has none, or
// takes it out. A number taken out is given to no other: the last one given is
// kept, as long as the app's data may be.
func (service *Service) keepLine(ctx context.Context, app *installed, setting settingPart, lines []listLine, line listLine, remove bool, by string) (int, error) {
	tx, err := service.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	appID, moved := app.manifest.ID, remove
	if line.Number == 0 {
		last := 0
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(CAST(value AS INTEGER)), 0) FROM app_settings WHERE app_id = ? AND key = ?`, appID, setting.Key+listAt).Scan(&last); err != nil {
			return 0, err
		}
		for _, each := range lines {
			last = max(last, each.Number)
		}
		line.Number = last + 1
		if err := keepAdministered(ctx, tx, appID, setting.Key+listAt, strconv.Itoa(line.Number), by); err != nil {
			return 0, err
		}
	} else if at := slices.IndexFunc(lines, func(each listLine) bool { return each.Number == line.Number }); at >= 0 {
		moved = remove || lines[at].place() != line.place()
	}
	key := lineKey(setting.Key, line.Number)
	if moved {
		if _, err := tx.ExecContext(ctx, `DELETE FROM app_settings WHERE app_id = ? AND key IN (?, ?)`, appID, key, key+certificateAt); err != nil {
			return 0, err
		}
	}
	if !remove {
		kept, err := json.Marshal(line)
		if err == nil {
			err = keepAdministered(ctx, tx, appID, key, string(kept), by)
		}
		if err != nil {
			return 0, err
		}
	}
	return line.Number, tx.Commit()
}

func (line listLine) same(other listLine) bool {
	return line.Name == other.Name && line.Address == other.Address && slices.Equal(line.Allow, other.Allow) && line.Inside == other.Inside && line.Here == other.Here
}

// place is the server a line's address names: a certificate trusted at one is at no other.
func (line listLine) place() string { return whereOf(settingPart{Type: settingURL}, line.site()) }

// host is the host a line's address names.
func (line listLine) host() string {
	if line.site() == "" {
		host, _, _ := outbound.ParseSettingAddress(line.Address, 0)
		return host
	}
	if at, err := url.Parse(line.Address); err == nil {
		return at.Hostname()
	}
	return ""
}

// listForPerson answers the window over an app's screen that takes an address
// for a list of its (askAddress in the SDK) what the list is and whether its
// person writes there: GET /a/<slug>/_/addresses?setting=targets. One whose way
// out is off is told to be shut and no more: an app can't tell it from an empty
// one by can, and the window that turns it on comes first.
func (service *Service) listForPerson(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	ctx, key := request.Context(), request.URL.Query().Get("setting")
	setting := app.whole.setting(key)
	if setting.Type != settingAddresses {
		refuse(response, http.StatusNotFound, "address_no_list", "The app has no such list.")
		return
	}
	if _, no := app.list(key); no != nil {
		answer(response, map[string]any{"shut": true})
		return
	}
	writes := false
	if service.checks.Administrator != nil && pressed(identity) {
		// dropped read: unread, they are told an administrator writes it
		writes, _ = service.checks.Administrator(ctx, identity.UserID)
	}
	language := service.language(ctx, identity.UserID)
	told := map[string]any{"writes": writes, "name": nameIn(setting.Name, language)}
	if writes {
		values, err := service.settingValues(ctx, app.manifest.ID)
		if err != nil {
			refuse(response, http.StatusInternalServerError, "addresses_unread", "The app's addresses couldn't be read.")
			return
		}
		told["help"], told["allow"], told["full"] = nameIn(setting.Help, language), listLine{Allow: outbound.Mays}.may(setting), len(listLines(key, values)) >= listMost
	}
	answer(response, told)
}
