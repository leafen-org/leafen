/**
 * Google Maps links and the keyless Google frame each draws in, with no
 * key of Leafen's or the person's, each shape of link drawn so:
 * - a place Google knows by its id — a place link carrying it in its data
 *   ("!1s0x…:0x<id>") at the link's zoom or 17, a "cid" link and a short
 *   link once followed at Google's own — its card (name, address, rating,
 *   directions) and red pin;
 * - a place by its name alone (/maps/place/<name>): the name looked up at the
 *   link's zoom or 17, a name that is one place with its card and pin;
 * - a search (/maps?q=…, /maps/search/…): its results, at the zoom Google
 *   picks;
 * - a spot (/maps/@lat,lng,<zoom>z): the map there, with no pin;
 * - an /embed address as it is;
 * - a path Maps has no page at (/maps/nothing): none, the link a plain embed's.
 */

const PLACE_ZOOM = 17;

/** What a Maps page's path goes on with after /maps, beside a spot's "@…" and a view's "data=…". */
const MAPS_PAGES: ReadonlySet<string> = new Set(["place", "search", "dir", "d", "placelists", "contrib", "reserve", "timeline"]);

function mapsHost(url: URL) {
  return url.hostname.replace(/^www\./u, "").toLowerCase();
}

/**
 * A Google Maps short link (maps.app.goo.gl/…, goo.gl/maps/…), what Google's
 * share button gives: its place is known only once the server has followed
 * it (useGoogleMapsShortLink).
 */
export function googleMapsShortLink(url: URL) {
  const host = mapsHost(url);
  return host === "maps.app.goo.gl" || (host === "goo.gl" && url.pathname.startsWith("/maps/"));
}

/**
 * A Google Maps page's own address: google.com/maps…, maps.google.com/maps…,
 * and maps.google.com/?cid=… or ?q=…, where a short link passes on its way.
 */
export function googleMapsPageLink(url: URL) {
  const host = mapsHost(url);
  return ((host === "google.com" || host === "maps.google.com") && url.pathname.startsWith("/maps"))
    || (host === "maps.google.com" && url.pathname === "/" && (url.searchParams.has("cid") || url.searchParams.has("q")));
}

const decodedPart = (part: string) => {
  try {
    return decodeURIComponent(part.replace(/\+/gu, " "));
  } catch {
    return part;
  }
};

/** The zoom a link's "@lat,lng,<zoom>z" part names, rounded; none without one. */
function linkZoom(parts: readonly string[]) {
  for (const part of parts) {
    const zoom = /^@-?\d+(?:\.\d+)?,-?\d+(?:\.\d+)?,(\d+(?:\.\d+)?)z$/u.exec(part)?.[1];
    if (zoom) return Math.round(Number(zoom));
  }
  return undefined;
}

/** Google's id for a place a link's data names ("!1s0x…:0x<id>"), in decimal ("cid"). */
function placeId(parts: readonly string[]) {
  const hex = /!1s0x[\da-f]+:0x([\da-f]+)/iu.exec(parts.join("/"))?.[1];
  return hex && /[1-9a-f]/iu.test(hex) ? BigInt(`0x${hex}`).toString() : undefined;
}

const keyless = (query: Record<string, string>) => `https://maps.google.com/maps?${new URLSearchParams({ ...query, ie: "UTF8", output: "embed" })}`;

/** The keyless frame a Google Maps page link draws in, or null for another link. */
export function googleMapsFrame(url: URL): string | null {
  if (!googleMapsPageLink(url)) return null;
  if (url.pathname.includes("/embed")) return url.toString();
  // One of a browser's several accounts names itself first (/maps/u/1/place/…): the page is what follows.
  const parts = url.pathname.replace(/^\/maps\/u\/\d+(?=\/|$)/u, "/maps").split("/").filter(Boolean);
  // A "cid" link, as a short link leads to, at the zoom Google picks.
  const cid = url.searchParams.get("cid");
  if (cid && /^\d+$/u.test(cid)) return keyless({ cid });
  const zoom = linkZoom(parts);
  const id = placeId(parts);
  if (id) return keyless({ cid: id, z: String(zoom ?? PLACE_ZOOM) });
  const kind = parts[0] === "maps" ? parts[1] : undefined;
  if (kind === "place" && parts[2]) return keyless({ q: decodedPart(parts[2]), z: String(zoom ?? PLACE_ZOOM) });
  if (kind === "search" && parts[2]) return keyless({ q: decodedPart(parts[2]) });
  const query = url.searchParams.get("q");
  if (query) return keyless({ q: query });
  const spot = kind?.startsWith("@") ? /^@(-?\d+(?:\.\d+)?),(-?\d+(?:\.\d+)?)/u.exec(kind) : null;
  if (spot) return keyless({ ll: `${spot[1]},${spot[2]}`, z: String(zoom ?? PLACE_ZOOM) });
  if (kind && !MAPS_PAGES.has(kind) && !/^(?:@|data=)/u.test(kind)) return null;
  // Another Maps page (directions, a list) by its path, close up.
  return keyless({ q: decodedPart(url.pathname), z: String(PLACE_ZOOM) });
}
