import { useEffect, useSyncExternalStore } from "react";
import { request } from "@/apiTransport";
import { loadSession } from "./authSessionStore";
import { coverCredit } from "./coverCredit";
import { isActiveServerOrigin, serverPath } from "./serverOrigin";
import { answeredUnlessAway, isServerUnreachable, retryWhenServerMayAnswer, triesInRow } from "./serverReach";
import { subscribeSessionGenerationReset } from "./sessionGeneration";

// A picture another site keeps — a picture block's, a bookmark's, a cover,
// an icon, a file a row names — is never asked of that site by the reader's
// browser, which would tell it their address and when they read. Every place
// that draws one asks here where to: the server reads it once for everyone
// and shows it at an address of its own (outside_image_ask.go). Those drawn
// together are asked about together, and the server answers as it has each,
// so a page's pictures on their way from a slow site hold one connection.
//
// What stays the browser's own: a picture on the reader's own network, which
// the server leaves to it; and a photo picked from Unsplash, whose terms ask
// an app to show it from Unsplash's own addresses (CoverCredit credits it).
// Where a picture leads — its link, its original — is its own address always.

/**
 * Where a picture shows: "" while it isn't known, `failedStatus` over 0 where
 * there is none, `off` where the server reaches no site outside its network,
 * `away` while the server itself can't be asked.
 */
export type PicturePlace = { readonly url: string; readonly failedStatus: number; readonly off?: boolean; readonly away?: boolean };

type Answer = { pictures: Record<string, { shown?: string; own?: boolean; failed?: number; off?: boolean }> };

const NOT_KNOWN: PicturePlace = { url: "", failedStatus: 0 };
const NOT_ASKED: PicturePlace = { url: "", failedStatus: 0, away: true };
// The most asked about at once, as the server takes (outsidePicturesAskMost).
const ASK_MOST = 100;
// A picture not to be had is asked about again this much later, where it is drawn anew.
const FAILED_KEPT_MS = 60_000;
// How soon an answer that told nothing is asked for again.
const AGAIN_MS = 1_000;
const KNOWN_MOST = 5_000;

const known = new Map<string, PicturePlace & { until: number }>();
// The signatures the server gave for the pictures of the published pages read here.
const signatures = new Map<string, string>();
// Each picture waited for, and by how many places; those asked about longest ago first.
const wanted = new Map<string, number>();
const listeners = new Set<() => void>();
const tries = triesInRow();
let timer = 0;
let asking: AbortController | null = null;
let stopRetry: (() => void) | null = null;
// Whether the server could last not be asked.
let away = false;

