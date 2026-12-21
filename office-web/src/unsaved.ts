// Whether something on this page isn't in the drive yet, whichever editor has
// it. App.tsx keeps that editor open, as the person who opened the file, when
// someone signs out or in as another in another tab; once it is saved the
// page goes on as whoever is signed in.
import { useSyncExternalStore } from "react";

import { tellTab } from "@leafen/shared-web/tabState";

const waiting = new Set<object>();
const heard = new Set<() => void>();
// Whether anything was ever unsaved on this page: a file changed here at all (untouchedNew.ts).
let ever = false;

/** Told by what saves a file as its state changes, and with false as it stops. */
export function tellUnsaved(who: object, unsaved: boolean): void {
  if (waiting.has(who) === unsaved) return;
  if (unsaved) ever = true;
  if (unsaved) waiting.add(who);
  else waiting.delete(who);
  tellTab({ saving: waiting.size > 0 });
  for (const tell of heard) tell();
}

const follow = (tell: () => void) => {
  heard.add(tell);
  return () => void heard.delete(tell);
};

export const useUnsaved = (): boolean => useSyncExternalStore(follow, () => waiting.size > 0);

/** Whether anything on this page was ever not in the drive yet: the file was changed here. */
export const everUnsaved = (): boolean => ever;
