package platform

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// What a part of an app waits for of the administrator, beside being opened:
// an address (settings), a secret, an account of the app's own, an outside
// login's registration, their word that people may give the app accounts of
// theirs, or that a public endpoint answers anyone. One reading says of each part what isn't given yet, and whether the
// part does nothing without it. What the app is told it may do (can), what
// Leafen's window says of a part (explain) and whether the people who asked
// for it are answered all go by it, so that none says a part works while the
// call of it is refused for want of one. What a person hasn't given is none of
// it: the app asks them for that itself (askCredential, logIn).

// The kinds of what an administrator gives.
const (
	givesAddress = "address"
	// givesAddresses is a list with none in it (addresses.go).
	givesAddresses = "addresses"
	givesSecret    = "secret"
	givesAccount   = "account"
	givesLogin     = "login"
	// givesPeople is their word that people may give the app accounts of theirs.
	givesPeople = "people"
	// givesService is one of the server's own services, turned on for everyone.
	givesService = "service"
	// givesEndpoint is their word that a public endpoint answers anyone (endpoint_open.go).
	givesEndpoint = "endpoint"
)

// ungiven is one thing the administrator hasn't given an app.
type ungiven struct {
	kind, key string
	names     map[string]string
}

// awaiting is what a part of an app waits for, and whether nothing of the part
// works till then: one with an entry that wants nothing goes on by that one.
type awaiting struct {
	things []ungiven
	shut   bool
}

func (waits *awaiting) add(kind, key string, names map[string]string) {
	if !slices.ContainsFunc(waits.things, func(each ungiven) bool { return each.kind == kind && each.key == key }) {
		waits.things = append(waits.things, ungiven{kind: kind, key: key, names: names})
	}
}

// why is why it waits, by a name of refusals.go, "" where nothing is missing:
// what the administrator lets by a word is theirs to approve, and the rest to set.
func (waits awaiting) why() string {
	switch {
	case len(waits.things) == 0:
		return ""
	case slices.ContainsFunc(waits.things, func(each ungiven) bool { return each.kind != givesPeople && each.kind != givesEndpoint }):
		return reasonNotSet
	}
	return reasonNotApproved
}

// givenHere says one of those is given in the window that says why: an address
// typed there, the word that lets people, or the one that opens an endpoint.
// The rest are Server admin's.
func (waits awaiting) givenHere() bool {
	return waits.wants(givesAddress) || waits.wants(givesPeople) || waits.wants(givesEndpoint)
}

// kept says one of those is a secret, or an account of the app's own, which
// whoever keeps the app's secrets gives (dutySecrets).
func (waits awaiting) kept() bool { return waits.wants(givesSecret) || waits.wants(givesAccount) }

func (waits awaiting) wants(kind string) bool {
	return slices.ContainsFunc(waits.things, func(each ungiven) bool { return each.kind == kind })
}

// awaits is what a part of an app waits for now. Unread, it is refused as Leafen's own failure.
func (service *Service) awaits(ctx context.Context, app *installed, part door) (awaiting, error) {
	if part.given == nil {
		return awaiting{}, nil
	}
	waits, err := part.given(ctx, service, app)
	if err != nil {
		return awaiting{}, saysNo(reasonFailed, "What the administrator gives the app couldn't be read (%s).", part.name)
	}
	waits.shut = waits.shut && len(waits.things) > 0
	return waits, nil
}

