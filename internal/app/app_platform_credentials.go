package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// Credentials people give an app: an app
// declares what it needs — a mail account's user name and password — and a
// person types it into a window Leafen draws outside the app's frame. Leafen
// seals it like an outside sign-in's token. The app never sees it: its
// worker writes {{credential:KEY.FIELD}} to a socket or a relay header whose
// entry names the credential, and Leafen fills it in a run made for that
// person; the fields marked secret are masked in what comes back (a user
// name, often in the mail itself, isn't). |quoted and |base64 after the field
// give it as a protocol needs it (an IMAP quoted string, SMTP's base64), and
// two fields joined, KEY.USER:PASSWORD|base64, give HTTP Basic's. It
// is off until the administrator turns it on for the app; people remove
// theirs when they like and the administrator takes them all back; putting,
// using, removing and taking back are in the app's audit.

const (
	appCredentialFieldsMax  = 4
	appCredentialValueBytes = 1024
	appCredentialUseEvery   = int64(time.Minute / time.Millisecond)
)

var (
	// errAppCredentialRefused is the shared boundary's, filling and refusing
	// the same way for an app on the app platform.
	errAppCredentialRefused  = outbound.ErrCredentialRefused
	errAppCredentialsOff     = errors.New("the administrator hasn't let people give this app credentials")
	errAppCredentialNotGiven = errors.New("the person hasn't given this credential")
)

type appManifestCredential struct {
	Key    string                       `json:"key"`
	Name   map[string]string            `json:"name"`
	Help   map[string]string            `json:"help,omitempty"`
	Fields []appManifestCredentialField `json:"fields"`
}

type appManifestCredentialField struct {
	Key    string            `json:"key"`
	Name   map[string]string `json:"name"`
	Secret bool              `json:"secret,omitempty"`
}

func appCredentialProblems(manifest appManifest, add func(string, ...any)) {
	declared := map[string]bool{}
	for _, credential := range manifest.Credentials {
		if !appKeyPattern.MatchString(credential.Key) || declared[credential.Key] {
			add("credentials key %q is invalid or repeated", credential.Key)
		}
		declared[credential.Key] = true
		if len(credential.Name) == 0 {
			add("credentials %q needs a name", credential.Key)
		}
		if len(credential.Fields) == 0 || len(credential.Fields) > appCredentialFieldsMax {
			add("credentials %q has 1-%d fields", credential.Key, appCredentialFieldsMax)
		}
		fields := map[string]bool{}
		for _, field := range credential.Fields {
			if !appKeyPattern.MatchString(field.Key) || fields[field.Key] || len(field.Name) == 0 {
				add("credentials %q field %q is invalid, repeated or unnamed", credential.Key, field.Key)
			}
			fields[field.Key] = true
		}
	}
	check := func(where string, names []string) {
		for _, name := range names {
			if !declared[name] {
				add("%s carries credential %q, which credentials doesn't declare", where, name)
			}
		}
	}
	for _, socket := range manifest.Network.Sockets {
		check("network.sockets "+socket.Host, socket.Credentials)
	}
	for _, relay := range manifest.Network.Relay {
		check("network.relay "+relay.URL, relay.Credentials)
	}
}

func appCredentialDeclared(manifest appManifest, key string) (appManifestCredential, bool) {
	for _, credential := range manifest.Credentials {
		if credential.Key == key {
			return credential, true
		}
	}
	return appManifestCredential{}, false
}

// appCredentialValuesRefusal is why what a person typed isn't the
// credential's every field and nothing else, naming the field and never
// what was typed.
func appCredentialValuesRefusal(credential appManifestCredential, values map[string]string) error {
	keys := make([]string, 0, len(credential.Fields))
	for _, field := range credential.Fields {
		keys = append(keys, field.Key)
		value, given := values[field.Key]
		switch {
		case !given || value == "":
			return refuse(errAppInputInvalid, "values.%s is empty", field.Key)
		case len(value) > appCredentialValueBytes:
			return refuse(errAppInputInvalid, "values.%s is at most %d bytes", field.Key, appCredentialValueBytes)
		case !utf8.ValidString(value) || strings.ContainsAny(value, "\r\n\x00"):
			return refuse(errAppInputInvalid, "values.%s is one line of text", field.Key)
		case field.Secret && len(value) < outbound.SecretMin:
			return refuse(errAppInputInvalid, "values.%s is at least %d characters", field.Key, outbound.SecretMin)
		}
	}
	for key := range values {
		if !slices.Contains(keys, key) {
			return refuse(errAppInputInvalid, "values.%s isn't one of the fields %s takes: %s", key, credential.Key, strings.Join(keys, ", "))
		}
	}
	return nil
}

