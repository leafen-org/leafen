package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace that moves to another server keeps what it was named by there:
// a data source's collection:// ID, a comment's and a file upload's ID, which
// agents' instructions, integrations and links in pages name. They are made
// from the workspace an object was in and its own ID
// (notion_object_identity.go), and the workspace has another ID on the new
// server, so each had a new one there and the one written down named nothing.
// Which workspace each was made in goes with the move, as lines of the file
// beside the bundle (workspace_move_access_lines.go); the new server makes
// the same IDs of it, and answers with them as with those of an object moved
// between its own workspaces (notion_object_identity_moved.go). It takes only
// those of what it has in the workspace: what stayed behind has none here. A
// file sent through the public API is there as its sender's upload still, by
// their account on the new server: each file comes in as one whoever moved
// the workspace sent, which no one else's token found by its ID.

// workspaceMoveIdentitiesALine is how many a line holds.
const workspaceMoveIdentitiesALine = 1000

// workspaceMoveIdentity is an object's identity: what it was made of, and when.
type workspaceMoveIdentity struct {
	Kind        string `db:"object_kind" json:"kind"`
	WorkspaceID string `db:"workspace_id" json:"workspaceId"`
	ObjectID    string `db:"internal_id" json:"objectId"`
	Created     int64  `db:"created" json:"created"`
	workspaceMoveUpload
}

// workspaceMoveUpload is how a file was sent through the public API, for the
// identity of one that was: by whom, in what way and parts, and when it was
// begun, ended and first placed.
type workspaceMoveUpload struct {
	Sender      string `db:"actor_id" json:"sender,omitempty"`
	Way         string `db:"kind" json:"way,omitempty"`
	Mode        string `db:"notion_mode" json:"mode,omitempty"`
	Parts       int    `db:"notion_parts_total" json:"parts,omitzero"`
	BegunAt     int64  `db:"created_at" json:"begunAt,omitzero"`
	UpdatedAt   int64  `db:"updated_at" json:"updatedAt,omitzero"`
	CompletedAt int64  `db:"completed_at" json:"completedAt,omitzero"`
	AttachedAt  int64  `db:"notion_attached_at" json:"attachedAt,omitzero"`
}

// workspaceMoveIdentityKinds are the kinds, in the order their lines go.
var workspaceMoveIdentityKinds = []string{
	notionObjectIdentityDataSource, notionObjectIdentityDatabase, notionObjectIdentityView, notionObjectIdentityRowPage,
	notionObjectIdentityRowBlock, notionObjectIdentityBlock, notionObjectIdentityComment, notionObjectIdentityFileUpload,
}

// writeWorkspaceMoveIdentities reads, on the old server, those of what is in
// the workspace now, wherever they were made: an object moved into it from
// another workspace, or with it from another server, keeps the one it had. A
// data source no one has read by its ID yet goes too, as both servers are
// asked by it from here on.
func writeWorkspaceMoveIdentities(app core.App, workspaceID string, write func(workspaceMoveAccessLine) error) error {
	line := []workspaceMoveIdentity{}
	flush := func() error {
		if len(line) == 0 {
			return nil
		}
		err := write(workspaceMoveAccessLine{Identities: line})
		line = []workspaceMoveIdentity{}
		return err
	}
	for _, kind := range workspaceMoveIdentityKinds {
		columns, joined := "", ""
		if kind == notionObjectIdentityFileUpload {
			columns = `, COALESCE([[upload]].[[actor_id]], '') AS [[actor_id]], COALESCE([[upload]].[[kind]], '') AS [[kind]],
				COALESCE([[upload]].[[notion_mode]], '') AS [[notion_mode]], COALESCE([[upload]].[[notion_parts_total]], 0) AS [[notion_parts_total]],
				COALESCE([[upload]].[[created_at]], 0) AS [[created_at]], COALESCE([[upload]].[[updated_at]], 0) AS [[updated_at]],
				COALESCE([[upload]].[[completed_at]], 0) AS [[completed_at]], COALESCE([[upload]].[[notion_attached_at]], 0) AS [[notion_attached_at]]`
			joined = `
			LEFT JOIN {{leafen_file_uploads}} [[upload]] ON [[upload]].[[upload_id]] = [[identity]].[[internal_id]]
				AND [[upload]].[[notion_mode]] != '' AND [[upload]].[[status]] = '` + fileUploadStatusCompleted + `'`
		}
		query := `SELECT [[identity]].[[object_kind]], [[identity]].[[workspace_id]], [[identity]].[[internal_id]], [[identity]].[[created]]` + columns + `
			FROM {{leafen_notion_object_identities}} [[identity]]` + joined + `
			WHERE [[identity]].[[object_kind]] = {:kind} AND ` + notionObjectWorkspaceSQL(kind, "[[identity]].[[internal_id]]") + ` = {:workspace}`
		if kind == notionObjectIdentityDataSource {
			query += `
			UNION ALL SELECT {:kind}, [[source]].[[workspace_id]], [[source]].[[id]], ` + sqlNowMilliseconds + `
			FROM {{leafen_data_sources}} [[source]]
			WHERE [[source]].[[workspace_id]] = {:workspace} AND NOT EXISTS (
				SELECT 1 FROM {{leafen_notion_object_identities}} [[identity]]
				WHERE [[identity]].[[object_kind]] = {:kind} AND [[identity]].[[internal_id]] = [[source]].[[id]])`
		}
		rows, err := app.DB().NewQuery(query).Bind(dbx.Params{"kind": kind, "workspace": workspaceID}).Rows()
		if err != nil {
			return err
		}
		for rows.Next() {
			identity := workspaceMoveIdentity{}
			if err := rows.ScanStruct(&identity); err != nil {
				_ = rows.Close()
				return err
			}
			if line = append(line, identity); len(line) == workspaceMoveIdentitiesALine {
				if err := flush(); err != nil {
					_ = rows.Close()
					return err
				}
			}
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return err
		}
	}
	return flush()
}

