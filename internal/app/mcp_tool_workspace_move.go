package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// leafen_workspace_move lets an agent of a workspace's owner follow moving
// one workspace between Leafen servers (workspace_move_out.go,
// workspace_move_in.go) from either side: the workspace's people and what it
// holds, a move it sends or one it takes in, with the counts to compare. It
// never carries the move code, which the person puts in the screens
// themselves, nor pairs people or starts a move: Leafen copies, the agent
// guides.

type leafenMCPWorkspaceMoveInput struct {
	WorkspaceID string `json:"workspace_id,omitempty" jsonschema:"The workspace; may be left out when the connection reaches one"`
	List        string `json:"list,omitempty" jsonschema:"people to list the workspace's people, a window at a time; left out, the answer counts them by role"`
	StartCursor string `json:"start_cursor,omitempty" jsonschema:"With list, the next_cursor of the last answer, to go on from there"`
}

// leafenMCPWorkspaceMoveOutput counts the workspace's people by role, and
// lists them only with list people (mcp_answer_lists.go).
type leafenMCPWorkspaceMoveOutput struct {
	WorkspaceID  string                `json:"workspace_id"`
	Release      string                `json:"release"`
	PeopleTotal  int                   `json:"people_total"`
	PeopleByRole []mcpAnswerGroup      `json:"people_by_role"`
	People       []workspaceMovePerson `json:"people,omitempty"`
	NextCursor   string                `json:"next_cursor,omitempty"`
	Holds        workspaceMoveCounts   `json:"holds"`
	// PrivatePages names whose private pages the owner doesn't open, and how
	// many each: a person matched takes theirs along, one not matched leaves
	// them here (workspace_move_kept_pages.go).
	PrivatePages []workspaceMoveKeptPages `json:"private_pages"`
	// Waits is what goes on in the workspace now, which a move waits for
	// (workspace_move_wait.go).
	Waits []workspaceMoveWait `json:"waits,omitempty"`
	// Public is what the workspace has open to the web here, which arrives
	// closed on the new server (workspace_move_public.go).
	Public       *workspaceMovePublic   `json:"public,omitempty"`
	Sending      workspaceMoveOutStatus `json:"sending"`
	Receiving    workspaceMoveInStatus  `json:"receiving"`
	Instructions string                 `json:"instructions"`
}

// leafenMCPWorkspaceMoveInstructions guide a workspace's move, the screens
// named in the person's words (mcp_screen_names.go).
func leafenMCPWorkspaceMoveInstructions(language string) string {
	return "A workspace moves to a Leafen server that people already use, of this version or newer, into an empty workspace there. " +
		"The person makes that empty workspace on the new server, and invites the people they share this one with to it (Settings, People) before pasting the code: " +
		"only those who have joined there can be matched, so say this first. They open its " + mcpScreen(language, "settings", "general", "workspaceMove", "workspaceMoveIn") +
		", and pastes the code into this workspace's " + mcpScreen(language, "workspaceMoveOut") + " themselves: never ask for the code in the chat. " +
		"The screen offers each person here the account there with the same email, and the person moving it the account that made the code; it names who isn't matched and " +
		"what they leave behind, reads the accounts again once someone has joined, and asks once before the move starts. Someone not matched is added by name and email, to be matched under " +
		mcpScreen(language, "settings", "import") + " once they have an account there. Left to do: matching the rest with the person, and that to them. " +
		"A guest (people role 'guest', someone pages here are shared with who isn't a member) matched stays a guest there with those pages; one not matched " +
		"keeps them by their email there, and comes in as a guest once an account there proves that address. " +
		"A move begins once what goes on in the workspace is done: at sending.step 'wait' it waits for sending.waits (imports, copies, moves, uploads, automations, " +
		"with how far they are), the workspace accepts changes as before, it begins by itself, and DELETE on its move-out cancels it; sending.errorCode '" + errorCodeWorkspaceMoveWaited + "' is one that " +
		"waited a day in vain for what waits names. Left to do then: finishing or canceling that work with the person, and starting again. " +
		"From the start of the move the workspace accepts no changes here. Its pages, files, comments, mentions, who made what and its pages' edit history go, " +
		"with the IDs they have here, and with each person what they set for themselves: the notifications they chose for pages and databases, their favorites, sidebar, My tasks and profile — of someone not matched " +
		"once they are; what is in people's inboxes stays here, where they can still read it. private_pages names whose private pages the person doesn't open, and how many: those of someone matched go to " +
		"their account there, those of someone not matched stay here, where they still open them. Left to do before the move: which go and which stay, " +
		"said to the person. public counts what the workspace has open to the web: links are pages with a web link, sites pages published as one, forms those anyone with their link may answer. " +
		"All of it arrives closed on the new server, a form open to the workspace's members alone, to be opened again there. Until then the pages and sites still open here; a form takes no responses here from the start of the move, " +
		"and once it has moved its address says so, with its new address while it is open to the web there. Left to do: saying before the move how many there are and that they are opened again by hand, and after it, " +
		"on the new server, each that receiving.moved names. A server the workspace was moved or imported to before refuses it, " +
		"and a code made on this same server is refused when it is checked, since the workspace is already here. sending.report has the counts on both " +
		"sides once it has moved; only with compared did both servers count what went, and a count smaller there, or leftOut, is what isn't there: say it. " +
		"Without compared, say that the counts couldn't be compared, never that everything is there. sending.errorCode '" + errorCodeWorkspaceMoveIncomplete + "' is a move " +
		"that stopped as less arrived than went, sending.report saying how much of what; everything is still here, taking changes. sending.step 'unheard' means the new server hasn't answered since sending.unheardSince and may have the workspace " +
		"already: the person opens it, looks, and says where the workspace is in this workspace's settings; 'apart' means it is on both servers and each " +
		"took changes, sending.apart naming the pages, for the person to choose where it goes on. Neither deletes anything. On the new server, receiving.state 'importing' with jobStatus 'completed' means the workspace has moved in, with its counts; " +
		"'failed' means it did not. The workspace stays here, read-only; deleting it is the person's own decision."
}

