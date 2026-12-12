import type { Dispatch, SetStateAction } from "react";
import type { AdministratorSettings } from "@/administratorWire.generated";
import { saveUpdateSeen } from "@/lib/displayPreferences";
import type { Session } from "@/types";

// A newer Leafen marks the lines to Server admin → Updates — the services'
// "Server admin" link, the settings' "Server admin" line and the page's
// Updates section — as the server says for the administrator reading
// (updates.marked, internal/app/account_update_seen.go): until they open
// Updates while it is out, a newer one marking them again, and a security
// release until the server runs it. Each screen draws its mark from that.

// The versions this page has told the server were seen, by account: one the
// server refused marks the lines again, and isn't told again until the page
// opens anew.
const told = new Set<string>();

/**
 * Updates shown: the newer version it names is seen by this administrator.
 * Its marks go at once — a security release's stay — and the server keeps it
 * for their other screens and devices; a save it refused marks them again.
 */
export function noteUpdatesSeen(session: Session, settings: AdministratorSettings,
  setSettings: Dispatch<SetStateAction<AdministratorSettings | null>>) {
  const { updates } = settings;
  const version = updates.latestVersion;
  const key = `${session.user.id}\n${version}`;
  if (!updates.newer || !version || updates.seenVersion === version || told.has(key)) return;
  told.add(key);
  const before = { seenVersion: updates.seenVersion, marked: updates.marked };
  const shown = (current: AdministratorSettings | null, change: Partial<AdministratorSettings["updates"]>) => (
    current && current.updates.latestVersion === version ? { ...current, updates: { ...current.updates, ...change } } : current);
  setSettings((current) => shown(current, { seenVersion: version, marked: current?.updates.security === true }));
  void saveUpdateSeen(session, version).catch(() => {
    setSettings((current) => (current?.updates.seenVersion === version ? shown(current, before) : current));
  });
}
