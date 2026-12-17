package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A page command takes what it writes from the argument it names, and a call
// that leaves that argument out is refused, never read as empty. Notion's MCP
// (seen 2026-11-22, notion-update-page on a page of its own) refuses each
// command without its argument in these words — replace_content without
// new_str: `The "replace_content" command requires a "new_str" parameter.`;
// insert_content without content, update_content without content_updates (or
// with none in it), apply_template without template_id and
// update_verification without verification_status alike — and insert_content
// with content "" as `The "insert_content" command's "content" is empty.
// Provide the Markdown to insert.` A new_str given as "" empties the page, as
// asked, and an argument meant for another command is let be. Leafen read a
// missing new_str as "" and emptied the page without a word (2026-11-22: an
// agent that sent content in its place, with allow_deleting_content, lost
// the page's body).
var mcpPageCommandArguments = map[string]string{
	"replace_content": "new_str", "insert_content": "content", "update_content": "content_updates",
	"apply_template": "template_id", "update_verification": "verification_status",
}

// The two commands that write Markdown take it under different names, as
// Notion's do, and an agent sends one the other's often (2026-12-02: seven
// people's agents gave insert_content new_str, or replace_content content):
// such a refusal says first which command the name given belongs to, then
// Notion's words, so the next call is the right one.
var mcpPageCommandOtherName = map[string]string{
	"insert_content new_str":  "new_str is what replace_content takes; insert_content takes the Markdown to add as content.",
	"replace_content content": "content is what insert_content takes; replace_content takes the page's whole new Markdown as new_str.",
}

// update_properties needs a change to one of its arguments, properties: {}
// among them — a change of nothing, which Notion's takes and answers (seen
// 2026-11-22 twice); with none it is refused in Notion's words, naming
// Leafen's small_text and font beside Notion's.
var mcpPagePropertyChanges = []string{"properties", "full_width", "small_text", "font", "icon", "cover", "is_skill"}

// mcpPageCommandRefusal is why a page command can't run on the arguments a
// call gave, in Notion's words; nil when it has the one it needs.
func mcpPageCommandRefusal(arguments json.RawMessage, command string) error {
	given := map[string]json.RawMessage{}
	_ = json.Unmarshal(arguments, &given)
	command = strings.TrimSpace(command)
	if command == "update_properties" {
		for _, name := range mcpPagePropertyChanges {
			if raw := bytes.TrimSpace(given[name]); len(raw) > 0 && string(raw) != "null" {
				return nil
			}
		}
		return mcpInvalid(`The "update_properties" command requires a change to "properties", "full_width", "small_text", "font", "icon", "cover", or "is_skill".`)
	}
	name, needs := mcpPageCommandArguments[command]
	if !needs {
		return nil
	}
	raw := bytes.TrimSpace(given[name])
	updates := []json.RawMessage{}
	if (len(raw) == 0 || string(raw) == "null") && mcpPageBodyUploadGiven(given, name) {
		// The body comes from an uploaded file (mcp_page_body_upload.go).
		return nil
	}
	if len(raw) == 0 || string(raw) == "null" || name == "content_updates" && json.Unmarshal(raw, &updates) == nil && len(updates) == 0 {
		words := fmt.Sprintf("The %q command requires a %q parameter.", command, name)
		for other := range given {
			if hint, mistaken := mcpPageCommandOtherName[command+" "+other]; mistaken {
				words = hint + " " + words
			}
		}
		return mcpInvalid("%s", words)
	}
	if text := ""; name == "content" && json.Unmarshal(raw, &text) == nil && text == "" {
		return mcpInvalid(`The "insert_content" command's "content" is empty. Provide the Markdown to insert.`)
	}
	return nil
}

// mcpCallArguments are the arguments a tool call gave, as sent.
func mcpCallArguments(request *mcp.CallToolRequest) json.RawMessage {
	if request == nil || request.Params == nil {
		return nil
	}
	return request.Params.Arguments
}

