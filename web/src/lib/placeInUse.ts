import { deviceValue, parseStored, storeDeviceValue } from "./browserStorage";

// Where the person is in the app's window, for what the app shows beside it:
// the command search's window looks there (quickSearchPlace.ts). The row of
// tabs writes it, as it knows which tab is shown and whose
// (components/windowTabs/main.tsx): each page of the app goes on in its own
// account, and the account and the workspace used last on a server stay those
// last chosen, though the person has gone back to a tab of another. A tab's
// page the person goes to another account in says so as it leaves
// (windowTab.ts goesToPlace), so the search is there with it and not a page's start later.

const KEY = "leafen:place-in-use";

/** The server, by its profile in the app, and the account there, "" for the one used last; the workspace is "" where what is shown has none of the pages'. */
export type PlaceInUse = { profile: string; user: string; workspace: string };

const text = (value: unknown) => (typeof value === "string" ? value : "");

/** Where the person is, or was as the app was last used; null before any. */
export function placeInUse(): PlaceInUse | null {
  const kept = parseStored(deviceValue(KEY)) as Partial<Record<keyof PlaceInUse, unknown>> | null;
  const place = { profile: text(kept?.profile), user: text(kept?.user), workspace: text(kept?.workspace) };
  return place.profile ? place : null;
}

/** Keeps where the person is now. */
export function keepPlaceInUse({ profile, user, workspace }: PlaceInUse): void {
  const kept = JSON.stringify({ profile, user, workspace });
  if (kept !== deviceValue(KEY)) storeDeviceValue(KEY, kept);
}

/** Calls `change` as the person goes to another place in the app's window; returns the way to stop. */
export function followPlaceInUse(change: () => void): () => void {
  const kept = (event: StorageEvent) => { if (event.key === KEY) change(); };
  window.addEventListener("storage", kept);
  return () => window.removeEventListener("storage", kept);
}
