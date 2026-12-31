package app

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// The documents' part of starting the server anew without a settings key
// lost for good (settings_key_lost.go): each column the key's seals are kept
// in (administratorCipherStorage) lets go of a secret the key at hand doesn't
// open in its own way. A setting an administrator types in is cleared, as
// its Clear does, so its screen asks for it again; what someone gives or
// makes again keeps its row holding datafiles.Forgotten, which no key opens,
// so whatever needs it says it can't be opened and offers to make it anew, as
// it does for a secret sealed with another server's key — never an empty
// one, which an authenticator or a signature would take for a secret; a
// login under way goes.

type keyLetGoWay int

const (
	keyLetGoMark keyLetGoWay = iota
	keyLetGoClear
	keyLetGoDrop
)

// keyLetGo is one column's way: of names what a row belongs to (over the
// row as t), what and again say what is lost and what brings it back; with
// no what nothing is said of it.
type keyLetGo struct {
	way             keyLetGoWay
	of, what, again string
}

const (
	keyLetGoOfWorkspace = `ifnull((SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]] = t.[[workspace_id]]), t.[[workspace_id]])`
	keyLetGoOfApp       = `ifnull((SELECT [[slug]] FROM {{leafen_app_installs}} WHERE [[id]] = t.[[install_id]]), t.[[install_id]])`
)

// keyLetGoOfPerson names whose it is, its format's one percent sign of its own written twice.
var keyLetGoOfPerson = `ifnull((SELECT coalesce(nullif(` + strings.ReplaceAll(accountNameOrEmailSQL("users"), "%", "%%") + `, ''), [[id]]) FROM {{users}} WHERE [[id]] = t.%s), t.%s)`

