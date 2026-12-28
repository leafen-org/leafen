import type { Session } from "@/types";
import { LiveSocket } from "../../../shared-web/src/liveSocket";
import { signInProtocols } from "./roomParams";
import { endSharedReads } from "./sameTaskReads";
import { serverWebSocketUrl } from "./serverOrigin";

/**
 * A workspace's change socket (product/useWorkspaceChangeFollow.ts,
 * serverAdmin/useServerSettingsFollow.ts) opens a moment after the screen
 * read what it shows, and again each time the page comes back into sight or
 * its line broke; a change made in between reached no socket. Each opening
 * offers to be told of one: its address says how far the screen has heard,
 * as the server's last word on the socket before said (`heard`), or, with none
 * yet, how long it has gone unheard — since it started. A server that agrees
 * answers with this subprotocol and says, as the socket opens, the changes
 * since as it says any other, or {"missed":true} where it can't tell
 * (workspace_change_missed.go, workspace_change_heard.go); the screen then
 * reads again only what changed, rather than everything. A server a
 * release older agrees to "leafen" alone, and the screen reads all again at
 * every opening.
 */
const MISSED_PROTOCOL = "leafen.missed";

/** Opens a screen's change sockets on a workspace one after another, with the sign-in held, each told what was missed since the last. */
export function changeSocketOpener(session: Session, workspaceId: string): () => WebSocket {
  let heard = "";
  return () => {
    // Its sign-in goes in a subprotocol, out of the address (lib/roomParams.ts).
    const since = heard ? `heard=${encodeURIComponent(heard)}` : `unheard=${Math.max(0, Math.round(performance.now()))}`;
    const socket = new LiveSocket(serverWebSocketUrl(`/api/leafen/v1/workspaces/${encodeURIComponent(workspaceId)}/change-socket?${since}`),
      [MISSED_PROTOCOL, ...signInProtocols(session)]);
    // What a screen reads again as the socket says something changed, or as
    // it opens where the server doesn't say what was missed and the screen
    // reads all again, takes no read asked before (lib/sameTaskReads.ts): that
    // one may answer from before the change. Heard ahead of the screen's own handlers.
    socket.addEventListener("open", () => { if (!saysMissed(socket)) endSharedReads(); });
    socket.addEventListener("message", (message) => {
      const { heard: far, ...said } = changeSocketSaid(message.data);
      if (typeof far === "string" && far) heard = far;
      if (Object.keys(said).length) endSharedReads();
    });
    return socket;
  };
}

/** Whether the opened socket says what its screen missed before it opened. */
export function saysMissed(socket: WebSocket): boolean {
  return socket.protocol === MISSED_PROTOCOL;
}

/** What a change socket said; nothing for a word that doesn't read. */
export function changeSocketSaid(data: unknown): { changed?: boolean; notified?: boolean; layout?: number; people?: boolean; workspaces?: boolean;
  server?: boolean; apps?: boolean; standing?: boolean; account?: boolean; connections?: boolean; sharing?: boolean; graphs?: unknown;
  missed?: boolean; heard?: unknown } {
  try {
    const said: unknown = JSON.parse(String(data));
    return typeof said === "object" && said !== null ? said : {};
  } catch {
    return {};
  }
}
