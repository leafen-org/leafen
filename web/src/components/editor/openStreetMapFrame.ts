import { safeUrl } from "./richtextUrlPolicy";

/**
 * OpenStreetMap links and the map each draws in. Its own pages refuse to be
 * framed; the page it gives for a frame (/export/embed.html) draws an area
 * ("bbox") and a pin ("marker"), so a link is drawn as the area it shows:
 * - "#map=<zoom>/<lat>/<lng>", on its first page and on a street's or a
 *   building's (/way/…, /node/…, /relation/…), and the older
 *   "?lat=&lon=&zoom=";
 * - "?mlat=&mlon=", a pin, there with no place named otherwise;
 * - a short link (osm.org/go/…), whose letters are the place and the zoom, and
 *   its "?m", a pin there;
 * - the frame's own page as it is.
 */

type Spot = { lat: number; lng: number; zoom: number };

/** The zoom a pin is shown at where its link names none. */
const PIN_ZOOM = 16;
/** The world's side in px at zoom 0. */
const TILE = 256;
const MOST_LATITUDE = 85.0511;

export function openStreetMapLink(url: URL) {
  const host = url.hostname.replace(/^www\./u, "").toLowerCase();
  return host === "openstreetmap.org" || host === "osm.org";
}

function spotOf(lat: unknown, lng: unknown, zoom: unknown): Spot | null {
  const [north, east, near] = [lat, lng, zoom].map((part) => typeof part === "number" ? part : typeof part === "string" && part.trim() ? Number(part) : NaN);
  return Math.abs(north!) <= 90 && Math.abs(east!) <= 180 && near! >= 0 && near! <= 22
    ? { lat: Math.max(-MOST_LATITUDE, Math.min(MOST_LATITUDE, north!)), lng: east!, zoom: Math.round(near!) } : null;
}

const SHORT_LETTERS = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_~";

/** The place a short link's letters write: three bits of the longitude and of the latitude in each, by turns, and "-" for a zoom between. */
function shortLinkSpot(letters: string): Spot | null {
  let across = 0, up = 0, bits = 0, between = 0;
  for (const letter of letters.replace(/@/gu, "~")) {
    if (letter === "-" || letter === "=") { between += 1; continue; }
    const value = SHORT_LETTERS.indexOf(letter);
    if (value < 0 || bits > 30) return null;
    for (let bit = 5; bit > 0; bit -= 2) {
      across = across * 2 + (value >> bit & 1);
      up = up * 2 + (value >> (bit - 1) & 1);
    }
    bits += 3;
  }
  if (!bits) return null;
  // Fewer letters than whole steps of zoom leave the difference as "-".
  return spotOf(up * 180 / 2 ** bits - 90, across * 360 / 2 ** bits - 180, bits - 8 - (between ? 3 - between % 3 : 0) % 3);
}

/**
 * The area to ask for. The frame draws it at the closest zoom it fits in
 * whole, so it is three quarters of the frame's height, which fits at the
 * link's zoom and not one step closer, and narrow, for a frame in a column.
 */
function shownArea({ lat, lng, zoom }: Spot, height: number) {
  const world = TILE * 2 ** zoom, half = height * 3 / 8 / world, side = Math.min(75 / world, half);
  const y = 0.5 - Math.asinh(Math.tan(lat * Math.PI / 180)) / (2 * Math.PI);
  const latitudeAt = (part: number) => Math.atan(Math.sinh(Math.PI * (1 - 2 * Math.max(0, Math.min(1, part))))) * 180 / Math.PI;
  return [Math.max(-180, lng - side * 360), latitudeAt(y + half), Math.min(180, lng + side * 360), latitudeAt(y - half)].map((edge) => edge.toFixed(6)).join(",");
}

/** The frame, this high, an OpenStreetMap link draws its map in, or null for one that names no place, and for another site's link. */
export function openStreetMapFrame(url: URL, height = 320): string | null {
  if (!openStreetMapLink(url)) return null;
  if (url.pathname === "/export/embed.html") return url.toString();
  const query = url.searchParams, short = /^\/go\/([\w~@=-]+)\/?$/u.exec(url.pathname)?.[1];
  const [, zoom, lat, lng] = /(?:^#|&)map=([\d.]+)\/(-?[\d.]+)\/(-?[\d.]+)/u.exec(url.hash) ?? [];
  const place = (short ? shortLinkSpot(short) : null) ?? spotOf(lat, lng, zoom) ?? spotOf(query.get("lat"), query.get("lon"), query.get("zoom"));
  const pin = spotOf(query.get("mlat"), query.get("mlon"), query.get("zoom") ?? place?.zoom ?? PIN_ZOOM) ?? (short && query.has("m") ? place : null);
  const shown = place ?? pin;
  if (!shown) return null;
  const marker = pin ? `&marker=${pin.lat},${pin.lng}` : "";
  return `https://www.openstreetmap.org/export/embed.html?bbox=${shownArea(shown, height)}&layer=mapnik${marker}`;
}

/** Whether an address is a page of OpenStreetMap's with no map to frame (a building's or its first page without a place): its site refuses it a frame. */
export function openStreetMapPageAlone(raw: unknown) {
  const safe = typeof raw === "string" ? safeUrl(raw.trim()) : null;
  if (!safe || !/^https?:/iu.test(safe)) return false;
  try {
    const url = new URL(safe);
    return openStreetMapLink(url) && !openStreetMapFrame(url);
  } catch {
    return false;
  }
}
