package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// An agent that sent a creation again after its answer was lost — the
// connection dropped, the client stopped waiting — made it twice: each call
// takes a random identity (mcpCallSeed), so the server can't tell a resend
// from a new call. The creating tools take an optional idempotency_key, a key
// the agent makes for one call, as Stripe's and Linear's APIs take a
// client's own: a call given one takes its identity from the connection, the
// tool, the key and the rest of what the call says, so the same call sent
// again with the same key finds what the first made and answers with it,
// making nothing more — and another call given the same key is refused, with
// what the first made (mcp_tool_idempotency_kept.go). Notion's MCP has no such
// input; left out, every call is a creation of its own, as Notion's.
// tools/list lists the key on those tools and the call takes it off before
// the tool reads its input (mcpSharedArguments), as workspace_id. The write
// of a database page's properties takes one of its own, by the same rule
// (mcp_row_values_as_read.go).

// mcpIdempotentTools are the creating tools that take idempotency_key.
var mcpIdempotentTools = map[string]bool{
	"notion-create-pages": true, "notion-create-database": true, "notion-duplicate-page": true,
	"notion-create-comment": true, "notion-create-view": true,
}

// mcpIdempotencyKeyArgument is idempotency_key as tools/list lists it.
const mcpIdempotencyKeyArgument = "Leafen's own: your key for this call, at most 255 characters; " +
	"sent again after a lost answer, it answers what it made, making no more. Another call needs another key."

// mcpIdempotencyKeyRunes is the longest key the tools take.
const mcpIdempotencyKeyRunes = 255

type mcpIdempotencyContextKey struct{}

// mcpIdempotentCall is a call of tool given a key, and the seed it gives. key
// tells the key of the connection and tool, and said what else the call says,
// for a call an agent made (mcp_tool_idempotency_kept.go).
type mcpIdempotentCall struct{ tool, seed, key, said string }

