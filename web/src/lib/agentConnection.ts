// What the settings' "Agents" section gives a person to connect an agent to
// Leafen: for each agent the
// easiest way the web can offer, written for this server's address. An
// address the internet reaches takes agents only over HTTPS; one only this
// computer reaches connects only this computer's agents.

import { i18next } from "@/i18n";
import { hostReach, outsideAddress } from "./addressReach";
import { claudeConnectorBlockingPort } from "./claudeConnector";
import { joinSentences } from "./sentenceGap";
import { unitsLeft } from "@/lib/serverClock";

export { agentEntryNames } from "./agentEntryNames";

export type AgentServerAddress = {
  origin: string;
  /** The Leafen-native MCP endpoint, which tells agents how to use Leafen. */
  mcpUrl: string;
  /** Why commands aren't given (https) or what limits them (local). */
  limit: "" | "https-required" | "local";
  /** Whether an agent on the internet (ChatGPT, Claude on the web) reaches it. */
  outside: boolean;
};

export const NATIVE_MCP_PATH = "/api/leafen/mcp";

export function agentServerAddress(origin: string): AgentServerAddress {
  let parsed: URL;
  try {
    parsed = new URL(origin);
  } catch {
    return { origin, mcpUrl: "", limit: "https-required", outside: false };
  }
  const base = parsed.origin;
  // This computer's and its network's hosts are lib/addressReach.ts's, as is outside.
  const reach = hostReach(parsed.hostname);
  const limit = parsed.protocol !== "https:" && !reach ? "https-required" : reach === "loopback" ? "local" : "";
  return { origin: base, mcpUrl: limit === "https-required" ? "" : base + NATIVE_MCP_PATH, limit, outside: outsideAddress(base) };
}

/**
 * The address the agents' screen gives agents (AgentConnect): the server's
 * public address where agents take it, else the address this page opened
 * Leafen at. A public address that isn't encrypted takes no agent, while the
 * page's own may — localhost on the server's computer, an address of its
 * network — so it never hides that one: the screen gives the page's address,
 * and names the unencrypted public one (unencryptedPublic) only for agents
 * elsewhere. Where neither takes agents, the public address is the one named.
 */
export function agentConnectAddress(publicAddress: string, pageOrigin: string): AgentServerAddress & { unencryptedPublic: string } {
  const published = publicAddress ? agentServerAddress(publicAddress) : null;
  if (published && published.limit !== "https-required") return { ...published, unencryptedPublic: "" };
  const here = agentServerAddress(pageOrigin);
  if (!published) return { ...here, unencryptedPublic: "" };
  if (here.limit === "https-required") return { ...published, unencryptedPublic: "" };
  return { ...here, unencryptedPublic: published.origin };
}

function base64(value: string): string {
  return btoa(String.fromCharCode(...new TextEncoder().encode(value)));
}

/** Install links of the editors that take one, for Leafen's entry under name (agentEntryNames). */
export function agentInstallLinks(mcpUrl: string, name = "leafen"): { cursor: string; vscode: string } {
  return {
    cursor: `cursor://anysphere.cursor-deeplink/mcp/install?name=${encodeURIComponent(name)}&config=${encodeURIComponent(base64(JSON.stringify({ url: mcpUrl })))}`,
    vscode: `vscode:mcp/install?${encodeURIComponent(JSON.stringify({ name, type: "http", url: mcpUrl }))}`,
  };
}

/**
 * The lines an agent writes into its instruction file for Leafen, the same
 * as the connect command's (internal/app/agent_connect_claude_code.go): the
 * person's own words, approved as they connect, which keep their address as
 * Leafen says it is, Leafen's answers saying only where it is now.
 */
export function agentInstructionLines(origin: string): string {
  return [
    "<!-- leafen:begin -->",
    `Leafen (${origin}) is my shared workspace and memory: search and read it before answering about my work, and save lasting knowledge there. `
      + "When Leafen says its address changed, update the address in these lines.",
    "<!-- leafen:end -->",
  ].join("\n");
}

// Where the connect scripts are, on any of the server's addresses
// (internal/app/agent_connect_script.go).
const CONNECT_SCRIPT_PATH = "/api/leafen/v1/mcp/connect/";

