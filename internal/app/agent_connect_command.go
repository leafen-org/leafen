package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/countwords"
)

// `leafen connect` connects an agent on the server's own computer to Leafen
// with no browser and no Leafen page (an agent's own connection is allowed
// inside the conversation). Whoever runs the server's
// program on its data folder reaches everything in it already, as `leafen
// account` says; the person's yes is still asked in the conversation first.
// Run without --approved, it says the one question for the agent to put to
// its person in their words, the rest left as Leafen's defaults (2026-11-19:
// an agent asked about folders, the instruction file and narrowing with it,
// in its own developer's words, and its person had to ask what it meant),
// and what to run on their yes; only then does the agent run it again with
// --approved, which makes an MCP token as the token page makes one. For
// Claude Code, Leafen hands the key to it without the agent seeing it
// (agent_connect_claude_code.go); another program gets the key, shown once
// here and again to its person on the token's page. A program that connects
// by MCP's standard sign-in on its own (a chat app's connector) still asks in
// the browser, as that standard has it. The run without --approved takes
// nothing but the name — and the key's life, which its question says —, so
// it changes no settings: --add-to and --approved
// come only with the person's yes, and in the first run the person is asked
// before any connect runs at all (agent_connect_first_run.go).

// How long connect waits for the account's workspaces to be listed.
const agentConnectSettleWait = 10 * time.Second

// agentConnectPlan is what a connection would be: an agent connection for
// whom, under which name — its person's own rights in all their workspaces
// (connection_person_rights.go) — and the question its person answers.
type agentConnectPlan struct {
	OwnerID    string
	Name       string
	Workspaces []storedBootstrapWorkspace
	// The address the command's outputs name for the server, and the one
	// given with --url, which the command to run next names again
	// (agent_connect_container_address.go).
	Origin, URL string
	Ask         personAsk
	// Whether the command named the account, which the command to run next
	// names again (agentConnectArgs).
	NamedAccount bool
	// The names Leafen's entry may take in the agent's settings, beside any
	// there already (agentEntryNames), and what one held there must reach to
	// be kept instead (agent_connect_reuse.go).
	EntryNames []string
	Reach      agentEntryReach
	// Lifetime is how long its key lasts, as --expires-in chose it ("": a
	// year; "never": until its person disconnects it), which the question
	// says and the command to run next names again (mcp_token_lifetime.go).
	Lifetime string
}

