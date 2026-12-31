package platform

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// A list of addresses the server's administrators write for an app, one by
// one: for an app that can't know them beforehand, nor how many there are — one
// that watches a company's servers, or the machines of a home. Its manifest
// asks for the list alone, and what the app may be let do at an address of it
// (settings, type "addresses", allow); each line is an administrator's own: a
// name, one address, and what the app may do there of what it asked. So the
// install opens none of them, and a new version brings none.
//
// The app goes by a line's number, {{setting:KEY#3}}, and never by an address
// of its own finding. A number stays its line's, and is given to no other
// after it: what the app keeps of number 3 is of the address it was given for.
// The app reads the lines, and can't write one.
//
// A list is a way out like the manifest's relay, and stands among its entries
// as one at the administrator's choice (goesToLists): so it opens and closes
// with that part, waits in an update as anything the version before didn't ask,
// and is told wherever the relay is.

const (
	// listMost is how many addresses a list holds, and listNameRunes how long the name of one is.
	listMost      = 100
	listNameRunes = 60
	// listAt stands between a list's key and a line's number, in app_settings and as
	// a worker names one; after it alone, the key is of the last number given.
	listAt = "#"
)

// listLine is an address of a list as it is kept in app_settings, by the
// list's key and its number.
type listLine struct {
	Number  int      `json:"-"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Allow   []string `json:"allow"`
	// Inside says it led inside the server's network as it was written, and Here
	// to the server's own machine: one that didn't is never called where it leads inside since.
	Inside bool `json:"inside,omitempty"`
	Here   bool `json:"here,omitempty"`
}

// lineKey is a line's key in app_settings.
func lineKey(list string, number int) string { return list + listAt + strconv.Itoa(number) }

// goesToLists has the relay hold each list of addresses the manifest asks for,
// as an entry at the administrator's choice.
func (manifest *Manifest) goesToLists() {
	for _, setting := range manifest.Settings {
		if setting.Type != settingAddresses {
			continue
		}
		if manifest.Network == nil {
			manifest.Network = &networkPart{}
		}
		manifest.Network.Relay = append(manifest.Network.Relay, relayEntry{URL: "{{setting:" + setting.Key + "}}", PrivateNetwork: true})
	}
}

// isList says an entry of the relay's stands for a list of addresses.
func (manifest Manifest) isList(entry relayEntry) bool {
	key, named := outbound.SettingName(entry.URL)
	return named && manifest.setting(key).Type == settingAddresses
}

// listLines are the addresses of a list, by their numbers, from what the
// administrator gave the app (settingValues).
func listLines(list string, values map[string]string) []listLine {
	lines := []listLine{}
	for key, value := range values {
		after, of := strings.CutPrefix(key, list+listAt)
		number, err := strconv.Atoi(after)
		line := listLine{}
		if !of || err != nil || number < 1 || json.Unmarshal([]byte(value), &line) != nil {
			continue
		}
		line.Number = number
		lines = append(lines, line)
	}
	slices.SortFunc(lines, func(one, other listLine) int { return one.Number - other.Number })
	return lines
}

// may is what the app is let do at a line's address: what the administrator
// said there, and no more than the manifest asks now.
func (line listLine) may(setting settingPart) []string {
	return slices.DeleteFunc(slices.Clone(outbound.Mays), func(may string) bool {
		return !slices.Contains(line.Allow, may) || !slices.Contains(setting.Allow, may)
	})
}

// site is a line's address as a site's of its own, "" for one whose port alone is looked at.
func (line listLine) site() string {
	if strings.Contains(line.Address, "://") {
		return line.Address
	}
	return ""
}

// linesIn are an app's addresses with each site's of a list beside them as if
// it were a setting of its own, by its line's key: what is kept for the address
// of one, the certificate trusted there, is kept for that of the other.
func linesIn(list string, values map[string]string) map[string]string {
	with := maps.Clone(values)
	for _, line := range listLines(list, values) {
		with[lineKey(list, line.Number)] = line.site()
	}
	return with
}

// settingOrLine is a setting by its key, or a line of a list by its key, as a
// setting of its own for a site's address.
func (manifest Manifest) settingOrLine(key string) settingPart {
	list, _, line := strings.Cut(key, listAt)
	if setting := manifest.setting(list); line && setting.Type == settingAddresses {
		return settingPart{Key: key, Type: settingURL, Name: setting.Name}
	}
	return manifest.setting(key)
}

// list is a list of addresses of an app's that is open to it, by its key, or why it is none.
func (app *installed) list(key string) (settingPart, error) {
	if app.whole.setting(key).Type != settingAddresses {
		return settingPart{}, saysNo(reasonNotDeclared, "The manifest declares no list %q of addresses for the administrator to keep (settings).", key)
	}
	if no := app.keptShut("network.relay"); no != nil {
		return settingPart{}, no
	}
	setting := app.manifest.setting(key)
	if setting.Type != settingAddresses || !slices.ContainsFunc(partOf(app.manifest.Network).Relay, func(entry relayEntry) bool { return goesTo(entry.URL, key) }) {
		return settingPart{}, saysNo(reasonNotApproved, "The administrator hasn't opened the list %q of this version yet.", key).by(causePartClosed)
	}
	return setting, nil
}

// numberedAddress is an address of a list as a worker names it, with what follows it.
var numberedAddress = regexp.MustCompile(`^\{\{setting:([a-z][a-zA-Z0-9_-]{0,47})#([1-9][0-9]{0,8})\}\}(.*)$`)

// atLine is the line a call names, as the relay's one entry of it, with the
// address it asks for there; false for a call that names none.
func (reach *reachOut) atLine(address string) (at string, entry outbound.Entry, named bool, no error) {
	match := numberedAddress.FindStringSubmatch(address)
	if match == nil {
		return "", outbound.Entry{}, false, nil
	}
	app, list, rest := reach.run.app, match[1], match[3]
	number, _ := strconv.Atoi(match[2])
	refused := func(reason, format string, values ...any) (string, outbound.Entry, bool, error) {
		return "", outbound.Entry{}, true, saysNo(reason, format, values...)
	}
	if reach.run.kind() == runOfGuest {
		return refused(reasonGuests, "What someone with no account sets going reaches no address of a list the administrator keeps.")
	}
	setting, no := app.list(list)
	if no != nil {
		return "", outbound.Entry{}, true, no
	}
	lines := listLines(list, reach.settings)
	index := slices.IndexFunc(lines, func(line listLine) bool { return line.Number == number })
	switch {
	case index < 0:
		return refused(reasonNotSet, "The administrator's list %q has no address %d now.", list, number)
	case rest != "" && !strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, "?"):
		return refused(reasonRequest, "What follows {{setting:%s#%d}} starts with a slash.", list, number)
	}
	line, key := lines[index], lineKey(list, number)
	entry = outbound.Entry{URL: line.Address, PrivateNetwork: line.Inside, Setting: key, Trust: app.manifest.trusted(key, linesIn(list, reach.settings)), May: line.may(setting)}
	if at = line.Address; strings.HasPrefix(rest, "/") {
		at = strings.TrimSuffix(at, "/")
	}
	return at + rest, entry, true, nil
}

// lookAtPort looks whether an address of a list takes connections, and keeps the record of it.
func (reach *reachOut) lookAtPort(ctx context.Context, asked relayOne) (outbound.PortAnswer, error) {
	if asked.Method != "" || len(asked.Headers) > 0 || asked.Body != "" || asked.BodyBase64 || asked.Redirects != nil || asked.any() {
		return outbound.PortAnswer{}, saysNo(reasonRequest, `A look at a port takes {"url": "{{setting:KEY#3}}", "port": true} and "timeoutSeconds" alone: it sends nothing.`)
	}
	at, entry, named, no := reach.atLine(asked.URL)
	switch {
	case no != nil:
		return outbound.PortAnswer{}, no
	case !named:
		return outbound.PortAnswer{}, saysNo(reasonRequest, "A port is looked at by the number of an address in a list the administrator keeps: {{setting:KEY#3}}.")
	case at != entry.URL:
		return outbound.PortAnswer{}, saysNo(reasonRequest, "A look at a port takes no path after the number.")
	}
	call := reach.call
	call.Entries, call.Web = []outbound.Entry{entry}, false
	said, record, err := outbound.LookAtPort(ctx, call, entry, asked.TimeoutSeconds)
	reach.service.recordRelay(context.WithoutCancel(ctx), reach.run.app.manifest.ID, reach.run.person, record)
	return said, err
}

// listAsked is what a worker sends leafen_addresses: the list, by its key.
type listAsked struct {
	Setting string `json:"setting"`
}

// listed is an address of a list as the app reads it: what it is called by the
// administrator, where it is, and what the app may do there.
type listed struct {
	Number  int      `json:"number"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Allow   []string `json:"allow"`
}

// lister is the host function leafen_addresses for one run.
func (service *Service) lister(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := listAsked{}
		if json.Unmarshal(payload, &asked) != nil || asked.Setting == "" {
			return nil, saysNo(reasonRequest, `leafen_addresses takes {"setting": "<the list's key>"}`)
		}
		setting, no := run.app.list(asked.Setting)
		if no != nil {
			return nil, no
		}
		values, err := service.settingValues(ctx, run.app.manifest.ID)
		if err != nil {
			return nil, saysNo(reasonFailed, "The app's addresses couldn't be read.")
		}
		lines := []listed{}
		for _, line := range listLines(setting.Key, values) {
			lines = append(lines, listed{Number: line.Number, Name: line.Name, Address: line.Address, Allow: line.may(setting)})
		}
		return json.Marshal(map[string]any{"addresses": lines})
	}
}

// lineView is an address of a list as the administrator sees it.
type lineView struct {
	Number  int      `json:"number"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Allow   []string `json:"allow"`
	Inside  bool     `json:"inside,omitempty"`
	Here    bool     `json:"here,omitempty"`
	// Certified and Certificate are as an address's of its own (settingView).
	Certified   bool             `json:"certified,omitempty"`
	Certificate *certificateView `json:"certificate,omitempty"`
}

// linesViewed are the addresses of a list as the administrator sees them.
func (manifest Manifest) linesViewed(setting settingPart, values map[string]string) []lineView {
	views, with := []lineView{}, linesIn(setting.Key, values)
	for _, line := range listLines(setting.Key, values) {
		own := manifest.settingOrLine(lineKey(setting.Key, line.Number))
		views = append(views, lineView{Number: line.Number, Name: line.Name, Address: line.Address, Allow: line.may(setting), Inside: line.Inside, Here: line.Here,
			Certified: line.site() != "" && manifest.meetsByTLS(own, line.site()), Certificate: manifest.certificateOf(own, with)})
	}
	return views
}
