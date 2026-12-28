import { useEffect, useRef } from "react";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { placeToComeBack } from "@/lib/reloadKeepingPlace";
import { serverIdentity } from "@/lib/serverOrigin";
import { keepTabAccount } from "@/lib/tabAccount";
import { unsentHere } from "@/lib/unsentHere";
import { inTab } from "@/lib/windowTab";
import type { Session } from "@/types";
import { holdsTab, onTabRests } from "../../../../shared-web/src/tabRest";
import { tellTab } from "../../../../shared-web/src/tabState";

/**
 * The pages' answer as the app's window asks whether their tab may rest
 * (shared-web tabRest.ts): not while a change waits here for the server —
 * the next start would send it, but the person would find the page without
 * it on another computer till then —, and with what a reload the app asks for
 * keeps, so the page comes back where it was read. It says whose page it is
 * too, and on which server: another account chosen in it makes the tab that one's.
 */
export function useTabRests(session: Session, outbox: Pick<NativePageMutationBrowser<unknown>, "readPendingCount">): void {
  const now = useRef({ session, outbox });
  now.current = { session, outbox };
  useEffect(() => {
    tellTab({ user: session.user.id, server: serverIdentity(), workspace: "" });
    if (inTab()) keepTabAccount(serverIdentity(), session.user.id);
  }, [session.user.id]);
  useEffect(() => {
    const stops = [holdsTab(async () => (await unsentHere(now.current.session, now.current.outbox)).waiting > 0), onTabRests(placeToComeBack)];
    return () => stops.forEach((stop) => stop());
  }, []);
}
