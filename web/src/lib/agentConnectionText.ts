import { api } from "@/api";
import { i18next } from "@/i18n";
import { activeDateLocale, shortTimeFields } from "@/lib/i18n";
import { serverOrigin } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import { outsideAddress } from "./addressReach";
import { agentConnectionPrompt } from "./agentConnection";
import type { AgentKeyLifetime } from "./heldKeyDays";
import { personalAccessTokenExpiry } from "./personalAccessTokens";

type AgentConnectionTextInput = {
  /** The workspace the text is made from, whose start the agent may offer; the connection reaches all the person's. */
  workspaceId: string;
  clientName: string;
  /** How long the code's key lives: a year unless chosen; "never" for no expiry. */
  expiresIn?: AgentKeyLifetime;
  /** The day that key ends as the person reads it, where an organization ends it sooner (lib/heldKeyDays). */
  keyEnds?: string;
  /** The server's public address, written or its tunnel's; "" with none, and one not outside (outsideAddress) counts as none. */
  publicAddress: string;
  /** What the agent does once connected, in place of asking how to start. */
  startWith?: string;
  /** Whether the person may turn on the public address themselves; false names the server's administrator. */
  canTurnOnPublic?: boolean;
  /** The person is a guest in the workspace: the key line says what a guest's agent reaches there. */
  guest?: boolean;
  signal?: AbortSignal;
};

/**
 * Makes the one text an agent connects with (lib/agentConnection.ts): a new
 * one-time code for an agent connection — the person's own rights in all
 * their workspaces (internal/app/connection_person_rights.go) —, the address this page reaches Leafen at
 * and, when the server has one agents on the internet reach over HTTPS, that
 * address too — and whether it asks how to start, as the server judged it
 * for the workspace with the code (offerStart).
 */
export async function makeAgentConnection(session: Session, input: AgentConnectionTextInput): Promise<{ text: string; offerStart: boolean }> {
  // The agent names itself as it trades the code; one that doesn't is told
  // apart by when its code was made ("에이전트 · 10월 16일 오후 12:01").
  const made = new Intl.DateTimeFormat(activeDateLocale(), { month: "short", day: "numeric", ...shortTimeFields() })
    .format(new Date());
  const code = await api.createMCPConnectionCode(session, {
    clientName: `${input.clientName} · ${made}`,
    ...(input.expiresIn ? { expiresIn: input.expiresIn } : {}),
  }, input.signal);
  // The day its key ends, as the person reads it; the server counts it from
  // the trade. A key of no expiry has none.
  const keyNeverEnds = input.expiresIn === "never" && !input.keyEnds;
  const keyEnds = input.keyEnds ?? (input.expiresIn === "never" ? "" : new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" })
    .format(personalAccessTokenExpiry(input.expiresIn ?? "1y")));
  const publicOrigin = outsideAddress(input.publicAddress) ? new URL(input.publicAddress).origin : "";
  // The text's words, and the move's first words it may give (startInChat).
  await i18next.loadNamespaces(["agentPrompt", "importDialog"]);
  const offerStart = code.offerStart !== false;
  // The server makes each line's script for the code: whose it is, the
  // names Leafen's entry may take, the lines for the instruction file
  // (internal/app/agent_connect_script.go).
  const text = agentConnectionPrompt({
    localOrigin: serverOrigin(), publicOrigin, code: code.code, expiresAt: code.expiresAt, startWith: input.startWith,
    canTurnOnPublic: input.canTurnOnPublic, keyEnds, keyNeverEnds, offerStart, guest: input.guest,
  });
  return { text, offerStart };
}

/** The text alone (makeAgentConnection). */
export async function makeAgentConnectionText(session: Session, input: AgentConnectionTextInput): Promise<string> {
  return (await makeAgentConnection(session, input)).text;
}
