package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type notionMCPGetCommentsInput struct {
	PageID string `json:"page_id" jsonschema:"Page ID"`
	// IncludeAllBlocks is kept for callers that send it: the list holds
	// block and inline discussions either way, as Notion's does.
	IncludeAllBlocks bool   `json:"include_all_blocks,omitzero" jsonschema:"Changes nothing: block and inline discussions are listed either way"`
	IncludeResolved  bool   `json:"include_resolved,omitzero" jsonschema:"Include resolved discussions"`
	DiscussionID     string `json:"discussion_id,omitempty" jsonschema:"Specific discussion ID or discussion:// URL"`
	// StartCursor goes on where the last answer stopped (mcp_tool_comments_window.go).
	StartCursor string `json:"start_cursor,omitempty" jsonschema:"The last answer's next_cursor, for the discussions after its own; or the one left_out gives, to name more of those it leaves out"`
	// Cursor reads on into a discussion's older comments (mcpDiscussionWindow.fill).
	Cursor string `json:"cursor,omitempty" jsonschema:"A discussion's next-cursor from the last answer, with that discussion_id, for its older comments"`
}

type notionMCPCreateCommentInput struct {
	// PageID names where a new discussion goes; a reply finds its discussion
	// by discussion_id or reply_to_comment_id wherever it is, as the tool's
	// description says, so it needs none (an agent replying by a discussion
	// alone was asked for page_id, 2026-11-29).
	PageID                string           `json:"page_id,omitempty" jsonschema:"Page ID, for a comment that isn't a reply; a reply by discussion_id or reply_to_comment_id needs none"`
	SelectionWithEllipsis string           `json:"selection_with_ellipsis,omitempty" jsonschema:"Words found once in the page, or their start and end with ... between"`
	DiscussionID          string           `json:"discussion_id,omitempty" jsonschema:"Existing discussion ID or discussion:// URL to reply to"`
	ReplyToCommentID      string           `json:"reply_to_comment_id,omitempty" jsonschema:"The ID of a comment to reply to, as notion-get-comments gives it"`
	Markdown              *string          `json:"markdown,omitempty" jsonschema:"The comment, in inline Markdown"`
	RichText              []map[string]any `json:"rich_text,omitempty" jsonschema:"Instead of markdown, Notion rich text: a list of items such as {\"type\": \"text\", \"text\": {\"content\": \"words\", \"link\": {\"url\": \"https://…\"}}, \"annotations\": {\"bold\": true}}, {\"type\": \"mention\", \"mention\": {\"user\" or \"page\" or \"database\": {\"id\": \"…\"}} or {\"date\": {\"start\": \"2026-11-27\"}}} or {\"type\": \"equation\", \"equation\": {\"expression\": \"E=mc^2\"}}"`
}

// notionMCPComment is a comment as get-comments and fetch write it
// (mcp_tool_comment_projection.go).
type notionMCPComment struct {
	ID          string
	CreatedTime string
	// ReplyTo is the comment it answers, in a page's own discussion
	// (mcp_page_discussion_threads.go).
	ReplyTo string
	// URL opens its discussion at it; UserURL names its author as user://ID, with
	// their email where the reader's directory gives it.
	// WrittenBy is who wrote one an import brought from someone with no
	// account here (imported_comment_writers.go).
	URL, UserURL, Email, WrittenBy string
	ByYou                          bool
	// Body is its text as inline "v2" page Markdown.
	Body string
	// Files and Images count the files attached to it: pictures, and the rest.
	Files, Images int
	// Its files' download addresses, and its reactions (mcp_tool_comment_reactions_read.go).
	FileURLs                 []string
	Reactions, YourReactions string
}

// notionMCPDiscussion is a discussion: on the page, on a block, or on
// words of a block (inline), which its first comment quotes.
type notionMCPDiscussion struct {
	DiscussionID string
	RootID       string
	BlockID      string
	Resolved     bool
	Context      string
	TextContext  string
	// Kind is suggested_edit for a suggested edit's thread, whose address
	// notion-get-suggested-edit reads, and State how a settled one was
	// (mcp_suggestion_discussions.go).
	Kind, State string
	Comments    []notionMCPComment
	// Total counts all its comments, of which Comments are those an answer
	// shows, and NextCursor names the oldest of them when older ones are
	// left out (mcpDiscussionWindow.fill).
	Total      int
	NextCursor string
}