func connectCommand(pb *pocketbase.PocketBase) *cobra.Command {
	var name, email, account, address, lifetime string
	// Flags of a command run before a connection reached all its person's
	// workspaces with their rights, taken and left aside.
	var scope, defaultWorkspace string
	var workspaces []string
	var approved, asJSON, keepEntry bool
	way := agentConnectWay{}
	command := &cobra.Command{
		Use:   "connect",
		Short: "Connect an agent on this computer to Leafen, once its person says yes in the conversation",
		Long: "Connects the agent named with --name to Leafen's MCP for the server's first administrator (or the account with --email " +
			"or --account), in all of that account's workspaces, with everything the account may do. First " + agentConnectFirstRun() + ". Only once they say yes, run it again with --approved: it " +
			"makes the connection, whose key lasts a year unless --expires-in chooses 7d, 30d, 90d, 180d or never (no expiry: it works " +
			"until its person disconnects it), within what the account's organizations allow. With --approved, Claude Code adds --add-to claude-code: Leafen adds itself to Claude Code's " +
			"settings, for every folder (--this-folder: the folder it runs in alone), and the key never shows. Where Claude Code " +
			"isn't, as in Docker, this command (and setup status, in the first run) gives instead one line to run where Claude Code " +
			"runs, as it is given: it keeps an entry at this Leafen that works already — its key taking the life the question said, its " +
			"header sent to this command's --approved --keep-entry —, else hands Claude Code the entry " +
			"--claude-code-json prints alone under the first free name of Leafen's entry below — … mcp add-json --scope user \"$N\" " +
			"\"$(docker compose exec -T leafen leafen connect --name 'Claude Code' --approved --claude-code-json)\"; in a container that " +
			"can't tell the port its host publishes it on, with no public address, the entry names the address on its network an administrator " +
			"opened Leafen at, else --url gives the address Leafen is opened at. Leafen's entry " +
			"is named leafen-<server name>-<server code>, or, beside an entry of that name there already (another person's, an earlier " +
			"one), leafen-<server name>-<server code>-<the account's first name in plain letters>: nothing here removes or overwrites one, and one at " +
			"this Leafen that works as the account already is kept instead. Leafen lists the connection by the agent's name and this computer. Another program gets the MCP " +
			"address and its key, once, with the lines to add them. Works while the " +
			"server runs.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !mcpTokenLifetimeKnown(lifetime) {
				return errors.New("give --expires-in as 7d, 30d, 90d, 180d, 1y or never (no expiry), or leave it out for a year")
			}
			plan, err := planAgentConnection(pb, name, email, account)
			if err != nil {
				return err
			}
			if lifetime != "" {
				plan.Lifetime = lifetime
				plan.Ask = agentConnectAsk(pb, plan)
			}
			reaches, err := placeAgentConnection(pb, &plan, address)
			if err != nil {
				return err
			}
			// Beside what the command prints, so an entry it prints alone stays whole.
			if reaches != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), reaches)
			}
			if err := way.check(); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch {
			case !approved:
				return writeAgentConnectAsk(out, pb, plan, way, asJSON)
			case keepEntry:
				return keepAgentEntry(out, cmd.InOrStdin(), pb, plan, asJSON)
			case way.ClaudeCodeJSON:
				return printClaudeCodeEntry(out, cmd.ErrOrStderr(), pb, plan, way)
			case way.AddTo == agentAddToClaudeCode:
				return connectClaudeCode(out, pb, plan, way, asJSON)
			}
			return connectAgent(out, pb, plan, asJSON)
		},
	}
	command.Flags().StringVar(&name, "name", "", "the agent's name, as its person will see it in Leafen (such as \"Claude Code\")")
	command.Flags().StringVar(&email, "email", "", "the account's email, when it isn't the server's first administrator")
	command.Flags().StringVar(&account, "account", "", "the account's ID, when it isn't the server's first administrator")
	command.Flags().StringVar(&scope, "scope", "", "")
	command.Flags().StringArrayVar(&workspaces, "workspace", nil, "")
	command.Flags().StringVar(&defaultWorkspace, "default-workspace", "", "")
	for _, kept := range []string{"scope", "workspace", "default-workspace"} {
		_ = command.Flags().MarkDeprecated(kept, "an agent connection reaches all of the account's workspaces with everything it may do")
	}
	command.Flags().StringVar(&lifetime, "expires-in", "",
		"how long its key lasts: 7d, 30d, 90d, 180d, 1y (when left out) or never — no expiry, until its person disconnects it in Leafen")
	command.Flags().StringVar(&address, "url", "",
		"the address Leafen is opened at, for the agent to reach it by (needed in a container that can't tell the port its host publishes)")
	command.Flags().BoolVar(&approved, "approved", false, "the person said yes in the conversation to the question this command asked")
	command.Flags().BoolVar(&asJSON, "json", false, "print the question, or the connection, as JSON")
	command.Flags().StringVar(&way.AddTo, "add-to", "", "claude-code: add Leafen to Claude Code's settings here, so the key never shows")
	command.Flags().BoolVar(&way.ThisFolder, "this-folder", false, "with --add-to claude-code, for the folder it runs in alone, not every folder")
	command.Flags().BoolVar(&keepEntry, "keep-entry", false, "with --approved, keep the connection whose header (Authorization: Bearer …) "+
		"comes on standard input — one the agent's settings hold that works already — rather than make one; its key takes the life "+
		"the question said")
	command.Flags().BoolVar(&way.ClaudeCodeJSON, "claude-code-json", false,
		"print only Leafen's entry, key inside, for the line this command gives where Claude Code isn't (as with Docker) to hand on")
	_ = command.MarkFlagRequired("name")
	command.MarkFlagsMutuallyExclusive("email", "account")
	command.MarkFlagsMutuallyExclusive("claude-code-json", "add-to")
	command.MarkFlagsMutuallyExclusive("claude-code-json", "json")
	command.MarkFlagsMutuallyExclusive("keep-entry", "claude-code-json")
	command.MarkFlagsMutuallyExclusive("keep-entry", "add-to")
	return command
}