// relayGiven is what an app's calls through the relay wait for. A secret not
// given stops the calls that send it and no others, so none of them shuts the
// part: an app may read a service without a key it can have.
func relayGiven(ctx context.Context, service *Service, app *installed) (awaiting, error) {
	settings, err := service.settingValues(ctx, app.manifest.ID)
	secrets, unread := service.secretValues(ctx, app.manifest.ID)
	waits := awaiting{shut: true}
	for _, entry := range partOf(app.manifest.Network).Relay {
		key, named := outbound.SettingName(entry.URL)
		if app.manifest.isList(entry) {
			if len(listLines(key, settings)) == 0 {
				waits.add(givesAddresses, key, app.manifest.setting(key).Name)
			} else {
				waits.shut = false
			}
			continue
		}
		if named && settings[key] == "" {
			waits.add(givesAddress, key, app.manifest.setting(key).Name)
		} else {
			waits.shut = false
		}
		for _, name := range entry.Secrets {
			if secrets[name] == "" {
				waits.add(givesSecret, name, nil)
			}
		}
		_, unasked := service.credentialsGiven(ctx, app, entry.Credentials, &waits)
		err = errors.Join(err, unasked)
	}
	return waits, errors.Join(err, unread)
}

// socketsGiven is what an app's sockets wait for: one Leafen logs in opens by one of the entry's accounts alone.
func socketsGiven(ctx context.Context, service *Service, app *installed) (awaiting, error) {
	settings, err := service.settingValues(ctx, app.manifest.ID)
	waits := awaiting{shut: true}
	for _, socket := range partOf(app.manifest.Network).Sockets {
		opens := true
		if key, named := outbound.SettingName(socket.Host); named {
			setting := app.manifest.setting(key)
			if _, _, unset := outbound.ParseSettingAddress(settings[key], setting.DefaultPort); unset != nil {
				opens = false
				waits.add(givesAddress, key, setting.Name)
			}
		}
		any, unread := service.credentialsGiven(ctx, app, socket.Credentials, &waits)
		err = errors.Join(err, unread)
		if opens && (any || socket.Login == "") {
			waits.shut = false
		}
	}
	return waits, err
}

// oauthGiven is what an app's outside logins wait for: a registration with the
// provider, where the app carries none, and the administrator's own login for
// one of the app's, which the app's screen may ask them for itself.
func oauthGiven(ctx context.Context, service *Service, app *installed) (awaiting, error) {
	waits := awaiting{shut: true}
	for _, provider := range partOf(app.manifest.Network).OAuth {
		_, err := service.registration(ctx, app, provider)
		switch {
		case errors.Is(err, errOAuthNotReady):
			waits.add(givesLogin, provider.Key, nil)
			continue
		case err != nil:
			return waits, err
		}
		waits.shut = false
		if !provider.ForApp() {
			continue
		}
		connected := false
		if err := service.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM oauth_tokens WHERE app_id = ? AND provider = ? AND holder = '')`,
			app.manifest.ID, provider.Key).Scan(&connected); err != nil {
			return waits, err
		}
		if !connected {
			waits.add(givesLogin, provider.Key, nil)
		}
	}
	return waits, nil
}

// credentialGiven is what the accounts an app asks for wait for. One that asks
// people for theirs is for that, whatever it has of its own beside.
func credentialGiven(ctx context.Context, service *Service, app *installed) (awaiting, error) {
	keys, waits := []string{}, awaiting{}
	for _, each := range app.manifest.Credentials {
		keys = append(keys, each.Key)
	}
	any, err := service.credentialsGiven(ctx, app, keys, &waits)
	waits.shut = !any
	if len(app.manifest.given()) > 0 {
		waits.shut = slices.ContainsFunc(waits.things, func(each ungiven) bool { return each.kind == givesPeople })
	}
	return waits, err
}

// credentialsGiven adds what the credentials named wait for, and says whether
// one of them wants nothing of the administrator any more.
func (service *Service) credentialsGiven(ctx context.Context, app *installed, keys []string, waits *awaiting) (any bool, err error) {
	for _, key := range keys {
		credential, declared := app.manifest.credential(key)
		if !declared {
			continue
		}
		if credential.Owner != ownerApp {
			on, unread := service.credentialsOn(ctx, app.manifest.ID)
			if err = errors.Join(err, unread); on {
				any = true
			} else {
				waits.add(givesPeople, "", nil)
			}
			continue
		}
		switch _, missing := service.credentialKept(ctx, app.manifest.ID, noOne, key); {
		case missing == nil:
			any = true
		case errors.Is(missing, errCredentialNotGiven):
			waits.add(givesAccount, key, credential.Name)
		default:
			err = errors.Join(err, missing)
		}
	}
	return any, err
}

// serviceGiven is what a part that is one of the server's services waits for: the service, turned on.
func serviceGiven(name string) func(context.Context, *Service, *installed) (awaiting, error) {
	return func(_ context.Context, service *Service, _ *installed) (awaiting, error) {
		waits := awaiting{shut: true}
		if service.checks.ServiceStanding != nil && service.checks.ServiceStanding(name) != account.ServiceIsOn {
			waits.add(givesService, name, nil)
		}
		return waits, nil
	}
}

// ungivenView is one of those as Leafen's window tells it, with what an address is typed by.
type ungivenView struct {
	Kind string `json:"kind"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name,omitempty"`
	Help string `json:"help,omitempty"`
	// Type is "url" for a site's address, and DefaultPort the port of a host's written without one.
	Type        string `json:"type,omitempty"`
	DefaultPort int    `json:"defaultPort,omitzero"`
	// Short is the short address an endpoint is opened with there, for the administrator who opens it (wishedShort).
	Short string `json:"short,omitempty"`
	// Images says that its images show on other websites too, once open.
	Images bool `json:"images,omitempty"`
	// Frames says that its pages show other websites inside them.
	Frames bool `json:"frames,omitempty"`
}

