package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// putLocales names each person's language on their object where the call asks
// for it (include_locale), as Slack's users.info and users.list do: the
// language they read Leafen in, or, for a bot and anyone the server knows
// none of, the workspace's. Everyone's is asked of the server at once.
func (w *web) putLocales(ctx context.Context, me caller, call *slackapi.Call, people []store.Person, objects []map[string]any) error {
	if !flag(call, "include_locale") {
		return nil
	}
	accounts := make([]string, 0, len(people))
	for _, person := range people {
		if person.AccountID != "" {
			accounts = append(accounts, person.AccountID)
		}
	}
	languages := map[string]string{}
	if w.checks.Languages != nil && len(accounts) > 0 {
		read, err := w.checks.Languages(ctx, accounts)
		if err != nil {
			return err
		}
		languages = read
	}
	otherwise := slackLocale(w.service.workspaceLocale(ctx, me.data, me.workspace))
	for at, person := range people {
		objects[at]["locale"] = otherwise
		if said := languages[person.AccountID]; said != "" {
			objects[at]["locale"] = slackLocale(said)
		}
	}
	return nil
}
