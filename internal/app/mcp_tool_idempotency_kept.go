package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A key is one call's. The same call sent again with it is answered with what
// the first made (mcp_tool_idempotency.go); one that says something else is
// refused, with what the key's call made: an agent whose answer was lost,
// writing the call again with a value left out, made a second row and heard
// nothing of it. The key's call is kept as it answers, as the receipt of a
// change of the page it made or made something on.

// mcpKeyedCallMutation begins the mutation ID a keyed call's receipt is kept
// under.
const mcpKeyedCallMutation = "mcp-keyed-call:"

// The receipt's cursor says what its page is to the call: what it made (or
// changed, for a page's write), or where it made something. A receipt keeps
// no cursor of 0.
const (
	mcpKeyedCallMade   = 1
	mcpKeyedCallMadeOn = 2
)

// mcpKeyGivenBefore refuses a call whose key another call of the tool was
// given, or nil.
func mcpKeyGivenBefore(ctx context.Context, app core.App) (*mcp.CallToolResult, error) {
	call, authority, receipt, err := mcpKeyedCallKept(ctx, app)
	if err != nil || receipt == nil || receipt.GetString("request_hash") == call.said {
		return nil, err
	}
	page := mcpPageURL(authority, receipt.GetString("page"))
	if call.tool == mcpKeyedRowWriteTool {
		return mcpToolText(mcpRowWriteKeyTaken(page).Error(), true), nil
	}
	place := "it made something on "
	if receipt.GetInt("cursor") == mcpKeyedCallMade {
		place = "it made "
	}
	return mcpToolText(errorCodeMCPToolInvalid+": this idempotency_key was given to another "+call.tool+" call, which said something else: "+
		place+page+". Nothing was made now. For that call's answer, send it as it was; to make this one too, give it a key of its own.", true), nil
}

// mcpKeyedCallAnswer is the refusal, or that what was kept couldn't be read:
// nothing is made then, as it might be a second time.
func mcpKeyedCallAnswer(app core.App, refused *mcp.CallToolResult, err error) *mcp.CallToolResult {
	if err != nil {
		app.Logger().Error("a call's idempotency key wasn't read", "error", err)
		return mcpToolText(errorCodeMCPToolFailed+": whether this idempotency_key was given before couldn't be read, so nothing was made: send the call again as it is", true)
	}
	return refused
}

// keepMCPKeyedCall keeps a call given a key once it answered with what it
// made. One not kept is told apart from the same call sent again by what it
// says alone, as its seed is.
func keepMCPKeyedCall(ctx context.Context, app core.App, arguments json.RawMessage, result mcp.Result) {
	answered, ok := result.(*mcp.CallToolResult)
	if !ok || answered == nil || answered.IsError {
		return
	}
	if err := keepMCPKeyedCallMade(ctx, app, arguments, answered); err != nil {
		app.Logger().Warn("a keyed call wasn't kept", "error", err)
	}
}

func keepMCPKeyedCallMade(ctx context.Context, app core.App, arguments json.RawMessage, answered *mcp.CallToolResult) error {
	call, authority, receipt, err := mcpKeyedCallKept(ctx, app)
	if err != nil {
		return err
	}
	if receipt != nil || call.key == "" {
		return nil
	}
	made, err := json.Marshal(answered.StructuredContent)
	if err != nil {
		return err
	}
	page, cursor := "", mcpKeyedCallMade
	if page, err = mcpFirstPageNamed(app, string(made)); err == nil && page == "" {
		cursor = mcpKeyedCallMadeOn
		page, err = mcpFirstPageNamed(app, string(arguments))
	}
	if err != nil {
		return err
	}
	if page == "" {
		return nil
	}
	collection, err := app.FindCollectionByNameOrId(receiptsCollection)
	if err != nil {
		return err
	}
	kept := core.NewRecord(collection)
	kept.Set("owner", authority.PrincipalID)
	kept.Set("page", page)
	kept.Set("mutation_id", mcpKeyedCallMutation+call.key)
	kept.Set("request_hash", call.said)
	kept.Set("cursor", cursor)
	return app.Save(kept)
}

// mcpKeyedCallKept is the call's key and what was kept of the call given it
// first, or no receipt.
func mcpKeyedCallKept(ctx context.Context, app core.App) (mcpIdempotentCall, mcpAuthority, *core.Record, error) {
	call, keyed := ctx.Value(mcpIdempotencyContextKey{}).(mcpIdempotentCall)
	if !keyed || call.key == "" {
		return mcpIdempotentCall{}, mcpAuthority{}, nil, nil
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return call, authority, nil, nil
	}
	found, err := app.FindRecordsByFilter(receiptsCollection, "owner = {:owner} && mutation_id = {:mutationId}", "", 1, 0,
		map[string]any{"owner": authority.PrincipalID, "mutationId": mcpKeyedCallMutation + call.key})
	if err != nil || len(found) == 0 {
		return call, authority, nil, err
	}
	return call, authority, found[0], nil
}

var mcpNamedIDPattern = regexp.MustCompile(`[0-9a-fA-F]{8}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{12}`)

// mcpFirstPageNamed is the first page a text names by its ID, "" for none.
func mcpFirstPageNamed(app core.App, text string) (string, error) {
	for _, named := range mcpNamedIDPattern.FindAllString(text, 40) {
		id := strings.ToLower(strings.ReplaceAll(named, "-", ""))
		id = id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
		page, err := app.FindRecordById(pagesCollection, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", err
		}
		return page.Id, nil
	}
	return "", nil
}
