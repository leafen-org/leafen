package platform

import (
	"context"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// Several accounts of a person's at one place (outbound's accounts_named.go):
// more than one of a login (oauth.go) or of a credential (connections.go), each
// by the name the app gives it. The one the app calls by the login's or
// credential's key alone is the one it had before there were names; the others
// stand beside it, in the same tables, by KEY:NAME in place of KEY, which no
// key of a manifest can be. Each is connected, renewed and let go of by itself.
// What the app has for itself (owner "app") stays one.

const (
	// accountsEach is how many a person may have of one login or credential.
	accountsEach = 20

	// accountsOfLogin and accountsOfCredential are whose key a row is of, whichever account of it.
	accountsOfLogin      = `substr(provider, 1, instr(provider || ':', ':') - 1)`
	accountsOfCredential = `substr(key, 1, instr(key || ':', ':') - 1)`
)

// providerNamed is one of the app's outside logins, for the account of it
// named (KEY, or KEY:NAME).
func (manifest Manifest) providerNamed(named string) (outbound.Provider, bool) {
	key, name, ok := outbound.AccountNamed(named)
	provider, declared := manifest.provider(key)
	if !ok || !declared || name != "" && provider.ForApp() {
		return outbound.Provider{}, false
	}
	provider.Account = name
	return provider, true
}

// credentialNamed is one of the credentials the app asks for, for the account
// of it named.
func (manifest Manifest) credentialNamed(named string) (credentialPart, bool) {
	key, name, ok := outbound.AccountNamed(named)
	credential, declared := manifest.credential(key)
	if !ok || !declared || name != "" && credential.Owner == ownerApp {
		return credentialPart{}, false
	}
	credential.account = name
	return credential, true
}

// named is what the app calls the account a credential is for.
func (credential credentialPart) named() string {
	return outbound.NameAccount(credential.Key, credential.account)
}

// anotherAccount refuses one account more than a person may name of a login.
func (service *Service) anotherAccount(ctx context.Context, app *installed, provider outbound.Provider, userID string) *account.AppRefusal {
	return service.oneMore(ctx, `FROM oauth_tokens WHERE app_id = ? AND holder = ? AND `+accountsOfLogin+` = ? AND provider <> ?`,
		app.manifest.ID, userID, provider.Key, provider.Named())
}

// anotherCredential refuses one account more than a person may name of a credential.
func (service *Service) anotherCredential(ctx context.Context, app *installed, credential credentialPart, userID string) *account.AppRefusal {
	if credential.account == "" {
		return nil
	}
	return service.oneMore(ctx, `FROM person_credentials WHERE app_id = ? AND user_id = ? AND `+accountsOfCredential+` = ? AND key <> ?`,
		app.manifest.ID, userID, credential.Key, credential.named())
}

func (service *Service) oneMore(ctx context.Context, others string, of ...any) *account.AppRefusal {
	count := 0
	if err := service.db.QueryRowContext(ctx, `SELECT count(*) `+others, of...).Scan(&count); err != nil {
		return &account.AppRefusal{Status: http.StatusInternalServerError, Body: refusalBody("failed", "The accounts couldn't be read.")}
	}
	if count >= accountsEach {
		return &account.AppRefusal{Status: http.StatusConflict, Body: refusalBody("too_many_accounts", "You have as many accounts here as an app may have of one person: disconnect one first.")}
	}
	return nil
}

// accountsConnected are a person's accounts of one of the app's logins: the
// one it calls by the login's key alone, connected or not, then those it named,
// as they were first connected.
func (service *Service) accountsConnected(ctx context.Context, app *installed, provider outbound.Provider, userID string) []oauthAccount {
	provider.Account = ""
	views := []oauthAccount{service.oauthAccountOf(ctx, app, provider, userID)}
	if !provider.ForApp() {
		for _, named := range service.namesKept(ctx, `SELECT provider FROM oauth_tokens WHERE app_id = ? AND holder = ? AND `+accountsOfLogin+` = ? AND provider <> ? ORDER BY rowid`,
			app.manifest.ID, userID, provider.Key, provider.Key) {
			if each, ok := app.manifest.providerNamed(named); ok {
				views = append(views, service.oauthAccountOf(ctx, app, each, userID))
			}
		}
	}
	first := map[string]string{}
	for at, view := range views {
		if view.subject == "" {
			continue
		}
		if before, known := first[view.subject]; known {
			views[at].Same = before
		} else {
			first[view.subject] = view.Key
		}
	}
	return views
}

// credentialsOf are the credentials the app asks a person for, as Leafen's
// window draws each, given or not, and after each those of it the app named, as
// they were first given.
func (service *Service) credentialsOf(ctx context.Context, app *installed, userID, language string) []personCredential {
	names := service.namesKept(ctx, `SELECT key FROM person_credentials WHERE app_id = ? AND user_id = ? ORDER BY rowid`, app.manifest.ID, userID)
	list := []personCredential{}
	for _, credential := range app.manifest.given() {
		view := credential.view(language)
		if slices.Contains(names, credential.Key) {
			view.Given, view.Account = true, service.givenAs(ctx, app, credential, userID)
		}
		list = append(list, view)
		for _, named := range names {
			if each, ok := app.manifest.credentialNamed(named); ok && each.Key == credential.Key && each.account != "" {
				view := each.view(language)
				view.Given, view.Account = true, service.givenAs(ctx, app, each, userID)
				list = append(list, view)
			}
		}
	}
	return list
}

// givenAs is whose account a credential is, as its person typed it in the first
// of its fields that isn't secret, for them to tell it from another of theirs.
func (service *Service) givenAs(ctx context.Context, app *installed, credential credentialPart, userID string) string {
	at := slices.IndexFunc(credential.Fields, func(each credentialField) bool { return !each.Secret })
	values, err := service.credentialKept(ctx, app.manifest.ID, userID, credential.named())
	if at < 0 || err != nil {
		return ""
	}
	return values[credential.Fields[at].Key]
}

// namesKept reads one column of names, none where they can't be read.
func (service *Service) namesKept(ctx context.Context, query string, of ...any) []string {
	names := []string{}
	rows, err := service.db.QueryContext(ctx, query, of...)
	if err != nil {
		return names
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			names = append(names, name)
		}
	}
	return names
}