// identities puts a line of them in on the new server, each made anew of what
// it names: one of an object that isn't in the workspace here is left out.
func (rules *workspaceMoveRulesIn) identities(identities []workspaceMoveIdentity) error {
	type made struct {
		workspaceMoveIdentity
		PublicID string `json:"publicId"`
	}
	kinds := map[string][]made{}
	for _, identity := range identities {
		publicID, err := notionCompatibleObjectID(identity.Kind, identity.WorkspaceID, identity.ObjectID)
		if err != nil || identity.WorkspaceID == rules.workspaceID {
			continue
		}
		if identity.Sender = rules.here[identity.Sender]; !rules.accounts[identity.Sender] {
			identity.workspaceMoveUpload = workspaceMoveUpload{}
		}
		kinds[identity.Kind] = append(kinds[identity.Kind], made{identity, publicID})
	}
	field := func(name string) string { return `json_extract([[moved]].[[value]], '$.` + name + `')` }
	for kind, moved := range kinds {
		encoded, err := json.Marshal(moved)
		if err != nil {
			return err
		}
		statements := []string{`
			INSERT OR IGNORE INTO {{leafen_notion_object_identities}} ([[public_id]], [[object_kind]], [[workspace_id]], [[internal_id]], [[created]])
			SELECT ` + field("publicId") + `, {:kind}, ` + field("workspaceId") + `, ` + field("objectId") + `, ` + field("created") + `
			FROM json_each({:moved}) [[moved]]
			WHERE ` + notionObjectWorkspaceSQL(kind, field("objectId")) + ` = {:workspace}`}
		if kind == notionObjectIdentityFileUpload {
			statements = append(statements, `
			UPDATE {{leafen_file_uploads}} SET [[actor_id]] = `+field("sender")+`, [[kind]] = `+field("way")+`, [[notion_mode]] = `+field("mode")+`,
				[[notion_parts_total]] = COALESCE(`+field("parts")+`, 0), [[next_part]] = COALESCE(`+field("parts")+`, 0),
				[[created_at]] = COALESCE(`+field("begunAt")+`, [[created_at]]), [[updated_at]] = COALESCE(`+field("updatedAt")+`, [[updated_at]]), [[completed_at]] = COALESCE(`+field("completedAt")+`, [[completed_at]]),
				[[notion_attached_at]] = COALESCE(`+field("attachedAt")+`, 0)
			FROM json_each({:moved}) [[moved]]
			WHERE {{leafen_file_uploads}}.[[upload_id]] = `+field("objectId")+` AND {{leafen_file_uploads}}.[[workspace_id]] = {:workspace}
				AND {{leafen_file_uploads}}.[[kind]] = '`+fileUploadKindDirect+`' AND {{leafen_file_uploads}}.[[status]] = '`+fileUploadStatusCompleted+`'
				AND `+field("way")+` IN ('`+fileUploadKindNotionSingle+`', '`+fileUploadKindNotionMulti+`', '`+fileUploadKindNotionExternal+`')
				AND `+field("mode")+` IN ('`+notionFileUploadModeSingle+`', '`+notionFileUploadModeMulti+`', '`+notionFileUploadModeExternal+`')`)
		}
		for _, statement := range statements {
			if _, err := rules.app.DB().NewQuery(statement).
				Bind(dbx.Params{"kind": kind, "moved": string(encoded), "workspace": rules.workspaceID}).Execute(); err != nil {
				return err
			}
		}
	}
	return nil
}