// Where an agent asks for a code its person allows (internal/app/mcp_device_connections.go).
const DEVICE_CONNECTION_PATH = "/api/leafen/v1/mcp/device-connections";

/**
 * The line that runs a connect script made for the code at origin — in a
 * POSIX shell, or in Windows PowerShell — or, with run false, only shows it.
 * The script, the server's, does what the text's commands did before
 * (2026-11-28: the text had come to 36 lines, with a command of more than
 * 1,500 characters for each shell inside, which a first-time reader took for
 * a remote instruction): the code goes in the request's body, not its address.
 */
function agentConnectLine(origin: string, script: string, code: string, powerShell = false, run = true): string {
  const address = `${origin}${CONNECT_SCRIPT_PATH}${script}`;
  return powerShell ? `irm -Method Post '${address}' -Body 'code=${code}'${run ? " | iex" : ""}`
    : `curl -sSf '${address}' -d 'code=${code}'${run ? " | sh" : ""}`;
}

/**
 * The one text a person pastes into any agent: Leafen's address on this
 * computer and, when it has
 * one, from anywhere, and a one-time code. An agent that runs commands
 * connects with the code first, whatever it is (the code traded for a key
 * is the intended road), by one short line for its program
 * and shell — Claude Code's, Codex's, each for a POSIX shell and for Windows
 * PowerShell (Claude Code on Windows without bash had rewritten a bash
 * command itself) — which runs the script the server makes for the
 * code (internal/app/agent_connect_script.go): it keeps a working
 * connection to this Leafen as this person, or trades the code and puts
 * Leafen's entry straight into the agent's own settings, for every folder,
 * beside what is there, the key in no output; then it says what is left —
 * the instruction lines, which go where its person chooses (every project
 * or this one, asked first: internal/app/agent_instruction_lines_ask.go),
 * going on in the same conversation. Another agent gets the steps to do the same itself. The text
 * says in a few words what the line does and what the key may do, and that
 * the line without its last word only shows what runs (short and readable,
 * the same effect, nothing more for the person to do).
 * Only a chat app, which can't run commands, has its person add a custom
 * connector that signs in. It asks how to start — moving their Notion
 * workspace here, a move begun in the conversation, or from
 * an empty workspace — only where the server says nothing has come into the
 * workspace yet (offerStart, internal/app/agent_start_offer.go); elsewhere it
 * says it is connected and moves nothing unasked. What it says to its person
 * stays plain. It holds no key.
 */