func appCredentialsEnabled(app core.App, installID string) (bool, error) {
	var enabled bool
	err := app.DB().NewQuery(`SELECT [[enabled]] FROM {{leafen_app_credential_policies}} WHERE [[install_id]] = {:install}`).
		Bind(dbx.Params{"install": installID}).Row(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return enabled, err
}

// loadAppPersonCredential opens what a person gave for one credential.
func loadAppPersonCredential(app core.App, installID, userID, key string) (map[string]string, error) {
	var sealed string
	err := app.DB().NewQuery(`SELECT [[sealed]] FROM {{leafen_app_person_credentials}}
		WHERE [[install_id]] = {:install} AND [[user_id]] = {:user} AND [[key]] = {:key}`).
		Bind(dbx.Params{"install": installID, "user": userID, "key": key}).Row(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errAppCredentialNotGiven
	}
	if err != nil {
		return nil, err
	}
	opened, err := decryptAdministratorSetting(app, sealed)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	return values, json.Unmarshal([]byte(opened), &values)
}

// newAppCredentialFiller fills a run's credential placeholders for the
// person it runs for, by the shared boundary (outbound.Credentials), which
// remembers what it filled to mask it in what comes back; a run for no one
// carries none.
func newAppCredentialFiller(app core.App, install storedAppInstall, manifest appManifest, personID string) *outbound.Credentials {
	if personID == "" {
		return &outbound.Credentials{}
	}
	return &outbound.Credentials{
		Open: func(key string) (map[string]string, error) {
			return openAppCredential(app, install, manifest, personID, key)
		},
		Secret: func(key, field string) bool { return appCredentialSecretField(manifest, key, field) },
	}
}

// openAppCredential is what the person gave for a credential the app
// declares, once the administrator let people give it; the use is noted.
func openAppCredential(app core.App, install storedAppInstall, manifest appManifest, personID, key string) (map[string]string, error) {
	if _, declared := appCredentialDeclared(manifest, key); !declared {
		return nil, fmt.Errorf("%w: the app doesn't declare the %s credential", errAppCredentialRefused, key)
	}
	enabled, err := appCredentialsEnabled(app, install.ID)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, errAppCredentialsOff
	}
	values, err := loadAppPersonCredential(app, install.ID, personID, key)
	if err != nil {
		return nil, err
	}
	if err := noteAppCredentialUse(app, install, personID, key); err != nil {
		return nil, err
	}
	return values, nil
}

// noteAppCredentialUse keeps when the credential was last used, in the
// app's audit at most once a minute; a use the audit can't keep isn't made.
func noteAppCredentialUse(app core.App, install storedAppInstall, personID, key string) error {
	now := time.Now().UnixMilli()
	return app.RunInTransaction(func(tx core.App) error {
		result, err := tx.DB().NewQuery(`UPDATE {{leafen_app_person_credentials}} SET [[used_at]] = {:now}
			WHERE [[install_id]] = {:install} AND [[user_id]] = {:user} AND [[key]] = {:key} AND [[used_at]] < {:since}`).
			Bind(dbx.Params{"now": now, "install": install.ID, "user": personID, "key": key, "since": now - appCredentialUseEvery}).Execute()
		if err != nil {
			return err
		}
		if changed, _ := result.RowsAffected(); changed == 0 {
			return nil
		}
		return recordAppAudit(tx, install, "credential-use", personID, map[string]any{"key": key})
	})
}

func appCredentialSecretField(manifest appManifest, key, field string) bool {
	credential, _ := appCredentialDeclared(manifest, key)
	for _, declared := range credential.Fields {
		if declared.Key == field {
			return declared.Secret
		}
	}
	return false
}
