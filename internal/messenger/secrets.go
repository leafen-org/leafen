package messenger

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The messenger's secrets are kept sealed with the server's settings key
// (store/sealed.go): what uses one opens it there and then. One the key
// doesn't open — the key is missing or damaged, or the file came here from a
// server with another — is left as it is, and whoever needed it is told so.

// UseSecrets hands the messenger the server's key its secrets are sealed and
// opened with, before its file is opened.
func (service *Service) UseSecrets(keys store.Keys) {
	service.mu.Lock()
	service.keys = keys
	service.mu.Unlock()
}

// unreadable is what is said of a secret the server's key doesn't open: to a
// screen or an app as a refusal, of something untold as why.
const unreadable = "secret_unreadable"

// saysWhy has a method tell that a secret it needed couldn't be opened or
// kept, the reason in the server's log.
func saysWhy(run func(context.Context, *slackapi.Call) (slackapi.Result, error)) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		result, err := run(ctx, call)
		if errors.Is(err, store.ErrSealed) {
			guard.Failed("api "+call.Method, err)
			return nil, slackapi.Refuse(unreadable)
		}
		return result, err
	}
}

// opened is a secret itself.
func (w *web) opened(secret store.Secret) (string, error) {
	data := w.service.Data()
	if data == nil {
		return "", errNotOpen
	}
	return data.Unseal(secret)
}

// isSecret says whether what another server sent is an invitation's secret.
func isSecret(data *store.Store, secret store.Secret, given string) bool {
	is, err := data.Matches(secret, given)
	guard.Failed("an invitation's secret", err)
	return is
}

// credentials are an app's, for who looks after it: one that couldn't be
// opened is named in unread, to be made anew.
func (w *web) credentials(app store.App) appCredentialsWire {
	given := appCredentialsWire{ClientID: app.ClientID}
	for name, secret := range map[string]store.Secret{"client_secret": app.ClientSecret, "signing_secret": app.SigningSecret} {
		plain, err := w.opened(secret)
		if err != nil {
			guard.Failed("an app's credentials", err)
			given.Unread = append(given.Unread, name)
		}
		if name == "client_secret" {
			given.ClientSecret = plain
		} else {
			given.SigningSecret = plain
		}
	}
	return given
}

// newCredentials gives a new app its IDs and secrets, and answers them for
// who made it.
func newCredentials(data *store.Store, app *store.App) (appCredentialsWire, error) {
	id, err := ids.Named("A", 10)
	if err != nil {
		return appCredentialsWire{}, err
	}
	client, signing := newSecret("", 16), newSecret("", 16)
	app.ID, app.ClientID = id, newSecret("", 6)+"."+newSecret("", 7)
	return appCredentialsWire{ClientID: app.ClientID, ClientSecret: client, SigningSecret: signing, VerificationToken: app.ClientID},
		data.SealApp(app, client, signing)
}

// newHook gives a workflow a new web request address, as its manager asks
// (workflows.update's new_webhook, the builder's "Regenerate URL"): the one
// it had starts it no more. One whose secret no key opens — let go of as the
// server started over without its settings key — is given one so.
func (w *web) newHook(ctx context.Context, me caller, workflow store.Workflow) (slackapi.Result, error) {
	secret, err := hookSecret(me.data)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.NewHookSecret(workflow.ID, secret) }); err != nil {
		return nil, err
	}
	workflow.Secret = secret
	return slackapi.Answer(workflowHookAnswer{Webhook: w.hookPath(workflow)}), nil
}

// hookPath is the path a workflow's web request is sent to, "" where its
// secret can't be opened.
func (w *web) hookPath(workflow store.Workflow) string {
	secret, err := w.opened(workflow.Secret)
	if err != nil {
		guard.Failed("a workflow's web address", err)
		return ""
	}
	return Prefix + "triggers/" + workflow.Link + "/" + secret
}

// openToken reads what a service gave someone.
func openToken(data *store.Store, one store.ExternalAuth, into *outsideToken) error {
	plain, err := data.Unseal(one.Secret)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(plain), into)
}

// sealToken is what a service gave someone, to be kept.
func sealToken(data *store.Store, token outsideToken) (store.Secret, error) {
	raw, err := json.Marshal(token)
	if err != nil {
		return store.Secret{}, err
	}
	return data.Seal(string(raw))
}

// hookSecret is a new workflow's, which its web request's address carries.
func hookSecret(data *store.Store) (store.Secret, error) {
	secret, err := ids.Named("", 32)
	if err != nil {
		return store.Secret{}, err
	}
	return data.Seal(secret)
}
