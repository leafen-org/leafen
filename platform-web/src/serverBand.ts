// Where the server's data is, as every app on the server says it (shared-web
// serverStanding.ts), over an installed app's screen: moved to another server,
// so changes here aren't kept, with this same page there to open; paused; or a
// standby. Someone with an account reads it in the words of every other
// service's band. A guest, who knows of no server and no administrator, reads
// that the page moved, in place of what they came for or over the screen they
// had open, and goes on at the new address: a booking opened by the link in a
// mail is there as it was. They were told that too many people were here
// (2026-12-29).
//
// A guest's link carries its secret after "#". It leaves for the new address
// only as they press, is written nowhere, and isn't sent where it would go
// less safely than it came: from https to http.
import { signInAddress } from "@leafen/shared-web/commonSignIn";
import { readRuntimeConfig } from "@leafen/shared-web/serverOrigin";
import { followServerStanding, serverBandOf, serverStandingOf, type ServerBand } from "@leafen/shared-web/serverStanding";
import { element, failureLine } from "./parts";
import { onAway } from "./serverAway";
import { withNames, wordsIn } from "./words";

/** What a guest came by: their link's secret, "" at the app's own address; `lost` where they came by one this page no longer has. */
export type CameBy = { secret?: string; lost?: boolean };

/** This page at another address of the server's, undefined where it can't be opened there, or not as safely as it came. */
function pageAt(address: string, secret = ""): string | undefined {
  let there: URL;
  try {
    there = new URL(address);
  } catch {
    return undefined;
  }
  if (!["https:", "http:"].includes(there.protocol) || there.username || there.password) return undefined;
  if (secret && there.protocol === "http:" && window.location.protocol !== "http:") return undefined;
  there.pathname = window.location.pathname;
  there.search = window.location.search;
  there.hash = secret;
  return there.href;
}

type Said = { line: string; go?: { label: string; to: string } };

/** What the band says to someone with an account, in every service's words. */
function toMember(band: ServerBand, language: string): Said {
  const text = wordsIn(language, "server");
  if (band.kind === "paused") return { line: band.handingOver ? text.handingOver : text.paused };
  // The sign-in side there lets go of this one first (web/src/lib/anotherServer.ts).
  if (band.kind === "another") return { line: text.another, go: { label: text.anotherGo, to: signInAddress() } };
  const to = band.address ? pageAt(band.address) : undefined;
  if (band.kind === "moved") return to ? { line: text.moved, go: { label: text.openMoved, to } } : { line: text.movedNoAddress };
  return to ? { line: withNames(text.standbyOf, { address: band.address }), go: { label: text.openPrimary, to } } : { line: text.standby };
}

/** What it says to a guest. */
function toGuest(band: ServerBand, language: string, came: CameBy): Said {
  const text = wordsIn(language, "guest");
  if (band.kind !== "moved") return { line: text.notNow };
  if (came.lost) return { line: text.movedLink };
  const to = band.address ? pageAt(band.address, came.secret) : undefined;
  return to ? { line: text.moved, go: { label: text.openMoved, to } } : { line: text.movedNoAddress };
}

/** The button that goes there. Its address is no link's, which a browser shows, keeps and hands on. */
function goButton({ label, to }: NonNullable<Said["go"]>): HTMLButtonElement {
  const button = element("button", label);
  button.type = "button";
  button.dataset.serverGo = "";
  button.addEventListener("click", () => window.location.assign(to));
  return button;
}

let standing: HTMLElement | undefined;

/** Draws the band over the page, in place of the one that stood there; none for null. */
function draw(band: ServerBand | null, said: (band: ServerBand) => Said): void {
  standing?.remove();
  standing = undefined;
  if (!band) return;
  const { line, go } = said(band);
  standing = element("div", undefined, "server-band");
  standing.setAttribute("role", "alert");
  standing.dataset.serverBand = band.kind;
  standing.append(element("p", line), ...(go ? [goButton(go)] : []));
  document.body.prepend(standing);
}

/** Follows the server's standing over the screen of someone with an account. */
export function followAsMember(language: string): void {
  followServerStanding((band) => draw(band, (each) => toMember(each, language)));
}

/**
 * Says it over a guest's screen once something they did was refused for it,
 * and follows it from then till it is over. A guest's page asks for the
 * standing at no other time: an app's guests may be many.
 */
export function followAsGuest(language: string, came: CameBy): void {
  let stop: (() => void) | undefined;
  onAway(() => {
    stop ??= followServerStanding((band) => {
      draw(band, (each) => toGuest(each, language, came));
      if (band) return;
      stop?.();
      stop = undefined;
    });
  });
}

/**
 * What stands in place of the app where the server, refusing a guest's visit
 * as one that is too busy does (503), lets no one begin one; undefined where
 * it is only busy. `again` tries once more.
 */
export async function awayLine(language: string, came: CameBy, again: () => void): Promise<HTMLElement | undefined> {
  const config = await readRuntimeConfig();
  const band = config ? serverBandOf(serverStandingOf(config)) : null;
  if (!band) return undefined;
  const { line, go } = toGuest(band, language, came);
  const drawn = failureLine(line, band.kind === "moved" ? undefined : { label: wordsIn(language, "main").again, run: again });
  drawn.dataset.serverBand = band.kind;
  if (go) drawn.append(goButton(go));
  return drawn;
}
