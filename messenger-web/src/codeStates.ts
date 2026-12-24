// How each agent's code channel stands — its session idle, being worked on,
// waiting on a person or done, and its pull request —, by the channel, as the
// workspace's reading has it and the live line changes it: what its row in the
// sidebar, its name in a message and its card all mark alike
// (CodeStateMark.tsx).
import { useSyncExternalStore } from "react";

import type { LiveEvent } from "./live";
import type { RawChannel } from "./raw";

export type CodeState = { session: string; until: number; pr: string; archived?: boolean };

/** What a code channel is marked with: what its session asks for first, else its pull request's state. */
export type CodeMark = "idle" | "working" | "waiting" | "done" | "open" | "draft" | "merged" | "shut" | "blocked";

const PULL_REQUEST: Record<string, CodeMark> = { open: "open", draft: "draft", merged: "merged", closed: "shut", blocked: "blocked" };

export function markOf(state: CodeState, now = Date.now()): CodeMark {
  if (state.session === "suspended") return "waiting";
  if (state.session === "closed") return "done";
  // One working counts until it said it would.
  if (state.session === "processing" && (!state.until || state.until * 1000 > now)) return "working";
  return PULL_REQUEST[state.pr] ?? "idle";
}

/** A code channel's state as a conversation carries it; undefined for any other conversation. */
export function stateOf(raw: Pick<RawChannel, "record_channel" | "properties" | "is_archived">): CodeState | undefined {
  if (raw.record_channel?.record_type !== "agent_channel") return undefined;
  const session = raw.properties?.agent_session;
  return { session: session?.status ?? "active", until: session?.date_status_processing_expire ?? 0, pr: raw.properties?.code_channel?.pr_status ?? "", archived: Boolean(raw.is_archived) };
}

let states = new Map<string, CodeState>();
const heard = new Set<() => void>();
const hear = (tell: () => void) => (heard.add(tell), () => void heard.delete(tell));
const same = (a: CodeState, b?: CodeState) => a.session === b?.session && a.until === b.until && a.pr === b.pr && a.archived === b.archived;

/** Keeps them as the workspace's conversations are read and change. */
export function keepCodeStates(channels: RawChannel[]) {
  const next = new Map<string, CodeState>();
  let changed = false;
  for (const raw of channels) {
    const state = stateOf(raw);
    if (!state) continue;
    // One that stands as before is the same one, so nothing it is drawn on is drawn again.
    const was = states.get(raw.id);
    next.set(raw.id, was && same(state, was) ? was : state);
    changed ||= !was || !same(state, was);
  }
  if (!changed && next.size === states.size) return;
  states = next;
  for (const tell of heard) tell();
}

/** One code channel's state, drawn again as it changes; undefined for a conversation that is none, or isn't known here. */
export const useCodeState = (id: string): CodeState | undefined => useSyncExternalStore(hear, () => states.get(id));

/** A conversation as an event about its session or its pull request leaves it. */
export function withCodeEvent(old: RawChannel, event: LiveEvent): RawChannel {
  if (event.type === "agent_session") {
    return { ...old, properties: { ...old.properties, agent_session: { status: String(event.status), date_status_processing_expire: Number(event.date_status_processing_expire ?? 0) } } };
  }
  return { ...old, properties: { ...old.properties, code_channel: { pr_status: String(event.pr_status ?? "") } } };
}

// Whether agents work in a thread of the reader's, as the threads' counts say (useThreadsWait.ts).
let threads = false;
export function noteAgentThreads(has: boolean) {
  if (threads === has) return;
  threads = has;
  for (const tell of heard) tell();
}
export const useAgentThreads = () => useSyncExternalStore(hear, () => threads);
