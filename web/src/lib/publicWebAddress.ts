import { hostReach } from "./addressReach";

// What the server sends to (outbound_public_network_policy.go
// normalizeOutboundPublicURL): an address on the open internet, not this
// computer or a private network, with no name and password and no "#".

/** An address of no one machine out there: every machine's, none's, or a group's. */
function noMachine(host: string) {
  const parts = /^(\d{1,3})\.\d{1,3}\.\d{1,3}\.\d{1,3}$/u.exec(host);
  if (parts) return Number(parts[1]) >= 224;
  return host.includes(":") && /^\[?ff[0-9a-f]{2}:/u.test(host);
}

/**
 * What keeps the server from sending to an address: "invalid", no http or
 * https address it takes; "notPublic", one on this computer or its network,
 * by its number or by a name the internet gives no one (addressReach.ts).
 */
export function webAddressFault(value: string): "invalid" | "notPublic" | null {
  let url: URL;
  try {
    url = new URL(value.trim());
  } catch {
    return "invalid";
  }
  if (url.protocol !== "https:" && url.protocol !== "http:" || !url.hostname || url.username || url.password || url.hash) return "invalid";
  if (hostReach(url.hostname) !== "") return "notPublic";
  return noMachine(url.hostname) ? "invalid" : null;
}

/** Whether the server would send to this http or https address. */
export const publicWebAddress = (value: string) => webAddressFault(value) === null;