// told are those a part waits for as the window tells them, in a language. The
// name of a secret or a login is the manifest's key for it, as Server admin has it.
func (waits awaiting) told(manifest Manifest, language string) []ungivenView {
	views := []ungivenView{}
	for _, each := range waits.things {
		view := ungivenView{Kind: each.kind, Key: each.key, Name: cmp.Or(nameIn(each.names, language), each.key)}
		if each.kind == givesAddress {
			setting := manifest.setting(each.key)
			view.Help, view.DefaultPort = nameIn(setting.Help, language), setting.DefaultPort
			if setting.Type == settingURL {
				view.Type = settingURL
			}
		}
		views = append(views, view)
	}
	return views
}

// servicesAt is where in Server admin the server's services are turned on.
const servicesAt = "/server/apps?part=installed"

// personOwes are the accounts a part of an app may use that its person hasn't
// given it, or connected, by what they are called in their language: theirs to
// give in the app itself, and so no reason that it doesn't work.
func (service *Service) personOwes(ctx context.Context, app *installed, name, userID string) []string {
	network, credentials, logins := partOf(app.manifest.Network), []string{}, []string{}
	switch name {
	case "network.relay":
		for _, entry := range network.Relay {
			credentials, logins = append(credentials, entry.Credentials...), append(logins, entry.OAuth...)
		}
	case "network.sockets":
		for _, socket := range network.Sockets {
			credentials = append(credentials, socket.Credentials...)
		}
	case "network.oauth":
		for _, provider := range network.OAuth {
			logins = append(logins, provider.Key)
		}
	case "credentials":
		for _, credential := range app.manifest.Credentials {
			credentials = append(credentials, credential.Key)
		}
	default:
		return nil
	}
	language, owed := service.language(ctx, userID), []string{}
	owes := func(query, key, called string) {
		if !service.stood(ctx, query, app.manifest.ID, key, userID) && !slices.Contains(owed, called) {
			owed = append(owed, called)
		}
	}
	for _, key := range credentials {
		if credential, declared := app.manifest.asksPerson(key); declared {
			owes(`SELECT 1 FROM person_credentials WHERE app_id = ? AND `+accountsOfCredential+` = ? AND user_id = ?`, key, cmp.Or(nameIn(credential.Name, language), key))
		}
	}
	for _, key := range logins {
		if provider, declared := app.manifest.provider(key); declared && !provider.ForApp() {
			owes(`SELECT 1 FROM oauth_tokens WHERE app_id = ? AND `+accountsOfLogin+` = ? AND holder = ?`, key, key)
		}
	}
	return owed
}