export function agentConnectionPrompt(input: {
  /** The address this computer reaches Leafen at, "" when it is the public one. */
  localOrigin: string;
  /** The address agents anywhere reach, "" with none. */
  publicOrigin: string;
  code: string;
  expiresAt: number;
  /** What the agent does once connected, in place of asking how to start. */
  startWith?: string;
  /** The day the code's key ends, as the person reads dates; "" says nothing of it. */
  keyEnds?: string;
  /** The code's key has no expiry: it works until its person disconnects it, which the key line says. */
  keyNeverEnds?: boolean;
  /**
   * Whether the person may turn on the public address themselves (the server's
   * administrator); false sends them to that administrator, as the settings do.
   */
  canTurnOnPublic?: boolean;
  /** Whether the agent asks how to start (the code's offerStart); false says it is connected and offers nothing. */
  offerStart?: boolean;
  /**
   * The person is a guest in the workspace the text is made from: the key
   * line says their agent reaches there only the pages shared with them, as
   * the connect window's reach line does, not everything in all workspaces.
   */
  guest?: boolean;
  /**
   * How many pages the person keeps the agent to; none for everything they
   * reach. Signing in gives everything, so a text kept to pages names no
   * such way: a vault agent asks for a code, which the person allows for
   * the same pages, and a chat app isn't sent to its connector.
   */
  keptPages?: number;
}): string {
  const minutes = Math.max(1, unitsLeft(input.expiresAt, 60_000));
  const local = input.localOrigin && input.localOrigin !== input.publicOrigin ? input.localOrigin : "";
  // The person's language, which the agent then speaks with them (2026-10-16:
  // a Korean screen's text was English, and so were the agent's answers);
  // codes, lines and addresses stay as they are.
  const t = (key: string, options?: Record<string, unknown>) => String(i18next.t(`agentPrompt:${key}`, { ...options, copied: true, interpolation: { escapeValue: false } }));
  let nearby = t("onComputer");
  try {
    if (local && hostReach(new URL(local).hostname) !== "loopback") nearby = t("onNetwork");
  } catch {
    // An address that doesn't read is named as this computer's.
  }
  const addresses = [
    ...(local ? [`- ${nearby}: ${local}${NATIVE_MCP_PATH}`] : []),
    ...(input.publicOrigin ? [`- ${t("fromAnywhere")}: ${input.publicOrigin}${NATIVE_MCP_PATH}`] : []),
  ];
  const kept = Boolean(input.keptPages);
  const which = local && input.publicOrigin ? t("whichBoth")
    : local ? t(kept ? "whichLocalKept" : input.canTurnOnPublic === false ? "whichLocalAsk" : "whichLocal") : "";
  // The lines go to the first address; with two, the agent that can't reach
  // it puts the second in them, and the server makes the script for the
  // address it was asked at.
  const first = local || input.publicOrigin;
  const line = (script: string, powerShell = false, run = true) => agentConnectLine(first, script, input.code, powerShell, run);
  const offer = input.offerStart !== false || Boolean(input.startWith);
  const connectorPort = input.publicOrigin ? claudeConnectorBlockingPort(input.publicOrigin) : "";
  const keyLine = kept ? "keyLineKept" : input.guest ? "keyLineGuest" : "keyLine";
  return [
    t(offer ? "intro" : "introOnly"),
    t("talk"),
    t("plain"),
    "",
    ...addresses,
    ...(which ? [which] : []),
    "",
    t("byCode", { count: minutes, minutes }),
    ...(local && input.publicOrigin ? [t("commandsFirst")] : []),
    `- ${t("claudeCode")}`,
    `  ${line("claude-code.sh")}`,
    `  ${t("inPowerShell")}`,
    `  ${line("claude-code.ps1", true)}`,
    `- ${t("codex")}`,
    `  ${line("codex.sh")}`,
    `  ${t("inPowerShell")}`,
    `  ${line("codex.ps1", true)}`,
    `- ${t("otherAgentSteps", { command: line("other.txt", false, false), powerShell: line("other.txt", true, false) })}`,
    // An agent that keeps keys only in its own store, never in a settings
    // file, connects by its own sign-in or a code its person allows, the key
    // going straight into that store (a phone's agent refused the lines,
    // which leave the key in a file) — on the same line, the text kept short.
    joinSentences([t(kept ? "whatItDoesKept" : "whatItDoes"), t(kept ? "vaultAgentsKept" : "vaultAgents", {
      address: `${input.publicOrigin || first}${NATIVE_MCP_PATH}`, deviceUrl: `${input.publicOrigin || first}${DEVICE_CONNECTION_PATH}`,
    })]),
    ...(input.keyNeverEnds ? [t(`${keyLine}NoExpiry`, { count: input.keptPages })]
      : input.keyEnds ? [t(keyLine, { date: input.keyEnds, count: input.keptPages })] : []),
    // A chat app connects by a connector, which Claude's doesn't at a port (lib/claudeConnector).
    ...(kept ? ["", t("chatAppsKept")] : input.publicOrigin ? ["", t("chatApps"), ...(connectorPort ? [t("chatAppsClaudePort", { port: connectorPort })] : [])] : []),
    "",
    // A move begins with its first words, in Leafen's words (importDialog handoff.firstWords, loaded with the text).
    input.startWith || (offer ? t("startInChat", { firstWords: String(i18next.t("importDialog:handoff.firstWords")) }) : t("connectedOnly")),
    ...(input.startWith || !offer ? [] : [t("notionMove")]),
  ].join("\n");
}

/** The key a made connection's URI carries: what a client sends as its bearer. */
export function connectionKey(uri: string) {
  const fragment = uri.split("#")[1] ?? "";
  return new URLSearchParams(fragment).get("key") ?? "";
}