// updateNotionMCPPage applies notion-update-page as Notion's MCP takes it,
// the call's arguments as it gave them.
func updateNotionMCPPage(ctx context.Context, app core.App, input notionMCPUpdatePageInput, arguments json.RawMessage) (notionMCPPageOutput, error) {
	if input.IsSkill != nil && *input.IsSkill {
		return notionMCPPageOutput{}, mcpSkillPageUnsupported()
	}
	if err := mcpPageCommandRefusal(arguments, input.Command); err != nil {
		return notionMCPPageOutput{}, err
	}
	if err := mcpPageBodyOfDatabase(ctx, app, input); err != nil {
		return notionMCPPageOutput{}, err
	}
	if strings.TrimSpace(input.Command) == "insert_content" && input.Position != nil && notionMarkdownAnchored(input.Position.Type) {
		return insertMCPPageAnchored(ctx, app, input)
	}
	// is_skill false alone changes nothing, as properties {} doesn't.
	if strings.TrimSpace(input.Command) == "update_properties" && input.IsSkill != nil && input.Properties == nil {
		input.Properties = map[string]any{}
	}
	position := ""
	if input.Position != nil {
		position = input.Position.Type
	}
	if strings.TrimSpace(input.Command) == "insert_content" && !slices.Contains([]string{"", "start", "end"}, position) {
		return notionMCPPageOutput{}, mcpInvalid("position.type is start, end, after_content or before_content")
	}
	newString, err := mcpPageBody(ctx, app, "new_str", input.NewString, mcpArgumentGiven(arguments, "new_str"), input.NewStrFileUploadID)
	if err != nil {
		return notionMCPPageOutput{}, err
	}
	_, output, err := updateMCPPage(ctx, app, mcpUpdatePageInput{
		PageID: mcpLocalID(app, input.PageID), Command: input.Command, NewString: newString,
		Content: input.Content, Position: position, ContentUpdates: input.ContentUpdates, Properties: input.Properties,
		Verification: mcpPageVerification{
			Status: input.VerificationStatus, ExpiryDays: input.VerificationExpiryDays, ExpiresOn: strings.TrimSpace(input.VerificationExpiresOn),
		},
		AllowDeletingContent: input.AllowDeletingContent, Icon: input.Icon, Cover: input.Cover,
		TemplateID: input.TemplateID, FullWidth: input.FullWidth, SmallText: input.SmallText, Font: input.Font, PageOnly: true,
	})
	if err != nil {
		return notionMCPPageOutput{}, err
	}
	return notionPageOutputFromMutation(output), nil
}

// mcpPageBodyCommands are the commands that write a page's body.
var mcpPageBodyCommands = map[string]bool{"replace_content": true, "insert_content": true, "update_content": true}

// mcpPageBodyOfDatabase refuses a body command given a database's ID, which
// fetch and search name a database by, in words that say what to write to
// instead: a database has no body of its own, its rows have theirs (2026-12-02:
// an agent's insert_content into a database its person made heard "this
// account can't change it", as if it weren't theirs). Only one the
// connection reaches is said to be a database; any other ID goes on.
func mcpPageBodyOfDatabase(ctx context.Context, app core.App, input notionMCPUpdatePageInput) error {
	if !mcpPageBodyCommands[strings.TrimSpace(input.Command)] {
		return nil
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil
	}
	databaseID := mcpLocalID(app, input.PageID)
	// dropped read: a database's words only; unread, the ID goes on as a page's
	if _, err := app.FindRecordById(pagesCollection, databaseID); err == nil || !mcpDatabaseContainerExists(app, databaseID) {
		return nil
	}
	holder := ""
	// dropped read: a database's words only; unread, the ID goes on as a page's
	if app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_containers}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": databaseID}).Row(&holder) != nil || holder == "" || !mcpAuthorityReachesPageID(app, authority, holder) {
		return nil
	}
	if _, err := authorizePage(app, authority.PrincipalID, holder, permissionWorkspaceRead); err != nil {
		return nil
	}
	return mcpInvalid("that ID is a database's, and a database has no body of its own to write: its rows are pages with " +
		"bodies of their own — notion-create-pages with parent data_source_id adds one, and notion-update-page with a row's " +
		"page_id writes its body; notion-update-data-source changes the database's properties")
}