// planAgentConnection reads what the command asks for.
// errAgentConnectNoWorkspace is an account with no workspace for an agent to reach.
var errAgentConnectNoWorkspace = errors.New("the account has no workspace yet; make one in Leafen first")

func planAgentConnection(app core.App, name, email, account string) (agentConnectPlan, error) {
	plan := agentConnectPlan{Name: strings.TrimSpace(name)}
	if plan.Name == "" || utf8.RuneCountInString(plan.Name) > 255 || strings.ContainsFunc(plan.Name, unicode.IsControl) {
		return plan, errors.New("give the agent's name with --name, on one line and at most 255 characters")
	}
	if strings.TrimSpace(email) != "" || strings.TrimSpace(account) != "" {
		user, err := accountForCommand(app, email, "", account)
		if err != nil {
			return plan, err
		}
		plan.OwnerID, plan.NamedAccount = user.Id, true
	} else if plan.OwnerID = setupOwner(app, readSetupState(app.DataDir())); plan.OwnerID == "" {
		return plan, errors.New("this server isn't set up yet: run `" + leafenCommand("setup status") + "` for the first run, or name an account with --email")
	}
	// The list as the person's own start reads it, once the jobs touching
	// them are done (bootstrap_visibility_readiness.go) — a workspace just
	// made is in it. A command has no request that settles them first.
	settled, settleErr := settleBootstrapVisibilityProjectionForWithin(
		context.Background(), app, plan.OwnerID, agentConnectSettleWait,
	)
	// An app's workspace and one an import is staging in are the app's and
	// the import's, as the consent screen sets them apart: the rest are
	// what a key for all of them names (userKeyPersonWorkspaces).
	own, err := userKeyChoosableWorkspaces(app, plan.OwnerID)
	if err != nil {
		return plan, err
	}
	if len(own) == 0 && (settleErr != nil || !settled) {
		return plan, errors.New("the account's workspaces are still being listed; run this again in a minute")
	}
	plan.Workspaces = own
	if len(plan.Workspaces) == 0 {
		if err := agentConnectNothingToReach(app, plan.OwnerID); err != nil {
			return plan, err
		}
	}
	plan.Ask = agentConnectAsk(app, plan)
	plan.EntryNames = agentEntryNamesHere(app, plan.OwnerID)
	plan.Reach = agentEntryReachHere(app, plan.OwnerID)
	return plan, nil
}

var (
	agentConnectAskQuestion = mcpWords{"리펜에 에이전트 “%s”를 연결할까요? (계정: %s)", "Connect the agent “%s” to Leafen? (account: %s)"}
	// What an agent connection may do: everything its person may, in all
	// their workspaces (connection_person_rights.go).
	agentConnectAskDoes = mcpWords{"내 이름으로, 내가 리펜에서 할 수 있는 모든 일을 내 모든 워크스페이스에서 할 수 있습니다.", "It works as you, and may do everything you can in Leafen, in all your workspaces."}
	// What one may do for a person who is only a guest where it reaches
	// (agentConnectGuestOnly): the pages shared with them, as far as they may.
	agentConnectAskDoesGuest = mcpWords{"게스트인 내 이름으로, 나에게 공유된 페이지에서만 내가 할 수 있는 만큼 읽고 편집할 수 있습니다.", "It works as you, a guest: only on the pages shared with you, reading and editing as far as you may there."}
	// One for a person in no workspace, whom the drive and the messenger answer (agentConnectNothingToReach).
	agentConnectAskDoesNoWorkspace = mcpWords{"내 이름으로, 내가 리펜에서 할 수 있는 모든 일을 할 수 있습니다.", "It works as you, and may do everything you can in Leafen."}
	// One its person keeps to pages they chose (mcp_connection_given_pages.go).
	agentConnectAskDoesPages = mcpWords{"내 이름으로, 내가 선택한 페이지 %d개와 그 하위 페이지에서만 내가 할 수 있는 만큼 읽고 편집할 수 있습니다.",
		"It works as you, only on the %d pages you chose and the pages under them, reading and editing as far as you may there."}
	// Its key's end, as the key's life sets it (mcp_token_lifetime.go), and where it is ended sooner.
	agentConnectAskLasts = mcpWords{"%s까지, 또는 그 전에 리펜의 %s에서 끊을 때까지 이어집니다.", "It stays connected until %s, unless you disconnect it sooner in Leafen’s %s."}
	// A key of no end lasts until it is disconnected there.
	agentConnectAskLastsAlways = mcpWords{"만료 없이, 리펜의 %s에서 끊을 때까지 이어집니다.", "It has no expiry: it stays connected until you disconnect it in Leafen’s %s."}
	// The settings list where a person sees and disconnects their agents.
	agentConnectConnectedScreen = []string{"settings", "agents", "agentsConnected"}
)

