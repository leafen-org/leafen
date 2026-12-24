import type { WebsocketProvider } from "y-websocket";
import { followPageHeld } from "./pageBusy";
import { createRetryPacing } from "./retryPacing";
import { SOCKET_LOGGED_OUT } from "./roomParams";
import { announceAccessChange, followAccess } from "./workspaceChangeCheck";

// A page's room the server won't let someone into is opened and closed at
// once with a close that says why (collaboration_room_refusal.go): their
// sign-in ended ("logged out"), they may not open it now — the page isn't
// theirs to read, or an operation holds it —, they hold as many live page
// connections as one may, or the room couldn't be opened for anyone, its
// document unread. Refused by a status before it opened, the room was
// told only that its connection was lost and opened again every 2.5 seconds
// for as long as the page showed, a page a stopped move held for days among
// them, each try a line in the browser's console (2026-12-17). A refused room
// waits instead. It opens again as something says it may open now — the
// page's hold ends, the person's access may have changed, the sign-in it goes
// with changed, the page shows again — and, while the page doesn't show held,
// once a pause has passed since it was refused: a second, doubling with each
// refusal in a row, up to half a minute (retryPacing.ts). A page shown held
// waits for its hold to end, which it asks after already (pageBusy.ts).
// Nothing but those signs opens it sooner than its pause, a hold's end and a
// new sign-in apart. A room refused as one they may not open now has the page
// ask, once for each time it was let in before, what they may do there: an
// operation that began on the page — its content being replaced — is known by
// nothing else to a person only typing in it, whose words went nowhere while
// the page said nothing.

/** The close of a room the person may not open now (collaboration_room_refusal.go collaborationRoomRefusedClose). */
export const ROOM_REFUSED = 4403;
/** The close of a room refused for the person's live page connections (collaborationRoomCrowdedClose). */
export const ROOM_CROWDED = 4429;
/** The close of a room the server couldn't open for anyone (collaborationRoomUnavailableClose). */
export const ROOM_UNAVAILABLE = 4503;

const REFUSALS: ReadonlySet<number> = new Set([SOCKET_LOGGED_OUT, ROOM_REFUSED, ROOM_CROWDED, ROOM_UNAVAILABLE]);

/** Whether a room's close is the server refusing it. */
export function roomRefusal(code: number | null | undefined): boolean {
  return code != null && REFUSALS.has(code);
}

/**
 * Whether y-websocket opens a page's room again by itself after the server
 * closed it: not when the server refused it (above), nor after a close it
 * takes as final by its own rule (4400–4499).
 */
export function roomReconnects(event: CloseEvent): boolean {
  return !roomRefusal(event.code) && !(event.code >= 4400 && event.code < 4500);
}

export interface RoomRefusalFollow {
  /** The room's sign-in changed: a refused room opens again now. */
  signedInAgain(): void;
  stop(): void;
}

/** Opens a page's refused room again as above, till `stop` or `stopped` says so. */
export function followRoomRefusal(provider: WebsocketProvider, pageId: string, stopped: () => boolean): RoomRefusalFollow {
  const pacing = createRetryPacing();
  let refused = false, asked = false;
  const open = () => {
    if (!refused || stopped() || hold.held()) return;
    refused = false;
    provider.connect();
  };
  const ask = (now = false) => {
    if (refused && !stopped()) pacing.request(open, now);
  };
  const hold = followPageHeld(pageId, (held) => { if (!held) ask(true); });
  const onClosed = ({ code }: { code: number }) => {
    if (!roomRefusal(code)) return;
    refused = true;
    pacing.waited();
    ask();
    if (code !== ROOM_REFUSED || asked) return;
    asked = true;
    announceAccessChange();
  };
  // Opened another way meanwhile (a new address, the page shown again), it is
  // no longer waiting; synced, the next refusal starts its pauses anew.
  const onStatus = ({ status }: { status: string }) => { if (status !== "disconnected") refused = false; };
  const onSync = (synced: boolean) => { if (synced) { asked = false; pacing.answered(); } };
  const onSight = () => { if (window.document.visibilityState === "visible") ask(); };
  provider.on("closed", onClosed);
  provider.on("status", onStatus);
  provider.on("sync", onSync);
  window.document.addEventListener("visibilitychange", onSight);
  const stopAccess = followAccess(() => ask());
  return {
    signedInAgain: () => ask(true),
    stop() {
      provider.off("closed", onClosed);
      provider.off("status", onStatus);
      provider.off("sync", onSync);
      window.document.removeEventListener("visibilitychange", onSight);
      stopAccess();
      hold.stop();
      pacing.dispose();
    },
  };
}
