import type { Session } from "./types";
import {
  bringInOperations as operations,
  type BringIn,
  type BringInCreateRequest,
  type BringInHeld,
  type BringInPlaces,
  type BringIns,
  type BringInStartRequest,
  type SharedEntries,
  type SharedRevoked,
} from "./bringInWire.generated";

type Request = <T>(path: string, init?: RequestInit, session?: Session | null) => Promise<T>;

const at = (path: string, id: string) => path.replace("{bringInId}", encodeURIComponent(id));

/** What a link or a file shared from a Leafen brings in, for whoever pasted it: read, chosen from, followed and put back. */
export function createBringInApi(request: Request) {
  const send = <T>(session: Session, operation: { method: string; path: string }, id: string, body?: unknown) =>
    request<T>(at(operation.path, id), { method: operation.method, ...(body === undefined ? {} : { body: JSON.stringify(body) }) }, session);
  return {
    bringIn: (session: Session, from: BringInCreateRequest) => send<BringIn>(session, operations.bringIn, "", from),
    listBringIns: (session: Session, options: { signal?: AbortSignal } = {}) =>
      request<BringIns>(operations.listBringIns.path, { method: operations.listBringIns.method, signal: options.signal }, session),
    readBringIn: (session: Session, id: string, options: { signal?: AbortSignal } = {}) =>
      request<BringIn>(at(operations.readBringIn.path, id), { method: operations.readBringIn.method, signal: options.signal }, session),
    bringInPlaces: (session: Session, id: string, part: number, words: string, options: { signal?: AbortSignal } = {}) =>
      request<BringInPlaces>(`${at(operations.places.path, id)}?${new URLSearchParams({ part: String(part), ...(words ? { words } : {}) })}`,
        { method: operations.places.method, signal: options.signal }, session),
    startBringIn: (session: Session, id: string, chosen: BringInStartRequest) => send<BringIn>(session, operations.start, id, chosen),
    askAdministratorForBringIn: (session: Session, id: string) => send<BringIn>(session, operations.askAdministrator, id, {}),
    bringInHeld: (session: Session, id: string, options: { signal?: AbortSignal } = {}) =>
      request<BringInHeld>(at(operations.held.path, id), { method: operations.held.method, signal: options.signal }, session),
    openBringInHeld: (session: Session, id: string, ids: readonly string[]) => send<BringInHeld>(session, operations.openHeld, id, { ids }),
    /** Turns off again what was turned on of it. */
    closeBringInHeld: (session: Session, id: string, ids: readonly string[]) => send<BringInHeld>(session, operations.closeHeld, id, { ids }),
    /** What Leafen reviewed, a window at a time: of one use, with these words in what it says. */
    listShared: (session: Session, asked: { use?: string; words?: string; cursor?: string }, options: { signal?: AbortSignal } = {}) =>
      request<SharedEntries>(`${operations.listShared.path}?${new URLSearchParams(Object.entries(asked).filter(([, value]) => value))}`,
        { method: operations.listShared.method, signal: options.signal }, session),
    /** What is here of what Leafen's list took back, for a server administrator: counts and where they send, and no words of a page. */
    listRevoked: (session: Session, options: { signal?: AbortSignal } = {}) =>
      request<SharedRevoked>(operations.listRevoked.path, { method: operations.listRevoked.method, signal: options.signal }, session),
    undoBringIn: (session: Session, id: string) => send<BringIn>(session, operations.undo, id, {}),
    stopBringIn: (session: Session, id: string) => send<unknown>(session, operations.stop, id),
  };
}
