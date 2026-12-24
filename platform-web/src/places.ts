// A place in an app, in the app's own words ("request/42"): the address of the
// app's page says it (/a/<slug>/?open=…), so it can be handed on, come back to
// by the browser's back button and loaded again. The words are the app's to
// read; here they are text and nothing else, put in the address as a value of
// its own and handed to the screen as they came. The server makes the same
// address for the app's worker and its notices (internal/platform/notices.go
// appLink).
import type { Session } from "@leafen/shared-web/authWire.generated";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { pressedInApp } from "./appPress";
import { onlyHere, showOnlyHere, type SaidOnlyHere, type Shows } from "./onlyHere";
import { refusal } from "./refusals";

/** The most bytes a place's words take (internal/platform/notices.go maxNoticeOpen). */
const most = 200;

/** A place a screen names, undefined for what isn't one. */
export const placeNamed = (open: unknown): string | undefined =>
  typeof open === "string" && new TextEncoder().encode(open).length <= most ? open : undefined;

/** The app's page, opened at a place; "" is its first. */
export const placePath = (slug: string, open: string): string => `/a/${slug}/${open ? `?open=${encodeURIComponent(open)}` : ""}`;

const placeHere = () => new URLSearchParams(window.location.search).get("open") ?? "";

export type Places = {
  /** Where in the app its person is now. */
  now: () => string;
  /** Goes to another place, its address in the address bar. */
  go: (open: string) => void;
};

/**
 * Follows where in the app its person is, telling the screen (`heard`) of each
 * place they go to: one it sends them to, and one they go back to. A step the
 * person pressed for is one to come back from; one the screen takes by itself
 * stands in for the last, so no app fills the way back.
 */
export function followPlaces(slug: string, heard: (open: string) => void): Places {
  let now = placeHere(), went = Promise.resolve();
  window.addEventListener("popstate", () => {
    const open = placeHere();
    if (open === now) return;
    now = open;
    heard(open);
  });
  return {
    now: () => now,
    go: (open) => {
      // One after another, as the screen went: each waits for word of its press.
      went = went.then(async () => {
        const pressed = open !== now && await pressedInApp();
        if (open !== now) history[pressed ? "pushState" : "replaceState"](null, "", serverPath(placePath(slug, open)));
        now = open;
        heard(open);
      });
    },
  };
}

/** What a screen that asks for a place's address is told: the server's own, as others open it; none where no one else does. */
export async function placeAddress(slug: string, open: unknown, session: Session, language: string, shows: Shows): Promise<object> {
  const named = placeNamed(open);
  if (named === undefined) return { ok: false, ...refusal(language, typeof open === "string" ? "size" : "request") };
  try {
    const response = await fetchSignedIn(`/a/${slug}/_/link`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ open: named }) }, session);
    const body = (await response.json()) as { url?: unknown; error?: unknown; message?: unknown } & SaidOnlyHere;
    if (body.onlyHere === true) {
      await showOnlyHere(language, body, shows, await pressedInApp());
      return onlyHere(language, body, true);
    }
    return response.ok ? { ok: true, url: body.url } : { ok: false, ...refusal(language, body.error, body.message) };
  } catch {
    return { ok: false, ...refusal(language, "unreachable") };
  }
}