var keyLetGoes = map[administratorCipherColumn]keyLetGo{
	{"leafen_server_settings", "smtp_password_cipher"}: {keyLetGoClear, `''`, "the mail server's password",
		"enter it again under Server admin › Email delivery"},
	{"leafen_server_settings", "google_secret_cipher"}: {keyLetGoClear, `''`, "Google login's client secret",
		"enter it again under Server admin › Sign-up and login"},
	{"leafen_server_settings", "place_search_config_cipher"}: {keyLetGoClear, `''`, "place search's keys",
		"enter them again in Server admin, under Place search"},
	// A mail's link still works by its hash; one sent again is made anew.
	{"leafen_auth_messages", "token_cipher"}: {keyLetGoClear, `''`, "", ""},
	{"leafen_auth_mfa_factors", "secret_cipher"}: {keyLetGoMark, fmt.Sprintf(keyLetGoOfPerson, "[[owner_id]]", "[[owner_id]]"),
		"a person's 2-step verification app",
		"they log in with one of their recovery codes and set it up again, or an administrator turns it off for them"},
	{"leafen_auth_provider_states", "verifier_cipher"}: {keyLetGoDrop, `''`, "", ""},
	{"leafen_saml_providers", "certificate_cipher"}: {keyLetGoMark, `t.[[issuer]]`, "a SAML single sign-on's certificate",
		"set it again where the organization's single sign-on is set up"},
	{oidcProvidersTable, "secret_cipher"}: {keyLetGoMark, `t.[[name]]`, "an OpenID Connect login's client secret",
		"enter it again where the login is set up"},
	{"leafen_public_share_links", "token_cipher"}: {keyLetGoMark, keyLetGoOfWorkspace, "a page shared to the web: its address, as Share shows it",
		"the address people have still opens it; Share shows it no more"},
	// What came in stays; a file that is still to come is said to be gone, and its link pasted again.
	{bringInsTable, "link_cipher"}: {keyLetGoClear, `''`, "", ""},
	{"leafen_webhook_subscriptions", "secret_cipher"}: {keyLetGoMark, `t.[[url]]`, "a webhook's signing secret",
		"make it a new secret and give that to what receives it"},
	{"leafen_scheduled_backups", "s3_secret_cipher"}: {keyLetGoClear, `''`, "the S3 secret key backups are sent with",
		"enter it again under Server admin › Backups"},
	{"leafen_scheduled_backups", "webdav_password_cipher"}: {keyLetGoClear, `''`, "the WebDAV password backups are sent with",
		"enter it again under Server admin › Backups"},
	{"leafen_scheduled_backups", "password_cipher"}: {keyLetGoMark, `''`, "backup protection's key, kept for new backups",
		"set backup protection up again under Server admin › Backups; backups made before still open with their code or password"},
	{"leafen_scheduled_backups", "backup_master_cipher"}: {keyLetGoMark, `''`, "backup protection's key, kept for new backups",
		"set backup protection up again under Server admin › Backups; backups made before still open with their code or password"},
	{"leafen_account_email_challenges", "code_cipher"}: {keyLetGoDrop, `''`, "", ""},
	{"leafen_app_secrets", "sealed"}: {keyLetGoMark, keyLetGoOfApp + ` || ' · ' || t.[[name]]`, "an app's secret",
		"enter it again in the app's secrets"},
	{"leafen_app_oauth_states", "verifier"}: {keyLetGoDrop, `''`, "", ""},
	{"leafen_app_oauth_tokens", "access"}: {keyLetGoMark, keyLetGoOfApp + ` || ' · ' || t.[[provider]]`,
		"a login to an external service through an app", "its person logs in again"},
	{"leafen_app_oauth_tokens", "refresh"}: {keyLetGoMark, keyLetGoOfApp + ` || ' · ' || t.[[provider]]`,
		"a login to an external service through an app", "its person logs in again"},
	{"leafen_app_hook_secrets", "sealed"}: {keyLetGoMark, keyLetGoOfApp + ` || ' · ' || t.[[hook]]`, "an app's incoming webhook secret",
		"make a new secret on the app's page and give it to the sender"},
	{"leafen_app_hook_org_secrets", "sealed"}: {keyLetGoMark, keyLetGoOfApp + ` || ' · ' || t.[[hook]]`, "an app's incoming webhook secret",
		"make a new secret on the app's page and give it to the sender"},
	{"leafen_app_person_credentials", "sealed"}: {keyLetGoMark, keyLetGoOfApp, "a person's credential for an app",
		"they enter it again in the app"},
	{mcpServicesTable, "client_secret"}: {keyLetGoMark, `t.[[name]] || ' (' || t.[[url]] || ')'`, "an external service connected for agents",
		"connect it again in Leafen's settings"},
	{mcpServicesTable, "access"}: {keyLetGoMark, `t.[[name]] || ' (' || t.[[url]] || ')'`, "an external service connected for agents",
		"connect it again in Leafen's settings"},
	{mcpServicesTable, "refresh"}: {keyLetGoMark, `t.[[name]] || ' (' || t.[[url]] || ')'`, "an external service connected for agents",
		"connect it again in Leafen's settings"},
	{mcpServicesTable, "verifier"}: {keyLetGoClear, `''`, "", ""},
	{mcpServicesTable, "headers"}: {keyLetGoMark, `t.[[name]] || ' (' || t.[[url]] || ')'`, "an external service connected for agents",
		"connect it again in Leafen's settings"},
	{"leafen_server_tunnel", "token_cipher"}: {keyLetGoMark, `''`, "the tunnel's token this server is reached through",
		"set the address up again under Server admin › Access from outside"},
	{"leafen_network_proxy_settings", "password_cipher"}: {keyLetGoClear, `''`, "the network proxy's password",
		"enter it again under Server admin › Access from outside › Network proxy"},
	// A key made before keys were kept reads so: it still works, and shows
	// again once it is refreshed.
	{mcpConnectionsTable, mcpTokenSealedColumn}: {keyLetGoClear, `''`, "", ""},
	{"leafen_workspace_name_invitations", "token_cipher"}: {keyLetGoMark, keyLetGoOfWorkspace, "an invitation's link, waiting",
		"the link people have still works; invite them again for one to copy"},
	{"leafen_signup_invitations", "token_cipher"}: {keyLetGoMark, `t.[[email]]`, "an invitation's link, waiting",
		"the link people have still works; invite them again for one to copy"},
	{serviceInvitationsTable, "token_cipher"}: {keyLetGoMark, `t.[[email]]`, "an invitation's link, waiting",
		"the link people have still works; invite them again for one to copy"},
	{"leafen_workspace_invite_links", "token_cipher"}: {keyLetGoMark, keyLetGoOfWorkspace, "a workspace's invite link",
		"the link people have still works; turn it off and on for one to copy"},
	{"leafen_teamspace_invite_links", "token_cipher"}: {keyLetGoMark, keyLetGoOfWorkspace, "a teamspace's invite link",
		"the link people have still works; turn it off and on for one to copy"},
	{takeLinksTable, "token_sealed"}: {keyLetGoMark, `t.[[title]]`, "a link other Leafens take something shared by",
		"the link people have still works; turn it off and on for one to copy"},
}

