/**
 * An address an app reaches, as its administrator reads it. A manifest may name
 * every name of a site ("https://*.example.com/"), whose star a browser's own
 * reading of an address writes "%2A". Letters that stand for others stay as that
 * reading writes them ("xn--…"), so that no name passes for another.
 */
function read(address: string) {
  try {
    const { protocol, host, pathname } = new URL(address);
    return { protocol, host: host.replace(/^%2a\./iu, "*."), path: pathname === "/" ? "" : pathname };
  } catch {
    return undefined;
  }
}

/** A host and path for a line; an address not of https is as given, its scheme and all. */
export function outsideAddress(address: string): string {
  const parsed = read(address);
  return parsed?.protocol === "https:" ? `${parsed.host}${parsed.path}` : address;
}

/** An address's host and port; what isn't an address is what it is called, or as given. */
export function outsideHost(address: string, called = address): string {
  return read(address)?.host || called;
}
