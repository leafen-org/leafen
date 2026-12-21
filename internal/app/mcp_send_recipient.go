package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// leafen_send's to and item, read as an agent gives them: a member of the
// workspace by their user ID, user:// link, email or the name they go by,
// and a refusal that says which of the two didn't read and how to give it
// (2026-12-09: a member named by name or email was refused as no member,
// and a page that isn't a database's item as one the account can't open).

type leafenMCPSendInput struct {
	Item          string `json:"item" jsonschema:"The database item to pass on: its ID or /pages/ URL"`
	To            string `json:"to" jsonschema:"The member to send it to: their user ID, as notion-get-users lists, a user:// link, or their email or the name they go by"`
	Property      string `json:"property,omitempty" jsonschema:"The person property to name them in: its name or ID; the database's first person property when left out"`
	Message       string `json:"message,omitempty" jsonschema:"A word for them, left as a comment on the item"`
	ConfirmTaskIn string `json:"confirm_task_in,omitempty" jsonschema:"A database to also make them a task in, to look at the item: its data source ID"`
}

func registerMCPSendTool(server *mcp.Server, app core.App) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "leafen_send", Title: "Pass a database item to someone",
		Description: "Passes a database item to a member of the workspace, as its menu's \"Send\" does: names them in one of its person " +
			"properties (the database's first unless you name one), so they hear of it as a person property tells anyone it names, " +
			"leaves the message as a comment on it, and with confirm_task_in makes them a task in that database to look at it. Someone " +
			"the item doesn't open to isn't sent it: share it with them first, or put it where they can open it. The role relations " +
			"(From, To and the like) stay as they are. Nothing leaves Leafen: it makes no mail or chat.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input leafenMCPSendInput) (*mcp.CallToolResult, rowSendResponse, error) {
		authority, err := mcpAuthorityFromContext(ctx)
		if err != nil {
			return nil, rowSendResponse{}, err
		}
		item := mcpLocalID(app, input.Item)
		row, err := authorizeDatabaseRowPage(app, authority.PrincipalID, item, permissionWorkspaceRead)
		if err != nil {
			return nil, rowSendResponse{}, mcpSendItemRefusal(app, authority.PrincipalID, item, err)
		}
		// Agents know people by the IDs the Notion-compatible tools give,
		// by their email or by their name.
		to, err := mcpSendRecipient(app, row.WorkspaceID, input.To)
		if err != nil {
			return nil, rowSendResponse{}, err
		}
		response, err := sendRow(ctx, app, authority.PrincipalID, item, rowSendRequest{
			To: to, Property: input.Property, Message: input.Message, ConfirmTaskIn: mcpReferenceID(input.ConfirmTaskIn),
		}, false, time.Now().UTC())
		if err != nil {
			if errors.Is(err, errRowSendInvalid) {
				return nil, rowSendResponse{}, fmt.Errorf("%w: confirm_task_in has to be a database of this workspace the person can open, with a person property", errRowSendInvalid)
			}
			for _, known := range []error{errRowSendNoProperty, errRowSendNoTarget, errRowSendUnseen, errRowSendKeyShare} {
				if errors.Is(err, known) {
					return nil, rowSendResponse{}, known
				}
			}
			return nil, rowSendResponse{}, mcpReasoned(err)
		}
		return nil, response, nil
	})
}

// mcpSendRecipient is the workspace member to names.
func mcpSendRecipient(app core.App, workspaceID, to string) (string, error) {
	given := strings.TrimSpace(to)
	if given == "" {
		return "", mcpInvalid("to names whom to send it to: a member's user ID, as notion-get-users lists it, or their email or name")
	}
	reference := leafenPersonReference(given)
	if members, err := rowSendMembers(app, workspaceID, reference, textIDCursor{}, 1); err != nil {
		return "", failedBecause(errMCPToolFailed, err)
	} else if len(members) == 1 {
		return reference, nil
	}
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return "", failedBecause(errMCPToolFailed, err)
	}
	// An email names the account it names for a share, proven or trusted in
	// the workspace (pageShareEmailAccount), as sending may share the item.
	account := ""
	if strings.Contains(given, "@") {
		if account, err = pageShareEmailAccount(app, workspaceID, given); err != nil {
			return "", failedBecause(errMCPToolFailed, err)
		}
	}
	people := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[user]].[[id]], [[user]].[[name]] FROM {{users}} [[user]]
		WHERE ([[user]].[[id]] = {:ownerId} OR [[user]].[[id]] IN (
				SELECT [[user_id]] FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = {:workspaceId}))
			AND ([[user]].[[id]] = {:account} OR lower(trim([[user]].[[name]])) = lower({:given}))
		ORDER BY [[user]].[[name]], [[user]].[[id]] LIMIT 6
	`).Bind(dbx.Params{"ownerId": workspacePermissionOwnerID(workspace), "workspaceId": workspaceID, "given": given, "account": account}).All(&people); err != nil {
		return "", failedBecause(errMCPToolFailed, err)
	}
	switch len(people) {
	case 1:
		return people[0].ID, nil
	case 0:
		return "", mcpInvalid("to %q is no member of this item's workspace by user ID, email or name: give a member's user ID as notion-get-users lists it, "+
			"or their email or the name they go by; someone outside the workspace is invited first", given)
	}
	named := make([]string, 0, len(people))
	for _, person := range people {
		id, err := notionCompatibleUserID(person.ID)
		if err != nil {
			id = person.ID
		}
		named = append(named, fmt.Sprintf("%s (%s)", person.Name, id))
	}
	return "", mcpInvalid("to %q names more than one member — %s: give the user ID of the one meant", given, strings.Join(named, ", "))
}

// mcpSendItemRefusal is why item didn't read as a database's item: a page
// this account opens that is no database's item is named so.
func mcpSendItemRefusal(app core.App, principalID, itemID string, err error) error {
	if storageFailure(err) {
		return failedBecause(errMCPToolFailed, err)
	}
	holder, readErr := rowDatabasePageRead(app, itemID)
	if readErr != nil {
		return failedBecause(errMCPToolFailed, readErr)
	}
	if holder == "" {
		_, pageErr := authorizePage(app, principalID, itemID, permissionWorkspaceRead)
		if pageErr == nil {
			return mcpInvalid("item %s is a page, not a database's item: leafen_send passes on a row of a database; "+
				"to bring a page to someone, mention them in it or share it with them", itemID)
		}
		if storageFailure(pageErr) {
			return failedBecause(errMCPToolFailed, pageErr)
		}
	}
	return mcpDenied("this account can't open that item, or it is gone")
}
