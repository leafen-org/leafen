// Where a packaged client — the Mac and Windows app — keeps a server
// profile's sign-ins outside the page, in the platform's secret storage
// (authSessionStore.ts keeps a window's sign-ins there). The app that has one
// hands it here once, before any sign-in is kept (keepSignInsWith); a page a
// browser opens has none and keeps its sign-ins in the page's storage.

/**
 * A change of what the app keeps for a profile: `now` is what is kept ("" for
 * nothing), or undefined when it couldn't be read; it answers the value to
 * keep, null to keep nothing, or undefined to leave it as it is. A change that
 * throws leaves it too.
 */
export type KeptSignInChange = (now: string | undefined) => string | null | undefined;

/**
 * How the app keeps sign-ins: `change` changes what a profile keeps, after
 * the changes asked before it, and answers what is kept after ("" for
 * nothing; undefined when it was left and couldn't be read); `follow` calls
 * `changed` when another tab or window of the app changes it, and answers the
 * way to stop; `hold` holds the page's going, where the app waits for it,
 * till what it was given settles.
 */
export type KeptSignIns = {
  change(profile: string, change: KeptSignInChange): Promise<string | undefined>;
  follow(profile: string, changed: () => void): () => void;
  hold?(going: Promise<unknown>): void;
};

let keeper: KeptSignIns | null = null;

/** Hands over the app's way of keeping sign-ins. */
export function keepSignInsWith(kept: KeptSignIns): void {
  keeper = kept;
}

/** Changes what the app keeps for a profile (KeptSignIns.change); it rejects where no app keeps sign-ins. */
export function changeKeptSignIn(profile: string, change: KeptSignInChange): Promise<string | undefined> {
  return keeper ? keeper.change(profile, change) : Promise.reject(new Error("This app keeps no logins."));
}

/** Calls `changed` when another tab or window of the app changes what it keeps for a profile; returns the way to stop. */
export function followKeptSignIn(profile: string, changed: () => void): () => void {
  return keeper ? keeper.follow(profile, changed) : () => undefined;
}

/** Holds the page's going, as it goes, till `going` settles (KeptSignIns.hold). */
export function holdPageGoingFor(going: Promise<unknown>): void {
  keeper?.hold?.(going);
}
