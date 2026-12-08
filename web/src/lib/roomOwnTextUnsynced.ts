import type * as Y from "yjs";

/**
 * Whether a page's room may still lack text of this device: till the room
 * first synced since the page opened — the page's copy here may hold text
 * written before a reload or by a tab gone, which only the room sends — and
 * after, once anything but the room wrote into the page, till it syncs again.
 * A page out of sight goes on asking its room while so (collaboration.ts):
 * waiting for sight, a page reloaded while the server was away, every window
 * of the Mac app hidden, held the line typed before the reload until it was
 * shown, 37 to 73 seconds after the server answered again where a shown one
 * sent it in 3 (2026-12-07).
 */
export function followRoomOwnText(document: Y.Doc, room: { on(event: "sync", listener: (synced: boolean) => void): void }) {
  let synced = false;
  let written = false;
  document.on("update", (_update: Uint8Array, origin: unknown) => { if (origin !== room) written = true; });
  room.on("sync", (now: boolean) => {
    if (!now) return;
    synced = true;
    written = false;
  });
  return () => !synced || written;
}