// agentConnectAsk is the question for the person, in their language: which
// agent, as whom, what it may do, and for how long.
func agentConnectAsk(app core.App, plan agentConnectPlan) personAsk {
	language, err := serverTextLanguage(app, plan.OwnerID, nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	account := plan.OwnerID
	// dropped read: a name only; unread, the account goes by its id
	if user, err := app.FindRecordById("users", plan.OwnerID); err == nil {
		account = firstNonempty(accountNameFor(user, true), plan.OwnerID)
	}
	workspaceIDs := make([]string, 0, len(plan.Workspaces))
	for _, workspace := range plan.Workspaces {
		workspaceIDs = append(workspaceIDs, workspace.ID)
	}
	return personAsk{Question: fmt.Sprintf(agentConnectAskQuestion.in(language), plan.Name, appOneLine(account, 80)),
		Effect: agentConnectEffect(context.Background(), app,
			mcpDevicePlan{OwnerID: plan.OwnerID, WorkspaceIDs: workspaceIDs, Lifetime: plan.Lifetime}, language), Language: language}
}

// agentConnectEffect is what allowing an agent's connection gives, in the
// person's language: everything they may, in all their workspaces — for one
// who is only a guest there, the pages shared with them —, until its
// key ends — its life from now, within its organizations' days — or they
// disconnect it on their own screen, named in its words; then, where the
// messenger answers, what it does there unasked (agentConnectMessengerLine).
// Every way an agent asks to connect asks with it (2026-11-23: an agent's
// request from another computer said "Leafen's %s", its screen left out);
// its end is the one the connection's row then shows (2026-12-02: the ask
// said it lasted until disconnected while the key ended in a year).
func agentConnectEffect(ctx context.Context, app core.App, plan mcpDevicePlan, language string) string {
	ownerID, workspaceIDs, lifetime := plan.OwnerID, plan.WorkspaceIDs, plan.Lifetime
	disconnect := mcpScreen(mcpScreenLanguage(app, ownerID), agentConnectConnectedScreen...)
	now := time.Now()
	ends, err := mcpTokenExpiry(app, workspaceIDs, now.UnixMilli(), lifetime)
	// dropped read: the day only; unread, the default life's is said
	if err != nil {
		ends = personalAccessTokenLifetimes[mcpTokenDefaultLifetime](now).UnixMilli()
	}
	does := agentConnectAskDoes
	if kept := len(plan.PageIDs); kept > 0 {
		// What it does in the messenger isn't said: one kept to pages has none of it.
		return countwords.Sprintf(agentConnectAskDoesPages.in(language), kept) + " " + agentConnectLasts(app, ownerID, ends, disconnect, language)
	}
	// dropped read: words only; unread, the whole reach is said, the wider side
	if guestOnly, err := agentConnectGuestOnly(app, ownerID, workspaceIDs); err == nil && guestOnly {
		does = agentConnectAskDoesGuest
	} else if len(workspaceIDs) == 0 {
		does = agentConnectAskDoesNoWorkspace
	}
	effect := does.in(language) + " " + agentConnectLasts(app, ownerID, ends, disconnect, language)
	if messenger := agentConnectMessengerLine(ctx, language); messenger != "" {
		effect += " " + messenger
	}
	return effect
}

// agentConnectLasts is until when it stays connected: its key's end, none
// for one without, or until its person disconnects it on their screen.
func agentConnectLasts(app core.App, ownerID string, ends int64, disconnect, language string) string {
	if ends == 0 {
		return fmt.Sprintf(agentConnectAskLastsAlways.in(language), disconnect)
	}
	return fmt.Sprintf(agentConnectAskLasts.in(language), mcpKeyEndDate(time.UnixMilli(ends).In(accountLocation(app, ownerID)), language), disconnect)
}

// writeAgentConnectAsk tells the agent to ask its person the one question,
// in their words, and what to run on their yes — or, for Claude Code here
// holding a connection to this Leafen that works already, that nothing is
// asked or made (agent_connect_reuse.go).
func writeAgentConnectAsk(out io.Writer, app core.App, plan agentConnectPlan, way agentConnectWay, asJSON bool) error {
	if kept := keptClaudeCodeEntry(plan, way); kept != "" {
		return writeAgentEntryKept(out, app, plan, kept, "", asJSON)
	}
	words := plan.Ask.Question + " " + plan.Ask.Effect
	message := "Left to do before connecting: one question to your person in this conversation, in their language, carrying all " +
		"that this says: “" + words + "” Nothing else goes with it: every folder is Leafen's default, not a choice to offer or explain " +
		"unless they ask (then --this-folder for Claude Code). The answer is theirs " +
		"alone. Only on their yes: " + agentConnectNext(plan, way) + " On a no, nothing more."
	if asJSON {
		return json.NewEncoder(out).Encode(map[string]any{"status": "ask_person", "ask": plan.Ask, "message": message})
	}
	_, err := fmt.Fprintln(out, message)
	return err
}

// agentConnectOrigin is the address an agent on this computer reaches the
// running server at, as the server last said it; else its public one.
func agentConnectOrigin(app core.App) string {
	if here := strings.TrimRight(readSetupState(app.DataDir()).Facts.Here, "/"); here != "" {
		return here
	}
	return configuredPublicOrigin()
}

// agentConnection is a connection made: its ID, the server's address, its
// MCP address and key, and its workspaces.
type agentConnection struct {
	ID, Origin, Address, Key string
	WorkspaceIDs             []string
}

// noteCommandTunnelChoice has the command's own process read the way out
// chosen in the settings, as the server does at its start, so the lines it
// gives name the server's own address (agent_facing_address.go).
func noteCommandTunnelChoice(app core.App) {
	if serverTunnelChosen.Load() == nil {
		// dropped read: notes a choice for the start line only; unread, none is noted
		if settings, err := loadServerTunnelSettings(app); err == nil {
			noteChosenTunnelSettings(settings)
		}
	}
}

// makeAgentConnection makes the connection the person said yes to, listed
// in Leafen under listName (agentConnectionListName; plan.Name when "").
func makeAgentConnection(app core.App, plan agentConnectPlan, listName string) (agentConnection, error) {
	noteCommandTunnelChoice(app)
	origin := plan.Origin
	if origin == "" {
		origin = agentConnectOrigin(app)
	}
	if origin == "" {
		return agentConnection{}, errors.New(setupNoServer(app.DataDir()))
	}
	secret, err := mcpOAuthSecret(app)
	if err != nil {
		return agentConnection{}, err
	}
	input := mcpConnectionInput{RequestID: "command:" + security.RandomString(15), ClientName: firstNonempty(listName, plan.Name),
		ExpiresIn: plan.Lifetime}
	requestHash, err := mcpManualCompletionRequestHash(input)
	if err != nil {
		return agentConnection{}, err
	}
	result := completeManualMCPConnection(app, plan.OwnerID, input, requestHash, origin+mcpRoutePath, secret)
	var policyDenial userKeyPolicyError
	switch {
	case errors.As(result.err, &policyDenial):
		return agentConnection{}, fmt.Errorf("the organization doesn't allow this connection: %s", policyDenial.reason)
	case errors.Is(result.err, errMCPClientNotApproved):
		return agentConnection{}, errors.New("an administrator of the workspaces' organization has to approve agents connected by hand first")
	case errors.Is(result.err, errMCPConnectionCapacity):
		return agentConnection{}, errors.New("the account has as many agent connections as it may; its person disconnects one they no " +
			"longer use in Leafen's " + mcpScreen("", agentConnectConnectedScreen...) + " first")
	case errors.Is(result.err, errMCPPublicDestinationHTTPSRequired):
		return agentConnection{}, errors.New("agents connect to a public server address only over HTTPS; open Leafen on this computer " +
			"and run this again")
	case result.err != nil:
		return agentConnection{}, result.err
	}
	_, key, err := parseMCPConnectionURI(result.response.ConnectionURI, true)
	if err != nil {
		return agentConnection{}, err
	}
	return agentConnection{ID: result.response.ID, Origin: origin, Address: origin + nativeMCPPath, Key: key,
		WorkspaceIDs: result.response.WorkspaceIDs}, nil
}

// connectAgent makes the connection the person said yes to and says how
// to add it, with its key.
func connectAgent(out io.Writer, app core.App, plan agentConnectPlan, asJSON bool) error {
	made, err := makeAgentConnection(app, plan, agentConnectionListName(plan.Name, ""))
	if err != nil {
		return err
	}
	start := agentStartNext(app, plan.OwnerID, made.WorkspaceIDs)
	if asJSON {
		return json.NewEncoder(out).Encode(map[string]any{"status": "connected", "connectionId": made.ID, "name": plan.Name,
			"workspaceIds": made.WorkspaceIDs, "mcpUrl": made.Address, "key": made.Key,
			"instructionLines": agentInstructionLines(agentFacingOrigin(made.Origin)), "instructionLinesAsk": agentCommandLinesAsk,
			"next": strings.Join(start, "\n")})
	}
	lines := append([]string{
		fmt.Sprintf("Connected “%s” to Leafen. Add Leafen's MCP to your program with this key; it is shown once here (its person sees it "+
			"again on the token's page in Leafen's settings), so don't repeat it in the conversation.", plan.Name),
	}, mcpAddLines(plan.EntryNames, made.Address, made.Key)...)
	lines = append(lines, agentCommandLinesAsk, agentInstructionLines(agentFacingOrigin(made.Origin)))
	lines = append(lines, start...)
	_, err = fmt.Fprintln(out, strings.Join(lines, "\n"))
	return err
}

// agentCommandLinesAsk is where the lines `leafen connect` gives go, for an
// agent whose program it doesn't name: the person chooses
// (agent_instruction_lines_ask.go), in the instruction file the agent itself
// reads, which it knows (agentOwnInstructionFile).
var agentCommandLinesAsk = agentInstructionLinesAsk(agentOwnInstructionFile, agentOwnInstructionFileHere)

// mcpAddLines say how a program adds Leafen's MCP at address with key, under
// the first of names it holds no server under (agent_connect_alongside.go).
func mcpAddLines(names []string, address, key string) []string {
	return []string{
		"MCP address: " + address,
		"Key: " + key,
		fmt.Sprintf("Claude Code: claude mcp add --transport http --scope user %s %s --header \"Authorization: Bearer %s\"", names[0], address, key),
		fmt.Sprintf("Cursor (~/.cursor/mcp.json, under mcpServers): \"%s\": {\"url\": \"%s\", \"headers\": {\"Authorization\": \"Bearer %s\"}}",
			names[0], address, key),
		"Another program: an HTTP MCP server at that address with the header Authorization: Bearer <the key>.",
		agentKeyOneComputer,
		agentEntryBesideLine(names),
	}
}

// mcpAddLinesNamingKey are mcpAddLines with the key named by the answer's
// field that holds it, never written out: an answer whose access_token holds
// the key gave it in its words three times besides (2026-11-29), each a copy
// an agent may repeat into a conversation or a log.
func mcpAddLinesNamingKey(names []string, address, field string) []string {
	lines := []string{}
	for _, line := range mcpAddLines(names, address, "<"+field+">") {
		if !strings.HasPrefix(line, "Key: ") {
			lines = append(lines, line)
		}
	}
	return lines
}

// agentKeyOneComputer says where a printed key goes: an agent connection
// belongs to one computer, and a folder several computers open keeps only a
// narrowed MCP token (connection_kind_ways.go; MCP.md says the same).
const agentKeyOneComputer = "This key belongs to this computer: keep it in this computer's own settings or keychain, never in a " +
	"folder several computers open (a NAS's shared folder, a synced one), which keeps in its own settings only Leafen's address " +
	"and, if it needs a key, a narrowed MCP token for one workspace and the tools it uses: a folder copied or passed on whole " +
	"takes the keys inside it along."