func registerMCPWorkspaceMoveTool(server *mcp.Server, app core.App) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "leafen_workspace_move", Title: "Follow a workspace move",
		// It only reads, whatever its name says (clients may ask before tools named for moving).
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "For a workspace's owner: its people, what it holds, and a move to or from another Leafen server, " +
			"with what each side counted, to guide the person through moving the workspace.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input leafenMCPWorkspaceMoveInput) (*mcp.CallToolResult, leafenMCPWorkspaceMoveOutput, error) {
		authority, err := mcpAuthorityFromContext(ctx)
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{WorkspaceID: input.WorkspaceID, AllowImplicit: true}, permissionWorkspaceOwner)
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		listing, err := mcpAnswerListingOf(input.List, input.StartCursor, "people")
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		people, err := workspaceMovePeopleOf(app, workspace)
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		window := mcpAnswerWindowOf(listing, "people", people)
		holds, err := countWorkspaceMoveContents(app, workspace.WorkspaceID, nil)
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		stays, err := workspaceMoveKeptPagesOf(app, workspace)
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		waits, err := workspaceMoveWaitsOf(app, workspace.WorkspaceID)
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		public, err := workspaceMovePublicOf(app, workspace.WorkspaceID)
		if err != nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, err
		}
		output := leafenMCPWorkspaceMoveOutput{
			WorkspaceID: workspace.WorkspaceID, Release: ReleaseVersion(), PeopleTotal: len(people),
			PeopleByRole: mcpAnswerGroupsOf(people, func(person workspaceMovePerson) string { return person.Role }, nil),
			People:       window.Items, NextCursor: window.NextCursor,
			Holds: holds, PrivatePages: stays, Waits: waits, Public: public,
			Sending: readWorkspaceMoveOut(app, workspace.WorkspaceID), Instructions: leafenMCPWorkspaceMoveInstructions(mcpScreenLanguage(app, authority.owner())),
		}
		jobs, ok := app.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner)
		if !ok || jobs == nil {
			return nil, leafenMCPWorkspaceMoveOutput{}, errMCPToolFailed
		}
		in := workspaceMoveInOf(app, jobs)
		in.mu.Lock()
		slot := in.current(workspace.WorkspaceID)
		in.mu.Unlock()
		output.Receiving = in.project(app, workspace.PrincipalID, workspace.WorkspaceID, slot)
		output.Receiving.Code = ""
		output.Sending.Release = "" // said once, above
		if listing.List != "" {
			output.Instructions = window.said() + " " + output.Instructions
		}
		return nil, output, nil
	})
}
