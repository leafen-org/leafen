package messenger

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// appsSecretsRenew gives an app another of its secrets — what its bot calls
// with ("bot"), its client secret or signing secret — the one before
// working no more.
func (w *web) appsSecretsRenew(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	result := slackapi.Result{}
	switch kind := arg(call, "kind"); kind {
	case "bot":
		installation, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
		if err != nil || installation.BotUser == 0 {
			return nil, errors.Join(found(err, "app_not_installed"), slackapi.Refuse("app_not_installed"))
		}
		token := newSecret("xoxb-"+tokenPart(me.workspace.ID)+"-", 24)
		result["bot_token"] = token
		return result, me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.RevokeTokens(installation.ID, "bot", 0, w.now()); err != nil {
				return err
			}
			return writer.AddToken(token, store.Token{Kind: "bot", App: app.ID, Installation: installation.ID, Scopes: installation.BotScopes}, w.now())
		})
	case "client_secret", "signing_secret":
		secret := newSecret("", 16)
		given := map[string]string{kind: secret}
		if err := me.data.SealApp(&app, given["client_secret"], given["signing_secret"]); err != nil {
			return nil, err
		}
		result[kind] = secret
		return result, w.saveApp(ctx, me, app, manifest)
	}
	return nil, slackapi.Refuse("invalid_arguments")
}
