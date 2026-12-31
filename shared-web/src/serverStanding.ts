// Where the server's data is, which the screens of every app on the server
// say in a band over them (continuous replication and standby servers,
// 2026-10-17): moved to another server that took its data over, so what it
// shows is from before the move and changes here aren't kept, with that
// server to open; paused, as a primary that can't reach its backup place
// while its standby may take over, or one handing over to it, so changes wait; or a standby, which takes
// no changes of its own — its own data goes as it takes over — with its
// primary to open. One reading of the server's public settings
// (runtime-config's serverMoved, movedTo, serverPaused and standbyOf) for
// them all: the documents' band reads it so (web/src/lib/runtimeConfigService.ts,
// ServerMovedNotice.tsx), and the services' screens follow it here
// (followServerStanding) and draw the band in their own look and words.
import { anotherServerHere, followServerHere } from "./serverHere";
import { readRuntimeConfig } from "./serverOrigin";

/** The server's standing, as its public settings say it. */
export type ServerStanding = { moved: boolean; movedTo: string; paused: boolean; handingOver: boolean; standbyOf: string };

/**
 * The band a standing shows, null for none: moved, to an address ("" when
 * the server doesn't know it, and the band says to go on at the server that
 * took it over); paused, as it hands over to its standby or can't reach its backup place; or a standby, of an address ("" unknown).
 */
export type StandingBand = { kind: "moved"; address: string } | { kind: "paused"; handingOver: boolean } | { kind: "standby"; address: string };

/**
 * The band over an app's screens: the server's standing, or that another
 * server answers at its address now (serverHere.ts) — the sign-in and what
 * waits to be sent stay here, and go on by themselves once the server is
 * back, with the way to go on with the one that is here instead
 * (goOnWithServerHere).
 */
export type ServerBand = StandingBand | { kind: "another" };

const ORIGIN = /^https?:\/\/[^/\s]+$/u;

/** Reads the standing out of the server's public settings, as they come. */
export function serverStandingOf(config: unknown): ServerStanding {
  const record = config && typeof config === "object" ? config as Record<string, unknown> : {};
  return {
    moved: record.serverMoved === true,
    movedTo: typeof record.movedTo === "string" && ORIGIN.test(record.movedTo) ? record.movedTo : "",
    paused: record.serverPaused === true,
    handingOver: record.serverHandingOver === true,
    standbyOf: typeof record.standbyOf === "string" ? record.standbyOf.slice(0, 300) : "",
  };
}

/** Which band a standing shows: moved before paused before a standby. */
export function serverBandOf(standing: ServerStanding | null): StandingBand | null {
  if (!standing) return null;
  if (standing.moved) return { kind: "moved", address: standing.movedTo };
  if (standing.paused) return { kind: "paused", handingOver: standing.handingOver };
  if (standing.standbyOf) return { kind: "standby", address: /^https?:\/\//u.test(standing.standbyOf) ? standing.standbyOf : "" };
  return null;
}

// A pause ends by itself, so the standing is looked at again this often.
const LOOK_EVERY_MS = 15_000;
// The first look takes the public settings the page read as it started, at most this old (serverOrigin.ts).
const STARTED_WITHIN_MS = 5_000;

const lookers = new Set<() => void>();

/**
 * Follows the server's standing for a screen: read as it starts, every 15
 * seconds while the page is in sight, as it comes back into sight, and at
 * once when a change was refused (lookAtServerStandingNow). heard gets the
 * band, and is called again only when the standing changes, or another server
 * comes to answer at the address or goes; a page behind reads nothing.
 * Returns the stop.
 */
export function followServerStanding(heard: (band: ServerBand | null) => void): () => void {
  let live = true;
  let last = "";
  let band: ServerBand | null = null;
  let another = false;
  let reading = false;
  let first = true;
  const look = async () => {
    if (!live || reading || (typeof document !== "undefined" && document.visibilityState === "hidden")) return;
    reading = true;
    try {
      const config = await readRuntimeConfig(first ? STARTED_WITHIN_MS : 0);
      first = false;
      if (!config) return;
      const standing = serverStandingOf(config);
      const said = JSON.stringify(standing);
      if (live && said !== last) {
        last = said;
        band = serverBandOf(standing);
        if (!another) heard(band);
      }
    } catch {
      // Unanswered, the band stays as it was until the next look.
    } finally {
      reading = false;
    }
  };
  const lookWhenSeen = () => { if (document.visibilityState === "visible") void look(); };
  const lookWhoseServer = () => {
    if (another === anotherServerHere()) return;
    another = !another;
    heard(another ? { kind: "another" } : band);
    if (!another) void look();
  };
  const stopHere = followServerHere(lookWhoseServer);
  const timer = setInterval(() => void look(), LOOK_EVERY_MS);
  document.addEventListener("visibilitychange", lookWhenSeen);
  lookers.add(look);
  lookWhoseServer();
  void look();
  return () => {
    live = false;
    stopHere();
    clearInterval(timer);
    document.removeEventListener("visibilitychange", lookWhenSeen);
    lookers.delete(look);
  };
}

/**
 * Looks at the standing again at once, for a screen whose change the server
 * refused as taking none here (server_moved, server_standby, server_paused):
 * the band comes with the refusal, not up to 15 seconds after it.
 */
export function lookAtServerStandingNow(): void {
  for (const look of [...lookers]) look();
}
