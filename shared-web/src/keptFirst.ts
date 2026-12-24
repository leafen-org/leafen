// What a screen's first picture goes by before the server has answered: what
// the server last said of it, kept in this browser. One rule for all of it:
// - each account's own: no one is shown what was kept of another;
// - the server's answer always wins: a screen draws with what is kept, asks
//   as it would have, and keeps and draws what it is told;
// - it goes with the sign-in: signed out by hand or ended by the server,
//   nothing of the account's is left to draw from (keptByServices.ts).
// So nothing here decides what a person may do or see: a thing kept that the
// person no longer has is refused where it leads, and gone once the server
// answers. Kept in localStorage, which a page reads before it draws.

/** What is kept, by the browser's name for it; "{user}" is the account. */
export const keptFirstNames = {
  /** Light or dark for the drive and the office (driveLook.ts); named by the office, which kept it first. */
  driveLook: "leafen:office:appearance:{user}",
  /** The messenger's theme (the messenger's palette.ts); named by it, which kept it first. */
  messengerTheme: "leafen-messenger-theme:{user}",
  /** The colors of the messenger's theme of one's own, with its two choices (the messenger's ownColors.ts). */
  messengerCustomTheme: "leafen-messenger-custom-theme:{user}",
  /** The start screen's places and lines (the pages' lib/startScreenKept.ts). */
  startScreen: "leafen:start-screen:{user}",
  /** How tall the apps' blocks in pages were drawn (the pages' lib/appPlaceHeights.ts). */
  appPlaces: "leafen:app-places:{user}",
  /** Which install of each page plugin was opened last, and in which organization (the pages' components/apps/appOpening.ts). */
  appsOpened: "leafen:apps-opened:{user}",
} as const;
export type KeptFirst = keyof typeof keptFirstNames;

const nameOf = (what: KeptFirst, userId: string) => keptFirstNames[what].replace("{user}", encodeURIComponent(userId));

/** What was kept of it for the account, as text; null where nothing was. */
export function keptFirst(what: KeptFirst, userId: string): string | null {
  try {
    return userId ? window.localStorage.getItem(nameOf(what, userId)) : null;
  } catch {
    return null;
  }
}

/** Keeps what the server said of it for the account. */
export function keepFirst(what: KeptFirst, userId: string, said: string): void {
  if (!userId) return;
  try {
    window.localStorage.setItem(nameOf(what, userId), said);
  } catch {
    // The next first picture is drawn without it.
  }
}

/** Calls `changed` as another tab of this browser keeps another value of it for the account; answers the way to stop. */
export function followKeptFirst(what: KeptFirst, userId: string, changed: () => void): () => void {
  const told = (event: StorageEvent) => (event.key === null || event.key === nameOf(what, userId)) && changed();
  window.addEventListener("storage", told);
  return () => window.removeEventListener("storage", told);
}

/** Puts right what is kept of one thing for every account here: `mend` answers what to keep in its place, null for nothing. */
export function forgetEveryFirst(what: KeptFirst, mend: (said: string) => string | null): void {
  try {
    const start = keptFirstNames[what].replace("{user}", "");
    for (const key of Object.keys(window.localStorage).filter((name) => name.startsWith(start))) {
      const said = mend(window.localStorage.getItem(key) ?? "");
      if (said === null) window.localStorage.removeItem(key);
      else window.localStorage.setItem(key, said);
    }
  } catch {
    // A browser that keeps nothing has nothing to put right.
  }
}

/** Forgets all of it but the accounts' named, those still signed in here. */
export function forgetKeptFirstBut(signedIn: readonly string[]): void {
  try {
    const stay = new Set(signedIn.map(encodeURIComponent));
    const starts = Object.values(keptFirstNames).map((name) => name.replace("{user}", ""));
    for (const key of Object.keys(window.localStorage)) {
      const start = starts.find((each) => key.startsWith(each));
      if (start && !stay.has(key.slice(start.length))) window.localStorage.removeItem(key);
    }
  } catch {
    // A browser that keeps nothing has nothing to forget.
  }
}

/** Forgets all of it of one account. */
export function forgetKeptFirst(userId: string): void {
  try {
    for (const what of Object.keys(keptFirstNames) as KeptFirst[]) window.localStorage.removeItem(nameOf(what, userId));
  } catch {
    // As above.
  }
}
