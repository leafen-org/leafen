import { useEffect, useRef } from "react";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { tabAtRest } from "@/lib/reloadAtRest";
import type { Session } from "@/types";
import { sendsFirstHere } from "../../../../shared-web/src/sendsFirstHere";
import { mayOpenAnew } from "../../../../shared-web/src/tabRest";

/**
 * Opened at the server's earlier address with something kept here that it
 * hasn't, the pages send it as at every start and then go on to the new
 * address by themselves (shared-web sendsFirst.ts). What waits is counted as
 * a sign-out counts it, changes the server refused with it: the person is
 * told of those before the browser leaves them here.
 */
export function useGoesOnOnceSent(session: Session, outbox: Pick<NativePageMutationBrowser<unknown>, "readHeldCount">): void {
  const now = useRef({ session, outbox });
  now.current = { session, outbox };
  useEffect(() => {
    if (!sendsFirstHere()) return undefined;
    let stop: (() => void) | null = null, live = true;
    void Promise.all([import("../../../../shared-web/src/sendsFirst"), import("@/lib/deviceSignOutData")]).then(([{ goesOnOnceSent }, { readUnsyncedDeviceChangeCount }]) => {
      if (live) stop = goesOnOnceSent(() => Promise.resolve(), {
        waits: async () => await now.current.outbox.readHeldCount() + await readUnsyncedDeviceChangeCount(now.current.session, { unseenOnly: true }),
        rests: async () => tabAtRest() && await mayOpenAnew(),
      });
    }, () => undefined);
    return () => {
      live = false;
      stop?.();
    };
  }, []);
}
