import { request } from "@/apiTransport";
import type { Session } from "@/types";
import type { PageActionAccess } from "@/workspaceMembershipWire.generated";

import { HELD_READ_AGAIN_MS, isPageBusyRefusal, movedAwayRefusal } from "./pageBusy";

// A database's item is held with the page its table stands on while blocks of
// that page are on their way (the server's block_move_reading.go): neither gone
// nor closed to its reader. Taken for that, someone writing in an item lost it
// from under them as lines came into the page of its table, "사용 권한 없음" in
// its place for good. What shows of it stays, one that shows nothing yet opens
// to read, and it is read again once it is let go.

/** Whether an item's page is held for now, by what its read answered or was refused with. */
export function itemHeldForNow(read: { heldBack?: string } | null | undefined, refused?: unknown): boolean {
  return read?.heldBack === "moving" || isPageBusyRefusal(refused) && !movedAwayRefusal(refused);
}

/** Calls `letGo` once nothing holds the item's page, asking a second apart; returns what stops it. */
export function whenItemLetGo(session: Session, rowId: string, letGo: () => void): () => void {
  let stopped = false, timer = 0;
  const look = () => {
    timer = window.setTimeout(() => {
      void request<PageActionAccess>(`/pages/${encodeURIComponent(rowId)}?accessOnly=1`, {}, session).then(({ busy }) => Boolean(busy), isPageBusyRefusal)
        .then((held) => {
          if (stopped) return;
          if (held) look();
          else letGo();
        });
    }, HELD_READ_AGAIN_MS);
  };
  look();
  return () => { stopped = true; window.clearTimeout(timer); };
}