// notionMCPGetCommentsOutput is get-comments' answer, as Notion's (seen
// 2026-11-11): the discussions as text, which says so when there are none.
type notionMCPGetCommentsOutput struct {
	// SuggestedEditsStatus says suggested edits are listed, as Notion's
	// answer says whether they could be (available).
	SuggestedEditsStatus string `json:"suggested_edits_status,omitempty"`
	Text                 string `json:"text,omitempty"`
	// NextCursor, Leafen's own, names where the discussions go on when not
	// all of them fit in one answer (mcp_tool_comments_window.go).
	NextCursor string `json:"next_cursor,omitempty" jsonschema:"More discussions follow those written: call again with this as start_cursor"`
	// LeftOut, Leafen's own too, says which of the page's discussions the
	// list leaves out and how to read them (mcp_tool_comments_left_out.go).
	LeftOut string `json:"left_out,omitempty" jsonschema:"The page's discussions this list leaves out, and how to read them"`
}

// notionMCPCreateCommentOutput is create-comment's answer, as Notion's (seen
// 2026-11-11): the new comment and the discussion it is in, by their IDs;
// and Leafen's warnings, what reading its markdown changed or kept as text
// (mcpInlineMarkdownSpans).
type notionMCPCreateCommentOutput struct {
	Result   notionMCPCreateCommentResult `json:"result"`
	Warnings []mcpMarkdownWarning         `json:"warnings,omitempty" jsonschema:"What reading the markdown changed or kept as text, as notion-update-page says it of a page's (markdown_parser_warning, its category the kind); and the people it newly mentioned who can't open the page, so get no notice (mention_not_notified)"`
}

type notionMCPCreateCommentResult struct {
	Status       string `json:"status"`
	ID           string `json:"id"`
	DiscussionID string `json:"discussion_id"`
}

type mcpCommentTargetAuthorization struct {
	Authorization commentAuthorization
	PageID        string
	// CommentID is the comment a reply's or a change's ID names, its own ID.
	CommentID string
}

func registerMCPCommentTools(
	server *mcp.Server,
	app core.App,
	readOnly *mcp.ToolAnnotations,
) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-get-comments", Title: "Get Leafen comments",
		Description: "List a page's discussions — on the page, on its blocks and on words in them — as <discussions> in the page's order, each comment with its address, its author (user://; written-by names who wrote one an import brought from someone with no account here), its time, whether you wrote it (by-you), its reactions (reactions, and reacted-by-you for yours) and its text as inline Markdown. The comments left on the page itself make one discussion, open while any of its threads is, each reply naming the comment it answers (reply-to-comment-id). An answer holds as many discussions as fit, shown-count of total-count, with next_cursor when more follow; a discussion too long for it shows its newest comments, with its next-cursor for the older ones; left_out names the page's discussions it leaves out — resolved ones, ones on words since taken out, five an answer — and how to read them.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPGetCommentsInput) (*mcp.CallToolResult, notionMCPGetCommentsOutput, error) {
		result, output, err := getMCPComments(ctx, app, input)
		return result, output, mcpNamedRefusal(ctx, app, err, mcpPage(input.PageID))
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-create-comment", Title: "Create Leafen comment",
		Description: "Add a comment: given the page alone, as a thread of its own in the page's discussion; with selection_with_ellipsis — looked for in the page as notion-fetch writes it, else among its words —, on the words it names within one block, or on the block where the match starts when it runs past that block; with discussion_id or reply_to_comment_id, as a reply in that discussion — the page's own discussion takes it as a new thread — or to that comment. markdown is inline Markdown, read as a page's text is: marks, links, $math$, <mention url=\"…\" /> and <date start=\"…\" />; a file made by notion-create-file-upload or notion-create-attachment is attached by its suggested_markdown, or the same tag with a name inside (<file source=\"file-upload://…\">name</file>), at most three: the tag leaves the text, the words around it kept. rich_text takes text, equations and mentions of users, pages, databases, dates and custom emoji.",
	}, func(ctx context.Context, request *mcp.CallToolRequest, input notionMCPCreateCommentInput) (*mcp.CallToolResult, notionMCPCreateCommentOutput, error) {
		result, output, err := createMCPComment(ctx, request, app, input)
		return result, output, mcpNamedRefusal(ctx, app, err, mcpPage(input.PageID))
	})
}

