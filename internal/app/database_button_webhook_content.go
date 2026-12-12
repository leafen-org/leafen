package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// fillDatabaseButtonWebhookContent is migration 939's content: a database
// button's webhook sends the properties its "콘텐츠" checks name, where it
// sent all of its row's before, and one saved with none checked sends none.
// So each such webhook saved before,
// its propertyIds empty, is given what it sent: every property of its data
// source but its buttons, as "기존 속성 모두 선택" checks them.
func fillDatabaseButtonWebhookContent(app core.App) error {
	buttons := []struct {
		ID           string `db:"id"`
		Owner        string `db:"owner"`
		DataSourceID string `db:"data_source_id"`
		Config       string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[data_source_id]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[type]] = {:button} AND json_valid([[config]]) AND instr([[config]], {:webhook}) > 0
		ORDER BY [[id]]
	`).Bind(dbx.Params{"button": graphValueTypeButton, "webhook": `"` + interactiveAutomationActionSendWebhook + `"`}).All(&buttons); err != nil {
		return err
	}
	sendable := map[string][]any{}
	now := time.Now().UTC().UnixMilli()
	filled := 0
	for _, button := range buttons {
		key := button.Owner + "\x00" + button.DataSourceID
		if _, read := sendable[key]; !read {
			ids := []string{}
			if err := app.DB().NewQuery(`
				SELECT [[id]] FROM {{leafen_database_properties}}
				WHERE [[owner]] = {:owner} AND [[data_source_id]] = {:source} AND [[type]] != {:button}
				ORDER BY [[position]], [[id]]
			`).Bind(dbx.Params{"owner": button.Owner, "source": button.DataSourceID, "button": graphValueTypeButton}).Column(&ids); err != nil {
				return err
			}
			list := make([]any, 0, len(ids))
			for _, id := range ids {
				list = append(list, id)
			}
			sendable[key] = list
		}
		config, err := databaseButtonWebhookContentFilled(button.Config, sendable[key])
		if err != nil {
			return fmt.Errorf("property %s: %w", button.ID, err)
		}
		if config == "" {
			continue
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_database_properties}} SET [[config]] = {:config}, [[updated]] = {:updated} WHERE [[id]] = {:id}
		`).Bind(dbx.Params{"config": config, "updated": now, "id": button.ID}).Execute(); err != nil {
			return err
		}
		filled++
	}
	if filled > 0 {
		app.Logger().Info("database buttons' webhooks given the properties they sent", "properties", filled)
	}
	return nil
}

// databaseButtonWebhookContentFilled is a button property's config with each
// webhook of its document that names no property given those listed, or ""
// when it has none such. Numbers and other values keep their text.
func databaseButtonWebhookContentFilled(raw string, properties []any) (string, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var config map[string]any
	if decoder.Decode(&config) != nil || config == nil {
		return "", nil
	}
	document, _ := config["button"].(map[string]any)
	actions, _ := document["actions"].([]any)
	changed := false
	for _, entry := range actions {
		action, _ := entry.(map[string]any)
		if action == nil || action["type"] != interactiveAutomationActionSendWebhook {
			continue
		}
		if chosen, _ := action["propertyIds"].([]any); len(chosen) > 0 {
			continue
		}
		action["propertyIds"] = append([]any{}, properties...)
		changed = true
	}
	if !changed {
		return "", nil
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(config); err != nil {
		return "", err
	}
	return strings.TrimSuffix(encoded.String(), "\n"), nil
}

// validateDatabaseButtonWebhookContent is the check of migration 939: the
// table it reads and writes is there.
func validateDatabaseButtonWebhookContent(app core.App) error {
	if !app.HasTable("leafen_database_properties") {
		return fmt.Errorf("database button webhooks: the table leafen_database_properties is missing")
	}
	return nil
}
