import { listProfiles, reachedAt } from "./profileRegistry";
import { fetchRuntimeConfig } from "./runtimeConfigService";
import { serverIdentity } from "./serverOrigin";

// The default names (aliases, internal/app/server_name.go) of the servers
// this device already knows, so a server set up from here isn't given one of
// them: its first setup's claim names them (lib/firstAdministratorStart.ts),
// and the server picks another where its own is among them. The device knows
// each server its page keeps (profileRegistry.ts — in a packaged app every
// server of the app), the page's own, and those another server's page handed
// over on the way here: a server's page is its own origin, and knows only
// what reached it. Only the default words go — nothing of the servers'
// addresses or the names their people gave them.

const ALIAS = /^[a-z]{1,30}$/u;
// As many as a first setup reads (maxKnownServerAliases).
const MOST = 1024;
const HANDED_KEY = "leafen:handed-server-aliases";

function aliasesOf(values: unknown): string[] {
  if (!Array.isArray(values)) return [];
  return [...new Set(values.filter((value): value is string => typeof value === "string" && ALIAS.test(value)))].slice(0, MOST);
}

/** The aliases of the servers this page keeps, but the one at `server`. */
function keptBeside(server: string): string[] {
  return listProfiles().filter((profile) => profile.id !== server && reachedAt(profile) !== server).map((profile) => profile.serverAlias);
}

function handed(): string[] {
  try {
    return aliasesOf(JSON.parse(sessionStorage.getItem(HANDED_KEY) ?? "[]"));
  } catch {
    return [];
  }
}

/** What this page hands the page of the server at `target` on the way there: the aliases it knows, its own server's too. */
export function aliasesToHand(target: string): string[] {
  const own = serverIdentity() === target ? "" : fetchRuntimeConfig.loaded()?.serverAlias ?? "";
  return aliasesOf([...keptBeside(target), own, ...handed()]);
}

/** Keeps the aliases another server's page handed over (aliasesToHand), for this tab. */
export function keepHandedAliases(values: unknown): void {
  const aliases = aliasesOf([...handed(), ...aliasesOf(values)]);
  if (aliases.length === 0) return;
  try {
    sessionStorage.setItem(HANDED_KEY, JSON.stringify(aliases));
  } catch {
    // A tab that keeps nothing sets its server up knowing the servers its own page keeps.
  }
}

/** The aliases a server set up here keeps clear of: every other server's this device knows. */
export function knownServerAliases(): string[] {
  return aliasesOf([...keptBeside(serverIdentity()), ...handed()]);
}
