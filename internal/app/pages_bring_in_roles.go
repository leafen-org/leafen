package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

// What someone shared names nobody: where a person was, their role stands
// (bringin.RoleMark), and who brings it in says who has it here. A role nobody
// was given is left empty — a mention keeps its words, a cell its other people.
//
// An account of this server a file names by its ID, which no Leafen writes in
// one, would be told and shown what they never asked for: it is taken for
// nobody, wherever in a line it stands. The accounts are written into the
// import's own map as it is made; one that comes to be later has an ID nobody
// could have known.

const broughtPeopleTables = `
	CREATE TABLE IF NOT EXISTS brought_accounts (id TEXT PRIMARY KEY) WITHOUT ROWID;
	CREATE TABLE IF NOT EXISTS brought_roles (role TEXT PRIMARY KEY, account TEXT NOT NULL) WITHOUT ROWID;
`

// broughtNamed finds what could name someone within a text: a role, or an
// account's fifteen letters, or someone a workspace keeps by name, whom this one
// may have paired with an account.
var broughtNamed = regexp.MustCompile(`role:[A-Za-z0-9_-]{1,64}|(?:leafen|notion)-user:[A-Za-z0-9_-]+|\b[a-z0-9]{15}\b`)

// settleBroughtPeople writes who the roles are here, of those in the
// workspace's organization, and which accounts no line may name.
func settleBroughtPeople(app core.App, db *sql.DB, workspaceID string, payload workspaceImportJobPayload) error {
	if payload.Gate != broughtGateShared {
		return nil
	}
	accounts := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{users}}`).Column(&accounts); err != nil {
		return err
	}
	encoded, err := json.Marshal(accounts)
	if err != nil {
		return err
	}
	if _, err := db.Exec(broughtPeopleTables); err != nil {
		return workspaceImportStorageErrorAt(err, "archive-gate-people")
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO brought_accounts (id) SELECT value FROM json_each(?)`, string(encoded)); err != nil {
		return workspaceImportStorageErrorAt(err, "archive-gate-people")
	}
	for role, account := range payload.Roles {
		var member int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_organization_memberships}} AS [[member]]
			JOIN {{leafen_workspaces}} AS [[workspace]] ON [[workspace]].[[organization]] = [[member]].[[organization]]
			WHERE [[workspace]].[[id]] = {:workspace} AND [[member]].[[user]] = {:account} AND [[member]].[[status]] = 'active'`).
			Bind(dbx.Params{"workspace": workspaceID, "account": account}).Row(&member); err != nil {
			return err
		}
		if member == 0 {
			continue
		}
		if _, err := db.Exec(`INSERT OR REPLACE INTO brought_roles (role, account) VALUES (?, ?)`, bringin.AsRole(role), account); err != nil {
			return workspaceImportStorageErrorAt(err, "archive-gate-people")
		}
	}
	return nil
}

// broughtPeople puts who a line names as they are here.
type broughtPeople struct {
	tx     *sql.Tx
	failed error
}

// here is who a name is here, "" for nobody, and whether it named someone.
func (people *broughtPeople) here(name string) (string, bool) {
	if bringin.RoleOf(name) != "" {
		account := ""
		if err := people.tx.QueryRow(`SELECT account FROM brought_roles WHERE role = ?`, name).Scan(&account); err != nil && !errors.Is(err, sql.ErrNoRows) {
			people.failed = workspaceImportStorageErrorAt(err, "archive-gate-people")
		}
		return account, true
	}
	if strings.Contains(name, ":") {
		return "", true
	}
	var known bool
	if err := people.tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM brought_accounts WHERE id = ?)`, name).Scan(&known); err != nil {
		people.failed = workspaceImportStorageErrorAt(err, "archive-gate-people")
	}
	return "", known
}

// name puts who a text names as they are here, and says whether it was a name
// and nothing else, of nobody here.
func (people *broughtPeople) name(text string) (string, bool) {
	nobody := false
	named := broughtNamed.ReplaceAllStringFunc(text, func(name string) string {
		account, someone := people.here(name)
		if !someone {
			return name
		}
		nobody = nobody || account == "" && name == text
		return account
	})
	return named, nobody
}

// walk is a value with everyone it names as they are here.
func (people *broughtPeople) walk(value any) any {
	switch typed := value.(type) {
	case string:
		named, _ := people.name(typed)
		return named
	case []any:
		kept := typed[:0]
		for _, one := range typed {
			if name, isName := one.(string); isName {
				if named, nobody := people.name(name); !nobody {
					kept = append(kept, named)
				}
				continue
			}
			kept = append(kept, people.walk(one))
		}
		return kept
	case map[string]any:
		delete(typed, "leafenUser")
		delete(typed, "notionUser")
		for key, one := range typed {
			name, isName := one.(string)
			if !isName {
				typed[key] = people.walk(one)
				continue
			}
			named, nobody := people.name(name)
			typed[key] = named
			if nobody && key == "userId" {
				// A mention of nobody is its words.
				delete(typed, key)
				delete(typed, "mention")
			}
		}
		for key, one := range typed {
			if named, _ := people.name(key); named != key {
				delete(typed, key)
				if named != "" {
					typed[named] = one
				}
			}
		}
	}
	return value
}
