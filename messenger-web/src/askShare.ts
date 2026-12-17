// Asking before a file or a canvas is shared where another organization's
// people are (환경설정 › 고급 "외부 조직과 … 공유할 때 경고 메시지 표시하기"):
// whatever way it goes — a box's files, a draft sent, a message forwarded, a
// canvas or a list put on a conversation's tabs or shared from its own window
// — it asks mayShare first.
import type { Conversation } from "./Frame";
import { broadcast } from "./liveBus";
import { prefNow } from "./myPrefs";
import type { RawChannel } from "./raw";

/** What a send answers when its sender chose not to after all: nothing went
 * wrong, and what was written stays. */
export const KEPT = "kept";

let answer: ((go: boolean) => void) | null = null;

function askShare(kind: "file" | "canvas"): Promise<boolean> {
  return new Promise((resolve) => {
    answer?.(false);
    answer = resolve;
    broadcast({ type: "ask_external_share", kind });
  });
}

/** The reader's answer. */
export function answerShare(go: boolean) {
  answer?.(go);
  answer = null;
}

// The conversations shared with other organizations, and their people.
let shared = new Set<string>();
let external = new Set<string>();
export function knowOutside(channels: RawChannel[], users: Record<string, { id: string; is_external?: boolean }>) {
  external = new Set(Object.values(users).filter((user) => user.is_external).map((user) => user.id));
  shared = new Set(channels.filter((one) => one.is_ext_shared || (one.user && external.has(one.user)) || (one.is_mpim && one.members?.some((id) => external.has(id)))).map((one) => one.id));
}

/** Where something goes: conversations, people. */
export type Reach = { channels?: string[]; people?: string[] };

export const reachOf = (current: Conversation): Reach => ({
  channels: [current.id],
  people: current.kind === "dm" ? [current.person.id] : current.kind === "group" ? current.people.map((one) => one.id) : [],
});

/** Whether to share it there: asked where another organization's people would
 * have it, unless the reader would rather not be. */
export async function mayShare(kind: "file" | "canvas", to: Reach): Promise<boolean> {
  if (prefNow(kind === "file" ? "external_file_warning" : "external_canvas_warning") === "false") return true;
  if (!to.channels?.some((id) => shared.has(id)) && !to.people?.some((id) => external.has(id))) return true;
  return askShare(kind);
}
