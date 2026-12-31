package app

import (
	"errors"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The ways in a read log records (read_log.go): each serves its reads to
// recordContentReads as it gives them out.

// sortedReadIDs is a list of IDs as reads of one kind.
func sortedReadIDs(kind, how string, ids []string) []contentRead {
	sorted := append([]string{}, ids...)
	sort.Strings(sorted)
	reads := make([]contentRead, 0, len(sorted))
	for _, id := range sorted {
		reads = append(reads, contentRead{Kind: kind, ID: id, How: how})
	}
	return reads
}

// recordAPIReads records what the Notion-compatible API gave a connection,
// or a personal access token, by the name it has as the records are written
// (readLogConnectionNames).
func recordAPIReads(app core.App, identity notionOAuthBearerIdentity, reads []contentRead) {
	connection := "pat:" + identity.GrantID
	if notionConnectionGrant(identity) != "" {
		connection = "notion:" + identity.GrantID
	}
	recordContentReads(app, identity.WorkspaceID,
		contentReader{UserID: identity.PrincipalID, Via: contentReadViaAPI, Client: identity.ClientID, Connection: connection, Agent: pageHistoryConnectionOf(app).agent}, reads)
}

// contentReadOfPage is a page record read on its own: a database item's
// page reads as the item.
func contentReadOfPage(page *core.Record) contentRead {
	if isDatabaseRowPageRecord(page) {
		return contentRead{Kind: "row", ID: page.Id, How: contentReadOpen}
	}
	return contentRead{Kind: "page", ID: page.Id, How: contentReadOpen}
}

// recordPublicContentReads records what a share link, a site or a view
// link showed a visitor, by the link (never its secret).
func recordPublicContentReads(app core.App, snapshot publicContentSnapshotResponse) {
	reads := []contentRead{}
	if snapshot.Page.ID != "" {
		reads = append(reads, contentRead{Kind: "page", ID: snapshot.Page.ID, How: contentReadOpen})
	}
	for _, item := range snapshot.Graph {
		if id, _ := item.Value["id"].(string); item.Kind == "row" && id != "" {
			reads = append(reads, contentRead{Kind: "row", ID: id, How: contentReadList})
		}
	}
	recordContentReads(app, snapshot.Page.WorkspaceID, contentReader{Via: contentReadViaShare, Client: snapshot.SourceKind + ":" + snapshot.AuthorityID}, reads)
}

// recordExportReads records what a downloaded export holds: each page and
// item of a page's or a database's export; for the whole workspace's, each
// of its top pages the export took, as the whole of them.
func recordExportReads(app core.App, userID string, job workspaceExportJob) {
	reads := []contentRead{}
	var failed error
	switch job.Scope.Kind {
	case workspaceExportScopeWorkspace:
		tops := []string{}
		// The top pages are read by their parent, the row and import marks
		// after the row (+): SQLite, which has no statistics, took the
		// (workspace, import) index and read the workspace's every page. Those
		// of teamspaces the exporter is in and their own private ones are those
		// the export took by itself, the rest it opens among its scope's.
		failed = queryColumn(app.DB().NewQuery(`
			SELECT 'page:' || [[top]].[[id]] FROM {{leafen_pages}} [[top]]
			WHERE [[top]].[[workspace]] = {:workspaceId} AND [[top]].[[parent_id]] = '' AND +[[top]].[[data_source_id]] = ''
				AND +[[top]].[[notion_import_staging]] = FALSE
				AND (`+workspaceExportJoinedTeamspacePageSQL("[[top]]")+` OR `+workspaceExportOwnPageSQL("[[top]]")+`)
			UNION SELECT 'page:' || [[page_id]] FROM {{leafen_workspace_export_scope_pages}} WHERE [[job_id]] = {:jobId}
		`).Bind(dbx.Params{"workspaceId": job.WorkspaceID, "actorId": userID, "jobId": job.ID}), &tops)
		reads = sortedReadIDs("scope", contentReadOpen, tops)
	default:
		pages := []struct {
			ID      string `db:"page_id"`
			RowPage bool   `db:"row_page"`
		}{}
		failed = queryAll(app.DB().NewQuery(`SELECT [[page_id]], [[row_page]] FROM {{leafen_workspace_export_scope_pages}} WHERE [[job_id]] = {:jobId}`).
			Bind(dbx.Params{"jobId": job.ID}), &pages)
		for _, page := range pages {
			kind := "page"
			if page.RowPage {
				kind = "row"
			}
			reads = append(reads, contentRead{Kind: kind, ID: page.ID, How: contentReadOpen})
		}
		rows := []string{}
		failed = errors.Join(failed, queryColumn(app.DB().NewQuery(`
			SELECT [[row]].[[id]] FROM {{leafen_database_rows}} AS [[row]]
			WHERE (`+databaseSourceRowsSQL("[[row]]", "{:target}")+`) OR [[row]].[[page_id]] = {:target}
				OR [[row]].[[page_id]] IN (SELECT [[page_id]] FROM {{leafen_workspace_export_scope_pages}} WHERE [[job_id]] = {:jobId})
		`).Bind(dbx.Params{"target": job.Scope.TargetID, "jobId": job.ID}), &rows))
		reads = append(reads, sortedReadIDs("row", contentReadOpen, rows)...)
	}
	// The export went out: what it read is recorded as far as it was read,
	// and a read that failed is said in the server's log, as one the read
	// log couldn't keep is.
	if failed != nil {
		app.Logger().Warn("leafen read log: an export's reads not all recorded", "job", job.ID, "error", failed)
	}
	recordContentReads(app, job.WorkspaceID, contentReader{UserID: userID, Via: contentReadViaExport, Client: job.Format}, reads)
	noteOutsideExport(app, contentReaderOf(app, userID), job, reads)
}

// recordMCPReads records what an agent's connection was given.
func recordMCPReads(app core.App, authority mcpAuthority, workspaceID string, reads []contentRead) {
	reader := agentContentReader(authority)
	reader.UserID, reader.Client = authority.PrincipalID, authority.ClientName
	recordContentReads(app, workspaceID, reader, reads)
}

// readLogConnectionNames are the names of the connections and tokens of the
// Notion-compatible API that a flush's records name, each read once: a read
// there knows its connection by ID alone.
type readLogConnectionNames struct {
	app   core.App
	names map[string]string
}

// of is the name a record keeps of a connection: client, as given, but for
// one of the Notion-compatible API, whose name is read here; where it can't
// be, client stays.
func (connections readLogConnectionNames) of(connection, client string) string {
	table, id := "", ""
	if grant, found := strings.CutPrefix(connection, "notion:"); found {
		table, id = "SELECT [[client_name]] FROM {{leafen_notion_oauth_grants}}", grant
	} else if token, found := strings.CutPrefix(connection, "pat:"); found {
		table, id = "SELECT [[name]] FROM {{leafen_notion_personal_access_tokens}}", token
	}
	if table == "" {
		return client
	}
	if name, read := connections.names[connection]; read {
		return cmpOr(name, client)
	}
	name := ""
	// dropped read: the record's label only; unread, the connection is named as the read gave it
	if _, err := queryRow(connections.app.DB().NewQuery(table+` WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": id}), &name); err != nil {
		return client
	}
	if name = strings.TrimSpace(name); name != "" {
		name = pageHistoryConnectionLabel(name, "")
	}
	connections.names[connection] = name
	return cmpOr(name, client)
}