func authorizeMCPCommentPage(
	app core.App, authority mcpAuthority, pageID string, requirement permissionRequirement,
) (commentAuthorization, error) {
	authorization, err := authorizeCommentPage(app, authority.PrincipalID, pageID, requirement, "")
	if err != nil {
		if isPermissionDenied(err) {
			return commentAuthorization{}, mcpDenied("this account can't comment on that page, or can't open it")
		}
		return commentAuthorization{}, mcpCommentError(err)
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true,
		WorkspaceID: authorization.Page.Workspace.WorkspaceID,
	}, permissionWorkspaceRead)
	if err != nil || workspace.WorkspaceID != authorization.Page.Workspace.WorkspaceID {
		return commentAuthorization{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	if !mcpAuthorityReachesComment(app, authority, authorization) {
		return commentAuthorization{}, errMCPOutsideTokenPages
	}
	if err := mcpCommentTargetInTrash(app, authorization.Target, requirement); err != nil {
		return commentAuthorization{}, err
	}
	return authorization, nil
}

// mcpAuthorityReachesComment says whether a token narrowed to chosen pages
// reaches what a comment is on: the page, or a database's row under them.
func mcpAuthorityReachesComment(app core.App, authority mcpAuthority, authorization commentAuthorization) bool {
	return mcpAuthorityReachesPage(app, authority, authorization.Page.Page) ||
		authorization.Target.Kind == commentTargetDatabaseRow && mcpAuthorityReachesPageID(app, authority, authorization.Target.ID)
}

func authorizeMCPCommentTargetCurrent(
	app core.App,
	authority mcpAuthority,
	target nativeCommentTarget,
	requirement permissionRequirement,
) (commentAuthorization, error) {
	var authorization commentAuthorization
	var err error
	if target.Kind == commentTargetDatabaseRow {
		authorization, _, err = authorizeDatabaseRowCommentTarget(
			app, authority.PrincipalID, target.ID, requirement,
		)
	} else {
		authorization, err = authorizeCommentPage(
			app, authority.PrincipalID, target.ID, requirement, "",
		)
	}
	if err != nil {
		if isPermissionDenied(err) || errors.Is(err, errDatabaseRowPageNotFound) {
			return commentAuthorization{}, mcpDenied("this account can't comment on that item, or it is gone")
		}
		return commentAuthorization{}, mcpCommentError(err)
	}
	if authorization.Target != target {
		return commentAuthorization{}, mcpDenied("that discussion isn't on this page")
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true,
		WorkspaceID: authorization.Page.Workspace.WorkspaceID,
	}, permissionWorkspaceRead)
	if err != nil || workspace.WorkspaceID != authorization.Page.Workspace.WorkspaceID {
		return commentAuthorization{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	if !mcpAuthorityReachesComment(app, authority, authorization) {
		return commentAuthorization{}, errMCPOutsideTokenPages
	}
	if err := mcpCommentTargetInTrash(app, authorization.Target, requirement); err != nil {
		return commentAuthorization{}, err
	}
	return authorization, nil
}

func authorizeMCPCommentTarget(
	app core.App,
	authority mcpAuthority,
	pageID string,
	requirement permissionRequirement,
) (mcpCommentTargetAuthorization, error) {
	// The public API's IDs and a page's address name it as the tools' do (mcpLocalID).
	written := pageID
	pageID = mcpLocalID(app, strings.TrimSpace(pageID))
	if !validCommentIdentifier(pageID) {
		if mcpCommentNamesDatabase(app, authority, written) {
			return mcpCommentTargetAuthorization{}, mcpInvalid("%s", mcpCommentDatabaseRefusal)
		}
		return mcpCommentTargetAuthorization{}, mcpInvalid("page_id is a page ID as Leafen's tools give it")
	}
	// A database page takes comments as its database's row, as in the app.
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return mcpCommentTargetAuthorization{}, failedBecause(errMCPToolFailed, err)
	}
	target := nativePageCommentTarget(pageID)
	if page == nil || isDatabaseRowPageRecord(page) {
		rowID := pageID
		if page == nil {
			if identity, err := resolveNotionObjectIdentity(
				app, notionObjectIdentityRowPage, pageID,
			); err == nil {
				rowID = identity.InternalID
			} else if !errors.Is(err, errInvalidNotionObjectIdentity) {
				return mcpCommentTargetAuthorization{}, failedBecause(errMCPToolFailed, err)
			}
		}
		row, err := authorizeDatabaseRowPage(
			app, authority.PrincipalID, rowID, permissionWorkspaceRead,
		)
		if err != nil {
			if isPermissionDenied(err) || errors.Is(err, errDatabaseRowPageNotFound) {
				return mcpCommentTargetAuthorization{}, mcpCommentRefusal(app, authority, written)
			}
			return mcpCommentTargetAuthorization{}, failedBecause(errMCPToolFailed, err)
		}
		target = nativeCommentTarget{
			Kind: commentTargetDatabaseRow, ID: row.RowID, StoragePageID: row.ContainerPageID,
		}
	}
	authorization, err := authorizeMCPCommentTargetCurrent(app, authority, target, requirement)
	if err != nil {
		return mcpCommentTargetAuthorization{}, err
	}
	return mcpCommentTargetAuthorization{Authorization: authorization, PageID: pageID}, nil
}

func getMCPComments(
	ctx context.Context,
	app core.App,
	input notionMCPGetCommentsInput,
) (*mcp.CallToolResult, notionMCPGetCommentsOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPGetCommentsOutput{}, err
	}
	target, err := authorizeMCPCommentTarget(
		app, authority, input.PageID, permissionWorkspaceRead,
	)
	if err != nil {
		return nil, notionMCPGetCommentsOutput{}, err
	}
	records, err := listAllCommentRecordsForTarget(
		app, target.Authorization.Target, mcpCommentReadAuthorizer(authority, target.Authorization.Target),
	)
	if err != nil {
		return nil, notionMCPGetCommentsOutput{}, mcpCommentError(err)
	}
	// One discussion asked for by its ID is written from the start, or from a cursor into it.
	window := &mcpDiscussionWindow{after: strings.TrimSpace(input.StartCursor)}
	if strings.TrimSpace(input.DiscussionID) != "" {
		window.after, window.before = "", mcpCommentInternalID(app, input.Cursor)
	} else if strings.TrimSpace(input.Cursor) != "" {
		return nil, notionMCPGetCommentsOutput{}, mcpInvalid("cursor goes with the discussion_id whose next-cursor it is")
	}
	// A start_cursor left_out gave names more of the discussions it leaves
	// out, and lists none (mcp_tool_comments_left_out.go).
	leftOutFrom, leftOutOnly, err := mcpLeftOutCursor(input.StartCursor)
	if err != nil {
		return nil, notionMCPGetCommentsOutput{}, err
	}
	if leftOutOnly {
		window.after = ""
	}
	discussions, leftOut, err := notionMCPDiscussions(app, authority, target, records, input, window, leftOutFrom)
	if err != nil {
		return nil, notionMCPGetCommentsOutput{}, err
	}
	if leftOutOnly {
		discussions, window.cut = nil, false
	}
	text := window.text(discussions)
	if text == "" && !leftOutOnly {
		text = mcpNoDiscussions(input, window, leftOut)
	}
	return nil, notionMCPGetCommentsOutput{
		SuggestedEditsStatus: "available", Text: text, NextCursor: window.nextCursor(), LeftOut: leftOut,
	}, nil
}

