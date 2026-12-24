import * as Y from "yjs";
import { api } from "@/api";
import type { Session } from "@/types";

export function base64Bytes(value: string): Uint8Array {
  const binary = atob(value);
  return Uint8Array.from(binary, (character) => character.charCodeAt(0));
}

/**
 * Whether an update holds anything the server's stored copy doesn't: text,
 * or deletions — the server decides, given only what it is missing. The one
 * rule every way of letting go of text kept here asks by: noting a page's
 * copy sent (roomTextHeld.ts, keptPageTextSend.ts), sign-out, a server's new
 * address and the desktop's hand-over (deviceSignOutData.ts).
 */
export async function serverLacks(session: Session, pageId: string, update: Uint8Array): Promise<boolean> {
  const stateVector = base64Bytes((await api.collaborationStateVector(session, pageId)).stateVector);
  const missing = Y.diffUpdate(update, stateVector);
  // No text past where the server's reaches and nothing deleted (a 0 for each): it holds all of it.
  if (missing.byteLength === 2) return false;
  return (await api.collaborationStateLacks(session, pageId, missing)).lacks;
}

// How long the server's stored copy is waited for, a wait after each look
// (a NAS-class server stored a room's text some seconds after it came).
const STORED_TEXT_WAITS_MS = [150, 300, 600, 1_200, 2_400, 4_000] as const;

/**
 * Whether the server's stored copy of a page holds what this device wrote of
 * it, waiting a few seconds for it: work the server does with the page's text
 * — a button copying the blocks it inserts — reads that copy, which takes the
 * room's text a moment after it is typed (2026-11-29: a button pressed half a
 * second after its to-do was typed inserted "위키" for "위키 "업무 규칙"
 * 읽기"). False when it still lacks some once the waits are over.
 */
export async function serverHoldsText(session: Session, pageId: string, document: Y.Doc): Promise<boolean> {
  for (const wait of [0, ...STORED_TEXT_WAITS_MS]) {
    if (wait) await new Promise((resolve) => window.setTimeout(resolve, wait));
    if (!await serverLacks(session, pageId, Y.encodeStateAsUpdate(document))) return true;
  }
  return false;
}

/**
 * Whether the server's stored copy still lacks some of an update once the
 * same waits are over: false as soon as it holds it all, true when `stopped`.
 * A room that took text a moment ago stores it a moment later.
 */
export async function serverStillLacks(session: Session, pageId: string, update: Uint8Array, stopped: () => boolean): Promise<boolean> {
  for (const wait of [0, ...STORED_TEXT_WAITS_MS]) {
    if (wait) await new Promise((resolve) => window.setTimeout(resolve, wait));
    if (stopped()) return true;
    if (!await serverLacks(session, pageId, update)) return false;
  }
  return true;
}
