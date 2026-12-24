// How the server's earlier address sends a request on to the new one, for every
// app's page that asks (serverMoved.ts, web/src/lib/serverMoveCheck.ts).

/**
 * Where a request's answer came from, when that is the same place at another
 * address: how the server's old address forwards one.
 */
export function forwardedTo(asked: string, answeredAt: string): URL | null {
  const from = new URL(asked, window.location.href);
  const to = new URL(answeredAt);
  return to.origin !== from.origin && to.pathname === from.pathname && to.search === from.search ? to : null;
}

/** Whether the page's sign-in may go to that address: never from an https one down to a plain one, where the page's own move takes it over. */
export const signInMayGoTo = (to: URL): boolean => to.protocol === "https:" || window.location.protocol !== "https:";
