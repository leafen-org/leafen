// A place an address names to go on to or back to — the sign-in's "next", the
// settings' "from", the agent window's — is written by whoever wrote the
// address: a link in a mail as well as Leafen's own page. Each is read here,
// the one way, as a place of this server's or none.

const HERE = "https://here.invalid";

/**
 * The place a path names, read as the browser reads it, or null for one that
 * leads anywhere else: "/\host" and "//host" are another site's, and so is a
 * path that reads as one — "/a/..//host" is this server's "//host", which
 * taken by its path alone, as the page goes on to it, is the other site.
 */
export function placeHere(value: unknown): URL | null {
  if (typeof value !== "string" || !value.startsWith("/")) return null;
  try {
    const place = new URL(value, HERE);
    return place.origin === HERE && !place.pathname.startsWith("//") ? place : null;
  } catch {
    return null;
  }
}
