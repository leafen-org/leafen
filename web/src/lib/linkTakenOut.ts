import { useSyncExternalStore } from "react";
import { pageHref } from "@/lib/navigation";
import { replaceRoute } from "@/lib/router";

// The page a guest invite link opened here no longer lets this account into,
// made before the account's access was taken away (the server's
// workspace_taken_out.go): its screen, where access is asked for, says so
// (PageNoAccess.tsx). It lasts as long as the page's load, as the link left
// the address once it was tried.
let page = "";
const listeners = new Set<() => void>();

/** Shows the page a link no longer lets into where its access is asked for, that screen saying what became of the link. */
export function askInPlaceOfLink(pageId: string) {
  page = pageId;
  for (const listener of listeners) listener();
  replaceRoute(pageHref(pageId));
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Whether a link to this page was opened here that no longer lets this account in. */
export function useLinkTakenOutOf(pageId: string): boolean {
  return useSyncExternalStore(subscribe, () => page !== "" && page === pageId, () => false);
}
