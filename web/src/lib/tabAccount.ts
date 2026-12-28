import { keptWithActive } from "./keptSignInOrder";

// Whose a pages' tab of the app's window is, kept in the tab itself: its page
// starts as that account, opened, brought back or loaded again. A page of the
// app's takes the sign-ins the app keeps, the account used last on the server
// first, so a tab opened as another — a notice's, the command search's pick,
// one there as the app starts again — came up as the one used last, which
// often can't open its place. Names alone, no sign-in.

const KEY = "leafen:tab-account";

/** The script the row has a pages' tab's first page run, before any of its own (windowTabs/row.ts). */
export function tabAccountScript(profile: string, user: string, origin: string): string {
  const text = (value: string) => JSON.stringify(value).replace(/</gu, "\\u003c").replace(/\u2028/gu, "\\u2028").replace(/\u2029/gu, "\\u2029");
  return user ? `(()=>{try{if(window.top!==window||location.origin!==${text(origin)})return;sessionStorage.setItem(${text(KEY)},${text(JSON.stringify({ profile, user }))})}catch{}})();` : "";
}

/** The person goes on as another account in this tab, or on another server as the one used last there (""). */
export function keepTabAccount(profile: string, user: string): void {
  try {
    if (user) window.sessionStorage.setItem(KEY, JSON.stringify({ profile, user }));
    else window.sessionStorage.removeItem(KEY);
  } catch {
    // The tab starts as the account used last.
  }
}

/** The sign-ins the app keeps for a server, with the tab's account first where it is signed in there. */
export function keptForTab(profile: string, kept: string): string {
  try {
    const own = JSON.parse(window.sessionStorage.getItem(KEY) ?? "null") as { profile?: unknown; user?: unknown } | null;
    return own?.profile === profile && typeof own.user === "string" ? keptWithActive(kept, own.user).value ?? kept : kept;
  } catch {
    return kept;
  }
}
