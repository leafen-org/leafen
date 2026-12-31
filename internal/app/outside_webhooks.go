package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's webhooks tell an address elsewhere what changed by IDs, and of a
// database's properties by their names too (event_webhook_database_changes.go):
// a name an agent gives one goes there, whoever reads the database here. So one
// that read what came from outside has its person asked first where an address
// hears of it.

// webhooksNaming are the addresses that are told the names a change of an
// agent's gives properties of a page's databases. A database the change itself
// makes is told of as made, by none of its names.
func webhooksNaming(app core.App, workspaceID, pageID string, operations []graphOperation) ([]outsideGoing, error) {
	named, sources := map[string]string{}, map[string]string{}
	for _, operation := range operations {
		if operation.Property != nil && operation.Property.Name != "" {
			named[operation.Property.ID] = operation.Property.Name
			sources[operation.Property.ID] = operation.Property.DataSourceID
		}
	}
	if len(named) == 0 {
		return nil, nil
	}
	asked := []any{}
	for _, id := range sources {
		asked = append(asked, id)
	}
	stand := []string{}
	if err := app.DB().Select("id").From("leafen_data_sources").Where(dbx.In("id", asked...)).Column(&stand); err != nil {
		return nil, err
	}
	for id, source := range sources {
		if source != "" && !slices.Contains(stand, source) {
			delete(named, id)
		}
	}
	return webhooksTold(app, workspaceID, pageID, named)
}

// webhooksTold are the addresses that are told these names, each by its
// property's ID, once a page's databases have them. A connection's own webhook is
// told what the connection reaches, which is asked about as its reader is.
func webhooksTold(app core.App, workspaceID, pageID string, named map[string]string) ([]outsideGoing, error) {
	if len(named) == 0 {
		return nil, nil
	}
	hooks := []storedEventWebhookSubscription{}
	if err := app.DB().NewQuery(`SELECT ` + eventWebhookSubscriptionColumns + ` FROM {{leafen_webhook_subscriptions}}
		WHERE [[workspace_id]] = {:workspace} AND [[active]] = 1 AND [[verify_state]] = '' AND [[kind]] != {:connections} ORDER BY [[url]]`).
		Bind(dbx.Params{"workspace": workspaceID, "connections": notionWebhookKind}).All(&hooks); err != nil {
		return nil, err
	}
	hooks = slices.DeleteFunc(hooks, func(hook storedEventWebhookSubscription) bool {
		kinds := []string{}
		// dropped error: what isn't a list of kinds tells of nothing.
		_ = json.Unmarshal([]byte(hook.EventTypesJSON), &kinds)
		return !slices.Contains(kinds, eventWebhookSchemaUpdated) && !slices.Contains(kinds, eventWebhookDatabaseSchemaUpdated) ||
			!eventWebhookSubscriptionMaySee(app, hook, pageID)
	})
	if len(hooks) == 0 {
		return nil, nil
	}
	// One that keeps its name tells the address nothing of the agent's.
	stand := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	ids := make([]any, 0, len(named))
	for id := range named {
		ids = append(ids, id)
	}
	if err := app.DB().Select("id", "name").From("leafen_database_properties").Where(dbx.In("id", ids...)).All(&stand); err != nil {
		return nil, err
	}
	for _, property := range stand {
		if named[property.ID] == property.Name {
			delete(named, property.ID)
		}
	}
	goings, told := []outsideGoing{}, ""
	for _, hook := range hooks {
		if len(named) > 0 && hook.URL != told {
			goings, told = append(goings, goesToWebhook(hook.URL)), hook.URL
		}
	}
	return goings, nil
}