func createMCPComment(
	ctx context.Context,
	_ *mcp.CallToolRequest,
	app core.App,
	input notionMCPCreateCommentInput,
) (*mcp.CallToolResult, notionMCPCreateCommentOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPCreateCommentOutput{}, err
	}
	selection := strings.TrimSpace(input.SelectionWithEllipsis)
	discussionInput := strings.TrimSpace(input.DiscussionID)
	replyInput := strings.TrimSpace(input.ReplyToCommentID)
	// One way of placing it, refused as Notion's refuses two (seen 2026-11-11).
	switch {
	case replyInput != "" && discussionInput != "":
		return nil, notionMCPCreateCommentOutput{}, mcpInvalid("%s", notionFaultOnlyOne("reply_to_comment_id", "discussion_id"))
	case replyInput != "" && selection != "":
		return nil, notionMCPCreateCommentOutput{}, mcpInvalid("%s", notionFaultOnlyOne("reply_to_comment_id", "selection_with_ellipsis"))
	case discussionInput != "" && selection != "":
		return nil, notionMCPCreateCommentOutput{}, mcpInvalid("%s", notionFaultOnlyOne("discussion_id", "selection_with_ellipsis"))
	case utf8.RuneCountInString(selection) > 4096:
		return nil, notionMCPCreateCommentOutput{}, mcpInvalid("selection_with_ellipsis has at most 4096 characters")
	case replyInput == "" && discussionInput == "" && strings.TrimSpace(input.PageID) == "":
		return nil, notionMCPCreateCommentOutput{}, mcpInvalid("page_id names the page to comment on; a reply names its discussion_id or reply_to_comment_id instead")
	}
	var target mcpCommentTargetAuthorization
	replyTo, replyNamed, replyKind, ownThread := replyInput, replyInput, "comment", false
	if discussionInput != "" {
		replyTo, replyNamed, replyKind = discussionInput, discussionInput, "discussion"
		// dropped read: reads an id only; unread, it goes on as written and is told as not found
		if _, _, id, err := parseMCPDiscussionID(app, authority, discussionInput); err == nil {
			replyTo = id
		}
		// A page's own discussion takes it as a thread of its own (comment_page_discussion.go).
		ownThread = mcpNamesPageDiscussion(app, authority, discussionInput)
	}
	if replyTo != "" {
		target, err = authorizeMCPReplyTarget(app, authority, replyTo, replyNamed, replyKind)
	} else {
		target, err = authorizeMCPCommentTarget(app, authority, input.PageID, permissionWorkspaceWrite)
	}
	if err != nil {
		return nil, notionMCPCreateCommentOutput{}, err
	}

	// Where it goes is read for it alone (mcp_tool_comment_place.go).
	blockID, parentID, quote := "", "", ""
	var quoteRange *mcpCommentQuoteRange
	switch {
	case replyTo != "":
		root, found, err := mcpCommentReplyRoot(app, authority, target.Authorization.Target, target.CommentID)
		if err != nil {
			return nil, notionMCPCreateCommentOutput{}, mcpCommentError(err)
		}
		if !found {
			return nil, notionMCPCreateCommentOutput{}, mcpReplyTargetMissing(replyNamed, replyKind)
		}
		blockID, parentID = root.BlockID, root.ID
		if ownThread {
			parentID = ""
		}
	case selection != "":
		// As given: spaces before or after its words count.
		blockID, quote, quoteRange, err = findMCPCommentSelectionBlockForTarget(
			app, target.Authorization.Target, input.SelectionWithEllipsis, mcpReaderCloses(app, authority),
			mcpSelectionPageOf(authority, target.Authorization.Page.Workspace),
		)
		if err != nil {
			return nil, notionMCPCreateCommentOutput{}, mcpCommentError(err)
		}
	}
	if onPage, err := mcpSubPageLineTarget(app, authority, target, blockID, parentID); err != nil {
		return nil, notionMCPCreateCommentOutput{}, mcpCommentError(err)
	} else if onPage != nil {
		target, blockID, quote, quoteRange = *onPage, "", "", nil
	}
	// Given the page alone, it starts a discussion of its own (mcp_tool_comment_place.go).
	said := &mcpMarkdownSaid{}
	body, err := mcpCommentBody(
		app, authority, target.Authorization.Page,
		input.Markdown, input.RichText, quote, quoteRange, said,
	)
	if err != nil {
		return nil, notionMCPCreateCommentOutput{}, mcpReasoned(err)
	}
	// Sent again with its key, the call answers with the comment it made (mcp_tool_idempotency.go).
	seed, keyed := mcpKeyedCallSeed(ctx, "notion-create-comment")
	commentID, requestID := mcpCommentMutationIDsOf(authority, seed)
	response, made, err := mcpCommentMadeBefore(app, authority.PrincipalID, requestID, keyed)
	if err == nil && !made {
		response, err = createConnectedComment(
			ctx, app, authority.PrincipalID, target.Authorization.Target,
			commentCreateInput{
				ID: commentID, RequestID: requestID, BlockID: blockID,
				ParentID: parentID, Body: body,
			},
			func(txApp core.App) (commentAuthorization, error) {
				return authorizeMCPCommentTargetCurrent(
					txApp, authority, target.Authorization.Target, permissionWorkspaceWrite,
				)
			},
		)
	}
	if err != nil {
		return nil, notionMCPCreateCommentOutput{}, mcpCommentError(err)
	}
	// A thread left on text marks that text, as a person's does.
	if persistence, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence); ok && quoteRange != nil && !response.Duplicate {
		if err := persistence.anchorCommentText(ctx, authority.PrincipalID, response.Comment, func(txApp core.App) (commentAuthorization, error) {
			return authorizeMCPCommentTargetCurrent(txApp, authority, target.Authorization.Target, permissionWorkspaceWrite)
		}); err != nil { // made, it says where (mcp_made_unfinished.go)
			return nil, notionMCPCreateCommentOutput{}, mcpCommentMadeUnfinished(app, response.Comment, err)
		}
	}
	// The discussion is named by its own ID, apart from its first
	// comment's, as Notion's create-comment gives it (seen 2026-11-13).
	rootID := response.Comment.ID
	if made {
		parentID = response.Comment.ParentID
	}
	if parentID != "" {
		rootID = parentID
	}
	return nil, notionMCPCreateCommentOutput{Result: notionMCPCreateCommentResult{
		Status: "success", ID: mcpCommentID(app, response.Comment.WorkspaceID, response.Comment.ID),
		DiscussionID: mcpDiscussionKey(app, response.Comment.WorkspaceID, rootID),
	}, Warnings: append(said.answer(), mcpUnnotifiedMentionWarnings(app, authority, mcpCommentPageOf(target), commentMentionedPeople(body))...)}, nil
}

