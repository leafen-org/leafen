import { pagesPageAt } from './pagesAddressSpace.mjs';

function decodePathPart(value) {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

// A Leafen page's ID as its links carry it: the server's own ID, a client's
// UUID or a page's public ID, the shape the server reads a page link's ID in
// (workspaceImportReferenceIDPattern). A Notion address's "Title-<ID>" fits
// it too, so the address it stands at decides first.
const PAGE_ID = /^[A-Za-z0-9_-]{1,64}$/u;
// A page's address as the server's API and agent tools give it names a page
// whose ID is a UUID by the UUID's 32 hexadecimal digits, after its title's
// slug and a dash (the API's url, as Notion's) or alone (a mention's url,
// MCP's): every reader on the server puts the dashes back and takes the
// title off (readPageLink). The slug is the title's letters, digits and "_",
// a dash for anything else, cut at a hundred characters.
const NAMED_BY_DIGITS = /^(?:[A-Za-z0-9_-]{1,100}-)?([0-9a-f]{32})$/u;
// Some of this server's own IDs end so too: lowercase words, a dash and
// digits, as a database template's database and rows ("starter-<32 hex>").
const SERVER_MADE_ID = /^[a-z][a-z0-9]*(?:-[a-z0-9]+)*-[0-9a-f]{24,64}$/u;
const DASHED_UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/u;
// A page made before pages had UUIDs keeps its 15-character ID, and the
// server's API names it by the page codec's UUID (pageOwnPublicID): a
// version-8 UUID whose 122 free bits carry the codec's version (4 bits, 1),
// the ID's 15 characters (6 bits each, their places in this alphabet) and a
// checksum (28 bits). The checksum is the server's to check: a link here
// names the ID a UUID carries only where a page here has that ID.
const OLDER_PAGE_ID_ALPHABET = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz-';

/** The 15-character ID a page codec's UUID carries, or null for any other UUID. */
function olderPageIdIn(uuid) {
  const hex = uuid.replaceAll('-', '');
  if (hex[12] !== '8' || Number.parseInt(hex[16], 16) >> 2 !== 2) return null;
  const payload = [];
  for (let bit = 0; bit < 128; bit += 1) {
    // The version's four bits and the variant's two are the UUID's own.
    if ((bit >= 48 && bit < 52) || (bit >= 64 && bit < 66)) continue;
    payload.push((Number.parseInt(hex[bit >> 2], 16) >> (3 - (bit & 3))) & 1);
  }
  const read = (from, width) => payload.slice(from, from + width).reduce((value, bit) => value * 2 + bit, 0);
  if (read(0, 4) !== 1) return null;
  let id = '';
  for (let index = 0; index < 15; index += 1) id += OLDER_PAGE_ID_ALPHABET[read(4 + index * 6, 6)];
  return id;
}

/**
 * The page ID a link's last part names. One that ends in the 32 digits names
 * the part itself where a page here has it whole, else the UUID the digits
 * are, dashed as the page's own ID is, where a page here has that, or the
 * older page whose ID the codec's UUID carries (olderPageIdIn) — the server
 * reads the part whole first, then by its digits (pageLinkPartID); `known`
 * tells the pages here. Where none is known, one of this server's own IDs'
 * shape stays whole and any other reads by its digits. A dashed UUID names
 * itself, or the older page it carries where only that is known here.
 */
function pageIdIn(segment, known) {
  const id = decodePathPart(segment);
  const whole = PAGE_ID.test(id) ? id : null;
  const digits = NAMED_BY_DIGITS.exec(id);
  const hex = digits?.[1];
  const uuid = hex ? `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
    : whole && DASHED_UUID.test(whole) ? whole : null;
  if (!uuid) return whole;
  const knows = typeof known === 'function' ? known : () => false;
  if (whole && knows(whole)) return whole;
  if (knows(uuid)) return uuid;
  const older = olderPageIdIn(uuid);
  if (older && knows(older)) return older;
  if (!digits) return whole;
  return whole && SERVER_MADE_ID.test(whole) ? whole : uuid;
}

// The part a page's path names it by, in either form of its address (/p/<ID>,
// /pages/<ID>; pagesAddressSpace.mjs), a slash at its end or none; null for a
// path naming no page.
function pagePathPart(path) {
  const part = pagesPageAt(path);
  const match = part === null ? null : part.match(/^([^/]+)\/?$/u);
  return match ? match[1] : null;
}

/**
 * The page of this server a link names, without depending on a browser
 * runtime: leafen://page/<ID>, a path in the app (/p/<ID> or /pages/<ID>), or
 * a web address at one whose origin is this server's, as ownOrigin says — the ID also
 * as its 32 digits, after a title or alone, `known` telling the pages here
 * (pageIdIn); null for any other link. Another
 * site's /p/ (a Notion page's address, another Leafen server's page) names
 * no page here.
 */
export function pageIdFromPageHref(href, ownOrigin, known) {
  const raw = typeof href === 'string' ? href.trim() : '';
  if (!raw) return null;

  const schemeMatch = raw.match(/^leafen:\/\/page\/([^/?#]+)(?:[?#].*)?$/i);
  if (schemeMatch) return pageIdIn(schemeMatch[1], known);

  // A path in the app; "//host/…" and "/\host/…" name another host.
  if (/^\/(?![/\\])/u.test(raw)) {
    const part = pagePathPart(raw.split(/[?#]/u, 1)[0]);
    return part ? pageIdIn(part, known) : null;
  }

  let url;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }
  if ((url.protocol !== 'http:' && url.protocol !== 'https:') || typeof ownOrigin !== 'function' || !ownOrigin(url.origin)) {
    return null;
  }
  const part = pagePathPart(url.pathname);
  return part ? pageIdIn(part, known) : null;
}
