// What stands before the site of an address a browser goes to: it takes any number of slashes, either way, and none.
const BEFORE_SITE = /^\s*(?:(?:https?|wss?|ftp):[\\/]*|[\\/]{2,})/iu;
const MAIL = /@([^@\s\\/]+)$/u;
const SCHEME = /^\s*[a-z][a-z0-9+.-]*:/iu;

const TURNING = /[\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/gu;
const PASSED_OVER = /^[\u0000-\u0020]+|[\u0000-\u0020]+$|[\t\n\r]/gu;
const UNSEEN = /[\u0000-\u001f\u007f-\u009f\u00ad\u061c\u180e\u200b-\u200f\u2028-\u202e\u2060-\u206f\ufeff\ufff9-\ufffb]/gu;

/** A name that came with a file, without what turns the letters after it the other way: it stands in a sentence of ours. */
export const nameTold = (name: string) => name.replace(TURNING, "");

/**
 * An address as it is shown: without what a browser passes over in one, and
 * with what can't be seen, or turns the letters after it the other way,
 * written out, so that it reads as what it is.
 */
export const addressShown = (address: string) => address.replace(PASSED_OVER, "").replace(UNSEEN, encodeURIComponent);

/**
 * The part of an address that says whose it is, where it stands in it, and as
 * the web writes it when it is written another way: letters that only look
 * Latin, a full stop of another script. Null for one that names no site.
 */
export function addressSite(address: string): { start: number; end: number; plain: string } | null {
  const before = BEFORE_SITE.exec(address)?.[0].length;
  if (before === undefined) {
    const mail = SCHEME.test(address) ? null : MAIL.exec(address);
    return mail ? { start: mail.index + 1, end: address.length, plain: "" } : null;
  }
  try {
    const { hostname } = new URL(SCHEME.test(address) ? address : `https:${address.trim()}`);
    const authority = address.slice(before).split(/[/?#\\]/u, 1)[0], own = authority.lastIndexOf("@") + 1;
    const written = authority.slice(own).replace(/:\d*$/u, "");
    if (!hostname || !written) return null;
    return { start: before + own, end: before + own + written.length, plain: written.toLowerCase() === hostname ? "" : hostname };
  } catch {
    return null;
  }
}

const NAMED_AT_MOST = 80;

/** Whose an address is, in a line: its site, with it as the web writes it beside one written another way, or, of one that names none, its kind. */
export function siteNamed(given: string): string {
  const address = addressShown(given);
  const site = addressSite(address);
  // A site alone is all that someone who only reads the page is told.
  const alone = !site && !SCHEME.test(address) ? addressSite(`https://${address}`) : null;
  const written = site ? address.slice(site.start, site.end) : address, plain = (site ?? alone)?.plain;
  // Kept apart from the words round it: a name written from the right would turn them.
  if (plain) return `\u2068${written}\u2069 (${plain})`;
  if (site || alone) return written;
  return SCHEME.exec(address)?.[0].trim() ?? address.slice(0, NAMED_AT_MOST);
}