// documentsUnopened names data.db's secrets that opens doesn't open, and
// with forget lets go of them, in one write.
func documentsUnopened(app core.App, opens func(string) bool, forget bool) ([]datafiles.Lost, error) {
	lost := []datafiles.Lost{}
	err := app.RunInTransaction(func(tx core.App) error {
		for _, column := range keyLetGoColumns() {
			way, known := keyLetGoes[column]
			if !known {
				return fmt.Errorf("%s.%s keeps secrets encrypted with the settings key and says no way to let them go", column.table, column.column)
			}
			found, err := documentsUnopenedIn(tx, column, way, opens)
			if err != nil {
				return fmt.Errorf("%s: %w", column.table, err)
			}
			for _, row := range found {
				// One nobody need do anything for is let go of unnamed.
				said := datafiles.Lost{}
				if way.what != "" {
					said = datafiles.Lost{What: way.what, Of: row.Of, Again: way.again}
				}
				lost = append(lost, said)
				if forget {
					if err := letGoDocumentSecret(tx, column, way.way, row.Row); err != nil {
						return fmt.Errorf("%s: %w", column.table, err)
					}
				}
			}
		}
		if !forget {
			return errKeyLetGoLooked
		}
		return nil
	})
	if errors.Is(err, errKeyLetGoLooked) {
		err = nil
	}
	return lost, err
}

// errKeyLetGoLooked takes back a look that changed nothing.
var errKeyLetGoLooked = errors.New("only looked")

// keyLetGoColumns are the columns of administratorCipherStorage, each
// purpose's in turn.
func keyLetGoColumns() []administratorCipherColumn {
	columns := []administratorCipherColumn{}
	for _, purpose := range slices.Sorted(maps.Keys(administratorCipherStorage)) {
		columns = append(columns, administratorCipherStorage[purpose]...)
	}
	return columns
}

type documentsUnopenedRow struct {
	Row    int64  `db:"row"`
	Sealed string `db:"sealed"`
	Of     string `db:"of"`
}

func documentsUnopenedIn(app core.App, column administratorCipherColumn, way keyLetGo, opens func(string) bool) ([]documentsUnopenedRow, error) {
	var present int
	if err := app.DB().NewQuery(`SELECT count(*) FROM pragma_table_info({:table}) WHERE [[name]] = {:column}`).
		Bind(dbx.Params{"table": column.table, "column": column.column}).Row(&present); err != nil || present == 0 {
		return nil, err
	}
	rows := []documentsUnopenedRow{}
	if err := app.DB().NewQuery(`SELECT t.[[rowid]] AS [[row]], t.[[` + column.column + `]] AS [[sealed]], ifnull(` + way.of + `, '') AS [[of]]
		FROM {{` + column.table + `}} AS t WHERE t.[[` + column.column + `]] <> '' AND t.[[` + column.column + `]] <> {:forgotten}`).
		Bind(dbx.Params{"forgotten": datafiles.Forgotten}).All(&rows); err != nil {
		return nil, err
	}
	found := rows[:0]
	for _, row := range rows {
		if !strings.HasPrefix(row.Sealed, datafiles.Forgotten) && !opens(row.Sealed) {
			found = append(found, row)
		}
	}
	return found, nil
}

func letGoDocumentSecret(app core.App, column administratorCipherColumn, way keyLetGoWay, row int64) error {
	query := `UPDATE {{` + column.table + `}} SET [[` + column.column + `]] = {:value} WHERE [[rowid]] = {:row}`
	value := datafiles.Forgotten
	switch way {
	case keyLetGoClear:
		value = ""
	case keyLetGoDrop:
		query = `DELETE FROM {{` + column.table + `}} WHERE [[rowid]] = {:row}`
	}
	_, err := app.DB().NewQuery(query).Bind(dbx.Params{"value": value, "row": row}).Execute()
	return err
}
