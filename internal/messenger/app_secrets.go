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
	switch kind := arg(call, "kind"); kind {
	case "bot":
		installation, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
		if err != nil || installation.BotUser == 0 {
			return nil, errors.Join(found(err, "app_not_installed"), slackapi.Refuse("app_not_installed"))
		}
		token := newSecret("xoxb-"+tokenPart(me.workspace.ID)+"-", 24)
		return slackapi.Answer(appSecretRenewed{BotToken: token}), me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.RevokeTokens(installation.ID, "bot", 0, w.now()); err != nil {
				return err
			}
			if err := w.auditApp(writer, me, app, "app_secret_renewed", map[string]any{"kind": "bot_token"}); err != nil {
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
		renewed := appSecretRenewed{ClientSecret: given["client_secret"], SigningSecret: given["signing_secret"]}
		if err := w.saveApp(ctx, me, app, manifest); err != nil {
			return nil, err
		}
		return slackapi.Answer(renewed), me.data.Write(ctx, func(writer *store.Writer) error {
			return w.auditApp(writer, me, app, "app_secret_renewed", map[string]any{"kind": kind})
		})
	}
	return nil, slackapi.Refuse("invalid_arguments")
}