func mcpCommentMutationIDs(authority mcpAuthority) (string, string) {
	return mcpCommentMutationIDsOf(authority, mcpCallSeed())
}

// mcpCommentMutationIDsOf are a new comment's ID and its request's, named by
// the call's seed.
func mcpCommentMutationIDsOf(authority mcpAuthority, seed string) (string, string) {
	digest := sha256.Sum256([]byte("leafen:mcp-comment:v1\x00" + authority.ConnectionID + "\x00" + seed))
	hexDigest := hex.EncodeToString(digest[:])
	// A new comment's ID is a UUID, as the screen's (newId) and Notion's are.
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(hexDigest)).String(), "mcp-comment-request-" + hexDigest
}

func mcpCommentError(err error) error {
	switch {
	case err == nil:
		return nil
	case isPermissionDenied(err):
		return mcpDenied("this account can't comment there")
	case errors.Is(err, errCommentInvalid), errors.Is(err, errCommentParentScope),
		errors.Is(err, errCommentBlockScope):
		return fmt.Errorf("%w: %s", errMCPToolInvalid, notionCommentRefusalReason(err))
	case errors.Is(err, errCommentNotFound):
		return mcpInvalid("that comment or discussion is gone: notion-get-comments lists what is there")
	default:
		return mcpReasoned(err)
	}
}
