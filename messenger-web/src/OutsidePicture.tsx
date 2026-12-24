// A picture another site keeps — an app's, in its blocks, its cards or under
// the name it posts by, or one a canvas names — drawn from the server, which
// reads it for everyone: the reader's browser never asks that site itself, so
// it learns neither who reads nor when. Those drawn together are asked about
// together, where the pages ask too (the server's outside-image/addresses),
// and the server answers as it has each: pictures on their way from slow
// sites hold one of the browser's few connections to this server, not all of
// them, and the rest of the messenger goes on meanwhile.
import { useEffect, useState, useSyncExternalStore, type ImgHTMLAttributes } from "react";

import { serverOrigin, serverPath } from "@leafen/shared-web/serverOrigin";
import { API_ROOT, fetchSignedIn } from "@leafen/shared-web/signedInRequests";

import { PictureNotRead, originalOf } from "./PictureNotRead";

// Where the server shows each, "" for one it can't: an address it gave stays.
const known = new Map<string, string>();
// Each waited for, by how many places draw it; those asked about longest ago first.
const wanted = new Map<string, number>();
const listeners = new Set<() => void>();
let timer = 0;
let asking: AbortController | null = null;
// Whether the server reached no other site as it was last asked.
let off = false;

// The most asked about at once, as the server takes; how soon after an answer
// that told nothing, and after a call that failed.
const MOST = 100;
const SOON_MS = 1000;
const AGAIN_MS = 5000;

type Place = { shown?: string; off?: boolean };

function askSoon(after = 0) {
  window.clearTimeout(timer);
  timer = window.setTimeout(() => void ask(), after);
}

async function ask() {
  // One asked already is asked again with the new ones: the server goes on
  // reading what it began.
  asking?.abort();
  asking = null;
  const asked = [...wanted.keys()].filter((one) => !known.has(one)).slice(0, MOST);
  if (asked.length === 0) return;
  const mine = (asking = new AbortController());
  let told = 0;
  let went = false;
  try {
    const response = await fetchSignedIn(`${API_ROOT}/outside-image/addresses`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ pictures: asked.map((url) => ({ url })) }),
      signal: mine.signal,
    });
    went = response.ok;
    const places = went ? ((await response.json()) as { pictures: Record<string, Place> }).pictures : {};
    for (const one of asked) {
      const place = places[one];
      if (!place) {
        // Not read yet: asked about again after the others.
        const drawn = wanted.get(one);
        if (drawn) (wanted.delete(one), wanted.set(one, drawn));
        continue;
      }
      told += 1;
      off = place.off === true;
      // One on the reader's own network isn't read from here either: an app
      // would have their browser ask what stands there.
      known.set(one, place.shown ?? "");
    }
  } catch {
    if (mine.signal.aborted) return;
  }
  if (asking === mine) asking = null;
  if (told) listeners.forEach((listener) => listener());
  if ([...wanted.keys()].some((one) => !known.has(one))) askSoon(told ? 0 : went ? SOON_MS : AGAIN_MS);
}

/** Has a picture asked about, until the place that draws it is gone. */
function want(address: string) {
  wanted.set(address, (wanted.get(address) ?? 0) + 1);
  // Those drawn together are asked about together.
  if (!known.has(address)) askSoon();
  return () => {
    const places = (wanted.get(address) ?? 1) - 1;
    if (places > 0) wanted.set(address, places);
    else wanted.delete(address);
  };
}

function heard(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

/** Where a picture opens without its site being asked: one the server keeps
 * as it is, another's once the server said where; undefined until then, and
 * "" for none. */
export function usePicture(address?: string | null): string | undefined {
  const given = address?.trim() ?? "";
  const outside = /^https?:/i.test(given) && !given.startsWith(`${serverOrigin()}/`);
  const here = useSyncExternalStore(heard, () => known.get(given));
  useEffect(() => (outside ? want(given) : undefined), [given, outside]);
  if (outside) return here && serverPath(here);
  if (given.startsWith("/") && !given.startsWith("//")) return serverPath(given);
  return given.startsWith(`${serverOrigin()}/`) ? given : "";
}

/** A picture by its address, wherever it is kept: its words for what it
 * shows stand in for one that can't be shown. One another site keeps that has
 * room for it (roomy; not an icon or a face) says the server couldn't read it
 * and opens the picture itself (PictureNotRead). */
export function Picture({ address, alt, roomy, onError, ...rest }: { address?: string | null; alt: string; roomy?: boolean } & Omit<ImgHTMLAttributes<HTMLImageElement>, "src" | "alt">) {
  const here = usePicture(address);
  const [failed, setFailed] = useState("");
  const original = roomy && (here === "" || (here !== undefined && failed === here)) ? originalOf(address) : "";
  if (original) return <PictureNotRead original={original} alt={alt} off={off} />;
  if (here === "") return alt ? <span className={rest.className}>{alt}</span> : null;
  // Until its address is known it has no words yet, so they don't flash by.
  return <img {...rest} src={here} alt={here ? alt : ""} onError={(event) => (here && setFailed(here), onError?.(event))} />;
}
