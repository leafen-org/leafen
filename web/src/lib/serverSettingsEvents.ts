import { administratorErrorCodes } from "@/administratorWire.generated";
import { useEffect, useRef } from "react";
import { readAfterOwnWrites } from "./ownWritesInFlight";
import { endSharedReads } from "./sameTaskReads";

// The server's settings changed elsewhere — by an agent, in another tab or
// on another device, from the command line, or as remote access came up or
// went down by itself — while an administrator's screen is open: its change
// socket says so (useWorkspaceChangeFollow.ts; server_settings_follow.go),
// and what shows them reads them again: the settings the window's server
// sections start from (useAdministratorAccess.ts), the sections that read their own
// (useSettingsReadAgain.ts), and remote access in place (AdministratorTunnel.tsx).
// (2026-11-29: an agent turned remote access on while its section was open,
// and the section said "off" until the settings were opened again.)

const SERVER_SETTINGS_CHANGED_EVENT = "leafen:server-settings-changed";

// A change this tab made itself comes back the same way a moment later: the
// screen that made it already shows it, so what reads again on its own skips
// it rather than drawing the section anew over what that change showed (a
// new account's first link, a notice).
const OWN_CHANGE_ECHO_MS = 3_000;
let ownChangeAt = 0;

/** Notes a change to the server's administration this tab's request made, as it lands. */
export function noteOwnServerSettingsChange(path: string) {
  if (path.startsWith("/admin/")) ownChangeAt = Date.now();
}

/** Whether this tab changed the server's settings itself a moment ago. */
export function ownServerSettingsChangeJustMade() {
  return Date.now() - ownChangeAt < OWN_CHANGE_ECHO_MS;
}

/**
 * Says the server's settings changed: as the socket said, or (`missed`) as
 * the screen comes back with what it may have missed while none listened,
 * which reads again only what reads in place. `told`: the socket says itself
 * what changed of what it tells of, so only what it doesn't tell of whole —
 * the accounts that signed up, how a backup went — is read again.
 */
export function announceServerSettingsChanged(missed = false, told = false) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent(SERVER_SETTINGS_CHANGED_EVENT, { detail: { missed, told } }));
}

// An administration's route refused the account as no administrator: its
// screen still showed the server's sections, so whether it administers the
// server is read again — at most once in a while, whatever keeps asking —
// and an open window drops what it no longer may (useAdministratorAccess.ts).
const ADMINISTRATION_REFUSED_PAUSE_MS = 5_000;
let administrationRefusedAt = -Infinity;

/** Called with each failed answer's code (apiTransport.ts): one refusing the account an administration's route says so. */
export function noteAdministrationRefused(code: string) {
  if (code !== administratorErrorCodes.administratorNotFound) return;
  const now = Date.now();
  if (now - administrationRefusedAt < ADMINISTRATION_REFUSED_PAUSE_MS) return;
  administrationRefusedAt = now;
  // Read anew, not from an answer of the account's state given before the refusal (lib/sameTaskReads.ts).
  endSharedReads();
  announceServerSettingsChanged();
}

/** `toldWhole`: the socket tells of every change to what `listener` reads, so a screen coming back told what changed reads none of it. */
export function onServerSettingsChanged(listener: (missed: boolean) => void, toldWhole = false): () => void {
  if (typeof window === "undefined") return () => {};
  const heard = (event: Event) => {
    const { missed, told } = (event as CustomEvent<{ missed?: boolean; told?: boolean }>).detail ?? {};
    if (!told || !toldWhole) listener(missed === true);
  };
  window.addEventListener(SERVER_SETTINGS_CHANGED_EVENT, heard);
  return () => window.removeEventListener(SERVER_SETTINGS_CHANGED_EVENT, heard);
}

/**
 * Calls `listener` as the server says the settings changed, once this tab's
 * writes on their way have landed: not for the echo of a change it made
 * itself, which its screen shows, nor for what it missed.
 */
export function onServerSettingsChangedElsewhere(listener: () => void): () => void {
  const heard = readAfterOwnWrites(() => { if (!ownServerSettingsChangeJustMade()) listener(); });
  return onServerSettingsChanged((missed) => { if (!missed) heard(); });
}

/** Calls the latest `follow` whenever the server's settings changed elsewhere. */
export function useServerSettingsFollow(follow: () => void) {
  const latest = useRef(follow);
  latest.current = follow;
  useEffect(() => onServerSettingsChanged(() => latest.current()), []);
}