// mcpIdempotencyKeyTaken takes a creating tool's idempotency_key off its
// arguments into the call's context; the context as it was, and nothing
// taken, for another tool or a call without one. A key that isn't one is
// refused with why. mcpKeyedRowWriteTool reads its own, which stays where it
// is.
func mcpIdempotencyKeyTaken(
	ctx context.Context, tool string, names map[string]bool, arguments map[string]json.RawMessage,
) (context.Context, bool, *mcp.CallToolResult) {
	raw, given := arguments["idempotency_key"]
	own := tool == mcpKeyedRowWriteTool
	if !given || !own && (!mcpIdempotentTools[tool] || names["idempotency_key"]) {
		return ctx, false, nil
	}
	delete(arguments, "idempotency_key")
	if own {
		defer func() { arguments["idempotency_key"] = raw }()
	}
	key := ""
	if json.Unmarshal(raw, &key) != nil || utf8.RuneCountInString(key) > mcpIdempotencyKeyRunes {
		return ctx, true, mcpToolText(errorCodeMCPToolInvalid+": idempotency_key is text of at most "+
			strconv.Itoa(mcpIdempotencyKeyRunes)+" characters", true)
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil || key == "" {
		return ctx, true, nil
	}
	// The rest of the call, its fields in their names' order, as it reads them.
	rest, err := json.Marshal(mcpArgumentsRead(arguments))
	if err != nil {
		return ctx, true, nil
	}
	named := sha256.Sum256([]byte("leafen:mcp-idempotency-key:v1\x00" + authority.ConnectionID + "\x00" + tool + "\x00" + key))
	said := sha256.Sum256(rest)
	digest := sha256.Sum256([]byte("leafen:mcp-idempotency:v2\x00" + authority.ConnectionID + "\x00" + tool + "\x00" + key + "\x00" + string(rest)))
	return context.WithValue(ctx, mcpIdempotencyContextKey{}, mcpIdempotentCall{
		tool: tool, seed: hex.EncodeToString(digest[:16]), key: hex.EncodeToString(named[:16]), said: hex.EncodeToString(said[:]),
	}), true, nil
}

// mcpArgumentsRead is a call's arguments as values, so the same said with
// other spaces or another order of its fields is the same.
func mcpArgumentsRead(arguments map[string]json.RawMessage) map[string]any {
	read := make(map[string]any, len(arguments))
	for name, raw := range arguments {
		var value any
		if json.Unmarshal(raw, &value) != nil {
			value = string(raw)
		}
		read[name] = value
	}
	return read
}

// mcpKeyedCallSeed is mcpCallSeed for a call of tool: the seed its key gives,
// and true, when it was given one.
func mcpKeyedCallSeed(ctx context.Context, tool string) (string, bool) {
	if call, keyed := ctx.Value(mcpIdempotencyContextKey{}).(mcpIdempotentCall); keyed && call.tool == tool {
		return call.seed, true
	}
	return mcpCallSeed(), false
}

// mcpKeyedPageID is the ID a call's new page takes: from its seed when it was
// given a key, so the call sent again names the same page; a new one else.
func mcpKeyedPageID(seed string, keyed bool, purpose string) string {
	if !keyed {
		return newPageID()
	}
	return derivedPageID("mcp-keyed-page", purpose, seed)
}

// mcpCreatedRow is the ID a database page notion-create-pages makes takes:
// one of the call's (mcpCreatedRowIDs), and made when the same call made it
// before — answered then as it is, for it can't be made twice (its place at
// the end and the options it adds differ the second time).
func mcpCreatedRow(ctx context.Context, app core.App, dataSourceID, rowID string) (string, bool, error) {
	if _, keyed := mcpKeyedCallSeed(ctx, "notion-create-pages"); !keyed {
		return rowID, false, nil
	}
	var found string
	err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id} AND [[data_source_id]] = {:source} LIMIT 1`).
		Bind(dbx.Params{"id": rowID, "source": dataSourceID}).Row(&found)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return rowID, found != "", err
}

// mcpCreatedRowIDs are the IDs a create-pages call's database pages take, in
// the order it gave them: from its key when it was given one, by the data
// source and the page's place. Made at one time, they stand in a view without
// a sort by their IDs, so the IDs go up as the pages were given: an agent
// moving a list into a database had it come back in no order.
func mcpCreatedRowIDs(ctx context.Context, dataSourceID string, count int) []string {
	seed, keyed := mcpKeyedCallSeed(ctx, "notion-create-pages")
	ids := make([]string, count)
	for index := range ids {
		if ids[index] = newPageID(); keyed {
			ids[index] = derivedPageID("mcp-row-create", seed, dataSourceID, strconv.Itoa(index))
		}
	}
	slices.Sort(ids)
	return ids
}

// mcpCreatedRowsMutation is the ID of the change that makes a create-pages
// call's database pages, those of rowIDs: from the call's key when it was
// given one, by the pages, so the call sent again names the same change; a
// new one else.
func mcpCreatedRowsMutation(ctx context.Context, rowIDs []string) string {
	seed, keyed := mcpKeyedCallSeed(ctx, "notion-create-pages")
	if !keyed {
		return "mcp-row-create:" + newDiagnosticReference()
	}
	return "mcp-row-create:" + derivedPageID(append([]string{"mcp-rows-create", seed}, rowIDs...)...)
}

// mcpCreatedAllBefore says every page of a create-pages answer was made by
// the same call before.
func mcpCreatedAllBefore(pages []notionMCPCreatedPage) bool {
	for _, page := range pages {
		if !page.Duplicate {
			return false
		}
	}
	return len(pages) > 0
}

// mcpCommentMadeBefore is the comment a create-comment call given a key made
// before, as that call answered, when it made one: sent again it is answered
// as it is, though what the call names may read otherwise now — given the
// page alone, its discussion is the one the first call began, not another.
func mcpCommentMadeBefore(app core.App, actorID, requestID string, keyed bool) (commentMutationResponse, bool, error) {
	response := commentMutationResponse{}
	if !keyed {
		return response, false, nil
	}
	var stored string
	err := app.DB().NewQuery(`SELECT [[response_json]] FROM {{leafen_comment_receipts}} WHERE [[actor_id]] = {:actorId} AND [[request_id]] = {:requestId} LIMIT 1`).
		Bind(dbx.Params{"actorId": actorID, "requestId": requestID}).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return response, false, nil
	}
	if err != nil {
		return response, false, err
	}
	if json.Unmarshal([]byte(stored), &response) != nil {
		return response, false, errCommentFailed
	}
	response.Duplicate = true
	return response, true, nil
}

// mcpBodyKept says a page a call sent again with its key answers with as
// made before has its body. One whose body the first call was cut before
// writing — the server stopped, its answer lost — has none, and the call
// sent again writes it, so no page answers as made without what it was
// given: skipped as made, it answered done with the body never written. A
// page made now, or one whose blocks can't be read, is as the call found it.
func mcpBodyKept(app core.App, page notionMCPCreatedPage) bool {
	if !page.Duplicate {
		return false
	}
	found, err := mcpPageHasBody(app, page.ID)
	return found || err != nil
}

// mcpPageHasBody says a page has a block of its own.
func mcpPageHasBody(app core.App, pageID string) (bool, error) {
	found := 0
	err := app.DB().NewQuery(`SELECT 1 FROM {{leafen_blocks}} WHERE [[page_id]] = {:page} LIMIT 1`).
		Bind(dbx.Params{"page": pageID}).Row(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
