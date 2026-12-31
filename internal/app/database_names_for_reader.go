package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database without a name of its own goes by its sources' names, those it
// shows from other databases among them (database_container_name.go). Who may
// read it may not open those: to them it goes by the rest, and nothing says
// there was another. A reader's closer decides, as it does for a mention's
// words (searchMentionCloser), wherever such a database is named — every
// list, path, notice, search result, public page, answer to an agent — and a
// closer that doesn't know leaves the name out. What is kept for everyone,
// the search index among it, leaves them all out (namedForEveryone).

// linkedSourceMention is the closer's kind for a data source a database
// shows from another, asked by the other database's ID: open, unlike a
// mention of it, while that one is in the trash too, and to who has that
// one shared with them on its own.
const linkedSourceMention = "linkedSource"

// linkedSourceNamed says whether a source a database shows from another
// (databaseID) names it to who the closer reads for.
func linkedSourceNamed(closer func() searchMentionCloser, databaseID string) bool {
	return closer != nil && databaseID != "" && closer()(linkedSourceMention, databaseID).opens()
}

// namedForEveryone is the closer of words kept for whoever comes to read
// them: no other database names one in them.
func namedForEveryone() searchMentionCloser {
	return everyMentionClosed()
}

// mentionHolderPageID is the page a closer judges what it is asked of by: a
// database's, by a mention of it or by a source shown from it, else the page
// itself; "" for a database no page holds.
func mentionHolderPageID(app core.App, mention, targetID string) string {
	if mention == "database" || mention == linkedSourceMention {
		return mcpDatabaseHolderPageID(app, targetID)
	}
	if mention == blockWordsMention {
		pageID, _, _ := strings.Cut(targetID, "#")
		return pageID
	}
	return targetID
}

// linkedSourceHolderPages are the pages holding, on them now, the databases
// the targets ask of by a source shown from them, read together: any other,
// one in the trash or held, is asked of alone (mentionHolderPageID).
func linkedSourceHolderPages(app core.App, targets []mentionTarget) map[string]string {
	pages, ids := map[string]string{}, []string{}
	for _, target := range targets {
		if target.mention == linkedSourceMention {
			ids = append(ids, target.id)
		}
	}
	encoded, err := json.Marshal(ids)
	if len(ids) == 0 || err != nil {
		return pages
	}
	held := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
	}{}
	// dropped read: unread, each is asked of alone
	_ = app.DB().NewQuery(`
		SELECT [[container]].[[id]], [[container]].[[page_id]] FROM {{leafen_database_containers}} [[container]]
		WHERE [[container]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[container]].[[kind]] = 'source'
			AND [[container]].[[page_id]] != '' AND NOT ` + databaseHeldSQL("[[container]].[[id]]") + `
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&held)
	for _, database := range held {
		pages[database.ID] = database.PageID
	}
	return pages
}

// linkedSourcesSharedAlone opens to a person the sources shown from a
// database shared with them on its own, whose page is closed to them.
func linkedSourcesSharedAlone(app core.App, principalID string, closes searchMentionCloser) searchMentionCloser {
	alone := map[string]bool{}
	return func(mention, targetID string) mentionReach {
		reach := closes(mention, targetID)
		if mention != linkedSourceMention || reach != mentionClosed || principalID == "" {
			return reach
		}
		opens, asked := alone[targetID]
		if !asked {
			opens = databaseHasShares(app, targetID) && databaseReadAlone(app, principalID, mcpDatabaseHolderPageID(app, targetID), targetID)
			alone[targetID] = opens
		}
		if opens {
			return mentionOpens
		}
		return reach
	}
}

// databaseHasShares is whether a database is shared on its own with anyone.
func databaseHasShares(app core.App, databaseID string) bool {
	shared, err := queryRow(app.DB().NewQuery(`SELECT 1 FROM {{leafen_database_shares}} WHERE [[container_id]] = {:id} LIMIT 1`).
		Bind(dbx.Params{"id": databaseID}), new(int))
	// dropped read: unread, it is taken as shared with no one, the narrower side
	return err == nil && shared
}

// databaseContainerNamesFor are databases' names on the screen as who the
// closer reads for has them.
func databaseContainerNamesFor(app core.App, closer func() searchMentionCloser, containerIDs []string) (map[string]databaseContainerName, error) {
	return databaseContainerNamesBy(app, containerIDs, databaseNamingShown, closer)
}

// deletedDatabaseNamesFor are deleted databases' names as who the closer
// reads for has them.
func deletedDatabaseNamesFor(app core.App, closer func() searchMentionCloser, blockIDs []string) (map[string]databaseContainerName, error) {
	return deletedDatabaseNamesBy(app, blockIDs, databaseNamingShown, closer)
}

// databaseLinkedMemberDatabases are, by the sources a database block shows
// from other databases beside its own, the databases they are from.
func databaseLinkedMemberDatabases(content []byte) map[string]string {
	shown := struct {
		Members []databaseContainerLinkedMember `json:"linkedMembers"`
	}{}
	if json.Unmarshal(content, &shown) != nil {
		return nil
	}
	databases := make(map[string]string, len(shown.Members))
	for _, member := range shown.Members {
		databases[member.DataSourceID] = member.SourceContainerID
	}
	return databases
}

// inlineDatabaseRowNames are databases' names on rows of their own as a
// person reads them — their favorites, those shared with them alone — where
// they say otherwise than the first source's name as written: a mention in
// it, or one of several sources by its own name
// (inline_database_own_name.go), empty where its sources' list names it, or
// by the one source of them the person may know.
func inlineDatabaseRowNames(app core.App, principalID string, containerIDs []string) (map[string]databaseNameRead, error) {
	names, closer := databaseNamesAsRead(app, principalID, containerIDs), readerCloser(app, principalID)
	several, err := inlineDatabaseNamesOfSeveral(app, closer, containerIDs)
	if err != nil || len(several) == 0 {
		return names, err
	}
	shown, err := databaseContainerNamesFor(app, closer, containerIDs)
	if err != nil {
		return nil, err
	}
	for containerID, own := range several {
		names[containerID] = own
		if name := shown[containerID]; own.Title == "" && name.Hidden && name.Title != "" {
			names[containerID] = databaseNameSpansAsRead(closer, name.Title, name.Spans)
		}
	}
	return names, nil
}
