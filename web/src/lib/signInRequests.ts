// The requests about who is signed in where: a sign-in itself, its end, the
// codes and keys that let another device, an app or another server's page in,
// and an invitation the account takes. They say nothing of what this device
// keeps a copy of, so they don't name the history its copies are from
// (lib/dataEpoch.ts), and a server whose data was replaced since — a restore
// — answers them as ever, before the person has said what becomes of the
// copies or after they put it off. Refused as a change made to the copies
// is, the person's own device link and invitation read as someone else's,
// another server's page was told its list is off, and a sign-out left the
// sign-in open on the server for good.
const SIGN_IN_REQUEST = /^\/(?:auth|local-owner|account\/(?:sessions|device-codes|switcher-keys|app-sign-in))(?:[/?]|$)/u;

/** Whether a request to `path` (under the API root) is about who is signed in where, and not about this device's copies. */
export function isSignInRequest(path: string): boolean {
  return SIGN_IN_REQUEST.test(path);
}

// The requests that look after the server itself: its backups, a restore and
// taking one back, its standby, a move to another server, its update. What
// this device keeps a copy of has no part in them, and they are what an
// administrator presses when the data went wrong: refused for the copies'
// history, a second restore pressed and confirmed did nothing but bring up
// the question about the copies (2026-12-30).
const SERVER_CARE_REQUEST = /^\/admin\/(?:backups|server-move|server-version)(?:[/?]|$)/u;

/** Whether a request to `path` (under the API root) is a change to what this device keeps copies of, so that a write names the history they are from (lib/dataEpoch.ts). */
export function namesCopiesHistory(path: string): boolean {
  return !isSignInRequest(path) && !SERVER_CARE_REQUEST.test(path);
}