/** Whether a picture's address is another site's, to be shown by the server. */
export function isOutsidePicture(address: string): boolean {
  if (!/^https?:\/\//iu.test(address)) return false;
  try {
    const { origin } = new URL(address);
    return origin !== window.location.origin && !isActiveServerOrigin(origin) && !coverCredit(address);
  } catch {
    return false;
  }
}

function tell() {
  for (const listener of [...listeners]) listener();
}

function hear(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

function keep(address: string, url: string, failedStatus: number, off = false) {
  known.delete(address);
  known.set(address, { url, failedStatus, off, until: failedStatus ? Date.now() + FAILED_KEPT_MS : Number.POSITIVE_INFINITY });
  for (const oldest of known.keys()) {
    if (known.size <= KNOWN_MOST) break;
    if (!wanted.has(oldest)) known.delete(oldest);
  }
}

function askSoon(after = 0) {
  if (timer) window.clearTimeout(timer);
  timer = window.setTimeout(() => void ask(), after);
}

async function ask() {
  timer = 0;
  stopRetry?.();
  stopRetry = null;
  // One asked already is asked again with the new ones: the server goes on reading what it began.
  asking?.abort();
  asking = null;
  const asked = [...wanted.keys()].filter((address) => !known.has(address)).slice(0, ASK_MOST);
  if (!asked.length) return;
  const controller = new AbortController();
  asking = controller;
  const answer = request<Answer>("/outside-image/addresses", {
    method: "POST",
    body: JSON.stringify({ pictures: asked.map((url) => ({ url, ...(signatures.has(url) ? { t: signatures.get(url) } : {}) })) }),
    signal: controller.signal,
  }, loadSession() ?? undefined);
  try {
    await answeredUnlessAway(answer);
  } catch (error) {
    if (controller.signal.aborted) return;
    if (isServerUnreachable(error)) {
      if (!away) {
        away = true;
        tell();
      }
      stopRetry = retryWhenServerMayAnswer(() => askSoon(), tries);
      // Another request's failure may have said so while this one's answer was on its way.
      void answer.then((late) => { if (!controller.signal.aborted) take(asked, late); }, () => undefined);
      return;
    }
    asking = null;
    for (const address of asked) keep(address, "", 502);
    tell();
    askAboutTheRest(true);
    return;
  }
  if (!controller.signal.aborted) take(asked, await answer);
}

// Keeps and tells what the server said of those it was asked about.
function take(asked: string[], answer: Answer) {
  asking = null;
  stopRetry?.();
  stopRetry = null;
  tries.inRow = 0;
  const back = away;
  away = false;
  let told = false;
  for (const address of asked) {
    const place = answer.pictures[address];
    if (!place) {
      // Not read yet: asked about again after the others.
      const places = wanted.get(address);
      if (places) { wanted.delete(address); wanted.set(address, places); }
      continue;
    }
    told = true;
    // A drawing's address may name a part of it.
    const part = /#.+$/u.exec(address)?.[0] ?? "";
    keep(address, place.shown ? `${serverPath(place.shown)}${part}` : place.own ? address : "", place.shown || place.own ? 0 : place.failed || 502, place.off);
  }
  if (told || back) tell();
  askAboutTheRest(told);
}

function askAboutTheRest(told: boolean) {
  if ([...wanted.keys()].some((address) => !known.has(address))) askSoon(told ? 0 : AGAIN_MS);
}

/** Has the picture asked about, until it is let go. */
function want(address: string) {
  const had = known.get(address);
  if (had && had.until <= Date.now()) {
    known.delete(address);
    tell();
  }
  wanted.set(address, (wanted.get(address) ?? 0) + 1);
  if (!known.has(address)) askSoon();
  return () => {
    const places = (wanted.get(address) ?? 1) - 1;
    if (places > 0) wanted.set(address, places);
    else wanted.delete(address);
  };
}

/** Where a picture on another site shows; null for any other address, which shows as it is. */
export function useOutsidePicture(address: string): PicturePlace | null {
  const outside = isOutsidePicture(address);
  const place = useSyncExternalStore(hear, () => outside ? known.get(address) ?? (away ? NOT_ASKED : NOT_KNOWN) : null);
  useEffect(() => outside ? want(address) : undefined, [address, outside]);
  return place;
}

/**
 * What the server said of a picture of another site's it couldn't show, for
 * the place that says so; null where that isn't why it isn't shown. It asks
 * nothing: the place that draws the picture has.
 */
export function useUnreadOutsidePicture(address: string): PicturePlace | null {
  const place = useSyncExternalStore(hear, () => known.get(address));
  return place?.failedStatus ? place : null;
}

/**
 * Where a picture that isn't shown opens as its site gives it: its own web
 * address, "" for a file of this server's and for an address of another kind.
 */
export function pictureOriginalHref(address: string): string {
  if (!/^https?:\/\//iu.test(address)) return "";
  try {
    const url = new URL(address);
    return url.origin === window.location.origin || isActiveServerOrigin(url.origin) ? "" : url.href;
  } catch {
    return "";
  }
}

/** Where a picture shows, once that is known: its own address if it isn't another site's, "" for none. */
export function pictureShownAt(address: string, signal?: AbortSignal): Promise<string> {
  if (!isOutsidePicture(address)) return Promise.resolve(address);
  return new Promise((resolve) => {
    const letGo = want(address);
    const done = (url: string) => {
      stopHearing();
      letGo();
      signal?.removeEventListener("abort", stop);
      resolve(url);
    };
    const look = () => {
      const place = known.get(address);
      if (place) done(place.url);
    };
    const stop = () => done("");
    const stopHearing = hear(look);
    signal?.addEventListener("abort", stop, { once: true });
    if (signal?.aborted) stop();
    else look();
  });
}

/**
 * An answer read without a sign-in — a published page's, a form's — with the
 * signatures it came with kept (public_content_pictures.go), by which a
 * visitor asks where its pictures show.
 */
export async function withItsPictures<Answer extends { pictures?: Record<string, string> }>(read: Promise<Answer>): Promise<Answer> {
  const answer = await read;
  for (const [address, signature] of Object.entries(answer.pictures ?? {})) {
    if (!signatures.has(address) && known.get(address)?.failedStatus) known.delete(address);
    signatures.set(address, signature);
  }
  return answer;
}

// Another sign-in or server has its own addresses for them.
subscribeSessionGenerationReset(() => {
  asking?.abort();
  asking = null;
  known.clear();
  tell();
  if (wanted.size) askSoon();
});
