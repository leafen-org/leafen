package app

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// What an agent is answered about a page that came from outside is that
// page's words, whatever it asked for: its comments, a version of it, a
// suggested edit, who links to it, a preview, a property, its settings. So a
// call that names one, or anything on it, reads from outside
// (noteOutsideReads), noted at the two doors an agent's calls come in by and
// not by each answer: a request with a key or by what an agent made, and a
// tool. An answer that gives words of pages the call didn't name — a search, a
// query, the person's notices, a workspace's documents — notes them itself, and
// the names in any are noted as it goes out (outside_names_given.go).

// titlesAlone are the reads of what is on a page by its titles alone, which
// a list of pages gives too.
var titlesAlone = []string{"/page-names", "/page-paths"}

// noteRequestReads notes what a request that reads names, before it is
// answered: its agent's next one may come as soon as it is.
func noteRequestReads(event *core.RequestEvent) {
	if requestReads(event.Request) {
		noteRequestNames(event)
	}
}

// noteRequestWrote is that for one that writes, once it did.
func noteRequestWrote(event *core.RequestEvent) {
	if !requestReads(event.Request) && event.Status() < http.StatusBadRequest {
		noteRequestNames(event)
	}
}

func noteRequestNames(event *core.RequestEvent) {
	path := event.Request.URL.Path
	if slices.ContainsFunc(titlesAlone, func(end string) bool { return strings.HasSuffix(path, end) }) {
		return
	}
	parts := strings.Split(path, "/")
	for _, values := range event.Request.URL.Query() {
		parts = append(parts, values...)
	}
	named := []string{}
	for _, part := range parts {
		if namesAThing(part) {
			named = append(named, part)
		}
	}
	userID := ""
	if event.Auth != nil {
		userID = event.Auth.Id
	}
	noteNamedGiven(event.App, contentReaderOf(event.App, userID), named)
}

// namesAThing says a word is an ID of something here.
func namesAThing(word string) bool {
	return validNotionCompatibleInternalID(word) || mcpUUIDShaped(word)
}

// mcpNotesOutsideReads is that for every tool's call, but for what leafen_call
// names, whose request notes it.
func mcpNotesOutsideReads(app core.App) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			call, isCall := request.(*mcp.CallToolRequest)
			if method != "tools/call" || !isCall || call.Params == nil {
				return next(ctx, method, request)
			}
			var given any
			// dropped read: arguments that aren't an object name nothing, and are the tool's to refuse
			_ = json.Unmarshal(call.Params.Arguments, &given)
			result, err := next(ctx, method, request)
			answer, ok := result.(*mcp.CallToolResult)
			if err != nil || !ok || answer.IsError {
				return result, err
			}
			if authority, err := mcpAuthorityFromContext(ctx); err == nil {
				if call.Params.Name != "leafen_call" {
					noteNamedGiven(app, agentContentReader(authority), namedByCall(given, nil))
				}
				noticesNamesGiven(ctx, app, agentContentReader(authority), answer)
			}
			return result, nil
		}
	}
}

// startsAnAddress is how an address starts, one of a thing here too.
var startsAnAddress = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// namedByCall are what a tool's arguments name, whatever they call it, so that
// a tool made after these is noted too: each value that is one ID or address,
// as it is written and by the IDs in it, however long the name of a file in it
// is, or with a space in it, as a page's title or a file's name has one. What a
// call writes on a page, or in its cells, names nothing it reads.
func namedByCall(value any, named []string) []string {
	switch value := value.(type) {
	case string:
		written := mcpAddressUnwrapped(value)
		if written == "" {
			break
		}
		// Words with a space between them name only what a tool reads them as.
		if strings.ContainsAny(written, " \n") && !startsAnAddress.MatchString(written) {
			if id := mcpReferenceID(written); namesAThing(id) {
				named = append(named, id)
			}
			break
		}
		named = append(named, written)
		for _, id := range someThingsID.FindAllString(written, -1) {
			if namesAThing(id) {
				named = append(named, id)
			}
		}
	case []any:
		for _, each := range value {
			named = namedByCall(each, named)
		}
	case map[string]any:
		for key, each := range value {
			if key != "properties" && key != "pages" {
				named = namedByCall(each, named)
			}
		}
	}
	return named
}

// noteNamedGiven is noteOutsideReads for what is on what a call names, as it
// names it: a page, a row, a block, a database, its data source, a view, a
// comment or a discussion, or a file.
func noteNamedGiven(app core.App, reader contentReader, named []string) {
	if reader.Agent == "" || len(named) == 0 {
		return
	}
	var any bool
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_brought_pages}})`).Row(&any); err != nil {
		// Unread, there may be one: what it names is looked up all the same.
		app.Logger().Error("leafen outside read: whether anything here came from outside not read", "error", err)
	} else if !any {
		return
	}
	slices.Sort(named)
	named = slices.Compact(named)
	ids := []string{}
	for _, one := range named {
		id := mcpLocalID(app, one)
		if _, rest, scheme := strings.Cut(id, "://"); scheme {
			id = rest
		}
		ids = append(ids, strings.Split(strings.Trim(id, "/"), "/")...)
	}
	written, _ := json.Marshal(ids)
	pages := []string{}
	if err := queryColumn(app.DB().NewQuery(`WITH [[named]] AS (SELECT [[value]] AS [[id]] FROM json_each({:ids}))
		SELECT [[id]] FROM [[named]]
		UNION SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] IN (SELECT [[id]] FROM [[named]])
		UNION SELECT [[page_id]] FROM {{leafen_database_containers}} WHERE [[id]] IN (SELECT [[id]] FROM [[named]])
		UNION SELECT [[page_id]] FROM {{leafen_database_views}} WHERE [[id]] IN (SELECT [[id]] FROM [[named]])
		UNION SELECT [[page_id]] FROM {{leafen_blocks}} WHERE [[id]] IN (SELECT [[id]] FROM [[named]])
		UNION SELECT [[page_id]] FROM {{leafen_comments}} WHERE [[id]] IN (SELECT [[id]] FROM [[named]])
		UNION SELECT [[page_id]] FROM {{leafen_comments}} WHERE [[notion_discussion_id]] IN (SELECT [[id]] FROM [[named]])`).
		Bind(dbx.Params{"ids": string(written)}), &pages); err != nil {
		app.Logger().Error("leafen outside read: what an agent named not looked up", "error", err)
	}
	reads := []contentRead{}
	for _, id := range pages {
		reads = append(reads, contentRead{Kind: "page", ID: id, How: contentReadOpen}, contentRead{Kind: "file", ID: id, How: contentReadOpen})
	}
	noteOutsideReads(app, reader, reads)
}

// noteWordsGiven is that for a list whose lines are of pages the call didn't
// name, a person's notices or a workspace's documents: those given with words
// of what they are about, not its title alone.
func noteWordsGiven[T any](app core.App, reader contentReader, given []T, about func(T) (pageID, words string)) {
	if reader.Agent == "" {
		return
	}
	reads := []contentRead{}
	for _, one := range given {
		if pageID, words := about(one); pageID != "" && words != "" {
			reads = append(reads, contentRead{Kind: "page", ID: pageID, How: contentReadList})
		}
	}
	noteOutsideReads(app, reader, reads)
}

func noticePageWords(notice notificationInboxRecord) (pageID, words string) {
	return notice.PageID, notice.Preview
}
