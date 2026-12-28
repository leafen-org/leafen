package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page, and a database shared on its own, holds one share a person. They
// can be named two ways — by their account, or by an address — and a share
// kept for each name listed one person twice in the share window, with two
// roles, the lower of them changing nothing: a member shared with by their
// address and then picked by name. So a share given to someone changes the
// one they have, by whichever name it was given, and any other that names
// them goes with it.
//
// Whom an address names stays the server's one rule: proven, or trusted in
// the workspace (pageShareEmailAccount). An address an account only says is
// its own names no one, whoever is given access: an invitation to it waits
// for whoever proves it, who may be someone else, and is kept beside the
// account's own share until a person takes it away, or takes that account off
// (share_person_taken_off.go). The window shows the two as that person's one
// line, with the invitation's link on it (sharesByPerson in topBarShareModel.ts).

// shareHolder is a table of shares, its column naming what is shared, and
// whether a database's rule gives some of them, which are the rule's to take
// back.
type shareHolder struct {
	table, column string
	ruled         bool
}

var (
	pageShareHolder     = shareHolder{table: "leafen_page_permissions", column: "page_id", ruled: true}
	databaseShareHolder = shareHolder{table: "leafen_database_shares", column: "container_id"}
)

// own is the condition that the share bound as alias is no rule's.
func (holder shareHolder) own(alias string) string {
	if !holder.ruled {
		return ""
	}
	return ` AND ` + alias + `.[[rule_id]]=''`
}

// sharedPerson is the account a share with the principal opens to in the
// workspace: "" for a group, for everyone, and for an address that names no
// one there.
func sharedPerson(app core.App, workspaceID, principalType, principalID string) (string, error) {
	switch principalType {
	case publicMutationPrincipalUser:
		return principalID, nil
	case publicMutationPrincipalEmail:
		return pageShareEmailAccount(app, workspaceID, principalID)
	}
	return "", nil
}

// storedSharePrincipal is how a share held names the principal — its type
// and whom it names —, or "" and "" while nothing is shared with them: by
// the name given first (an address in any case), else by another of the same
// person's.
func storedSharePrincipal(app core.App, holder shareHolder, workspaceID, heldID, principalType, principalID string) (string, string, error) {
	person, err := sharedPerson(app, workspaceID, principalType, principalID)
	if err != nil {
		return "", "", err
	}
	named := "[[share]].[[principal_type]]={:type} AND [[share]].[[principal_id]]={:principal}"
	if principalType == publicMutationPrincipalEmail {
		named = "[[share]].[[principal_type]]={:type} AND lower(trim([[share]].[[principal_id]]))={:principal}"
		principalID = normalizePageShareEmail(principalID)
	}
	stored := []struct {
		Type string `db:"principal_type"`
		ID   string `db:"principal_id"`
	}{}
	err = app.DB().NewQuery(`
		SELECT [[share]].[[principal_type]], [[share]].[[principal_id]] FROM {{` + holder.table + `}} [[share]]
		WHERE [[share]].[[` + holder.column + `]]={:held} AND ((` + named + `) OR ({:person}!='' AND (
			([[share]].[[principal_type]]='user' AND [[share]].[[principal_id]]={:person})
			OR ([[share]].[[principal_type]]='email' AND ` + accountShareEmailSQL("[[share]]", "person") + `))))
		ORDER BY (` + named + `) DESC, [[share]].[[created_at]], [[share]].[[id]] LIMIT 1
	`).Bind(dbx.Params{"held": heldID, "type": principalType, "principal": principalID, "person": person}).All(&stored)
	if err != nil || len(stored) == 0 {
		return "", "", err
	}
	return stored[0].Type, stored[0].ID, nil
}

// keepOneShareOf takes away every other share held that names the person the
// one just given, named here, is for: by their account, or by an address
// that names them in the workspace (sharedPerson). One with a group, or with
// an address no one there is known by, is no one's yet, and leaves the rest
// as they are; an invitation waiting at such an address is never among them.
func keepOneShareOf(app core.App, holder shareHolder, workspaceID, heldID, principalType, principalID string) error {
	person, err := sharedPerson(app, workspaceID, principalType, principalID)
	if err != nil || person == "" {
		return err
	}
	_, err = app.DB().NewQuery(`
		DELETE FROM {{` + holder.table + `}} WHERE [[id]] IN (
			SELECT [[share]].[[id]] FROM {{` + holder.table + `}} [[share]]
			WHERE [[share]].[[` + holder.column + `]]={:held}` + holder.own("[[share]]") + `
				AND NOT ([[share]].[[principal_type]]={:type} AND [[share]].[[principal_id]]={:principal})
				AND (([[share]].[[principal_type]]='user' AND [[share]].[[principal_id]]={:person})
					OR ([[share]].[[principal_type]]='email' AND ` + accountShareEmailSQL("[[share]]", "person") + `)))
	`).Bind(dbx.Params{"held": heldID, "type": principalType, "principal": principalID, "person": person}).Execute()
	return err
}
