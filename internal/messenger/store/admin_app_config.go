package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// stepAdminAppConfig keeps how administrators set an app up as a connector
// (Slack's admin.apps.config.*): whether a workflow's builder may lend their
// sign-in, how its links preview, and the domains people may connect it to.
const stepAdminAppConfig = `
CREATE TABLE admin_app_config (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	org TEXT NOT NULL,
	workflow_auth_strategy TEXT NOT NULL DEFAULT '',
	rich_link_preview_type TEXT NOT NULL DEFAULT '',
	domain_urls TEXT NOT NULL DEFAULT '[]',
	domain_emails TEXT NOT NULL DEFAULT '[]',
	PRIMARY KEY (app, org)
) STRICT, WITHOUT ROWID;
`

// AdminAppConfig is an app's connector setup ("" for what is unset).
type AdminAppConfig struct {
	WorkflowAuth, Preview string
	URLs, Emails          []string
}

func (store *Store) AdminAppConfigOf(ctx context.Context, app, org string) (AdminAppConfig, error) {
	config := AdminAppConfig{URLs: []string{}, Emails: []string{}}
	var urls, emails string
	err := store.db.QueryRowContext(ctx, `SELECT workflow_auth_strategy, rich_link_preview_type, domain_urls, domain_emails FROM admin_app_config WHERE app = ? AND org = ?`, app, org).
		Scan(&config.WorkflowAuth, &config.Preview, &urls, &emails)
	if errors.Is(err, sql.ErrNoRows) {
		return config, nil
	}
	if err != nil {
		return config, err
	}
	_ = json.Unmarshal([]byte(urls), &config.URLs)
	_ = json.Unmarshal([]byte(emails), &config.Emails)
	return config, nil
}

func (w *Writer) SetAdminAppConfig(app, org string, config AdminAppConfig) error {
	urls, _ := json.Marshal(config.URLs)
	emails, _ := json.Marshal(config.Emails)
	_, err := w.exec(`INSERT INTO admin_app_config (app, org, workflow_auth_strategy, rich_link_preview_type, domain_urls, domain_emails) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (app, org) DO UPDATE SET workflow_auth_strategy = excluded.workflow_auth_strategy, rich_link_preview_type = excluded.rich_link_preview_type,
			domain_urls = excluded.domain_urls, domain_emails = excluded.domain_emails`,
		app, org, config.WorkflowAuth, config.Preview, string(urls), string(emails))
	return err
}
