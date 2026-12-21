import { test as linkifyTest } from "linkifyjs";

/**
 * How words became a link of their own: typed (the space or Enter after
 * them) or pasted (a paste's words, plain or Markdown, or a lone pasted
 * line).
 */
export type AutoLinkWay = "typed" | "pasted";

// The top-level domains a paste's bare names link by besides the countries'
// two-letter ones: the default list of the linkify-it library ("x.info",
// "x.shop" and even "x.web" linked; "x.dev", "x.app", "x.blog" and "x.xyz"
// not).
const PASTED_TOP_LEVEL = new Set(["biz", "com", "edu", "gov", "net", "org", "pro", "web", "xxx", "aero", "asia", "coop", "info",
  "museum", "name", "shop", "рф"]);
// A name ending ".zip" stays words when typed, though the web has that domain.
const TYPED_NOT_LINKED = new Set(["zip"]);
const known = new Map<string, boolean>();

/** Whether the web has the top-level domain: linkifyjs's list of them (the IANA root's). */
function realTopLevel(label: string) {
  let found = known.get(label);
  if (found === undefined) {
    found = linkifyTest(`a.${label}`, "url");
    known.set(label, found);
  }
  return found;
}

/**
 * Whether a bare name — no scheme, no "localhost": "example.com/a",
 * "2019-memo.md" — is a web address that Leafen's own linking makes a link
 * of, by the top-level domain at its host's end: a file's name
 * is words ("notes.txt", "report.pdf", "data.json", "photo.png"), while a
 * name ending in a domain the web has links, a file's or not ("2019-memo.md"
 * Moldova's, "script.py" Paraguay's). Typed, any domain the web has but
 * ".zip" links ("x.dev", "x.amsterdam"); pasted, only a country's or one of
 * a short list ("x.com", "x.info" — PASTED_TOP_LEVEL), as words or as
 * Markdown alike. A name with no
 * dot links by neither way.
 */
export function bareNameLinks(name: string, way: AutoLinkWay) {
  const label = bareNameTopLevel(name);
  if (!label) return false;
  if (way === "pasted") return PASTED_TOP_LEVEL.has(label) || (label.length === 2 && realTopLevel(label));
  return realTopLevel(label) && !TYPED_NOT_LINKED.has(label);
}

/** The top-level domain at the end of a bare name's host, lower-cased; "" for a name with no dot. */
function bareNameTopLevel(name: string) {
  const host = name.split(/[/?#:]/u, 1)[0] ?? "";
  const dot = host.lastIndexOf(".");
  return dot <= 0 ? "" : host.slice(dot + 1).toLowerCase();
}

/**
 * Whether a bare name's host ends in a top-level domain the web has, whatever
 * it is ("example.com", "x.dev", "archive.zip", "2019-memo.md") — not a file's
 * name whose ending is none ("notes.txt", "report.pdf", "budget.xlsx"). A
 * CSV import reads a column as web addresses by it (csvImportModel.ts).
 */
export function bareNameOnTheWeb(name: string) {
  const label = bareNameTopLevel(name);
  return label !== "" && realTopLevel(label);
}

// A name an address is written as with no scheme, which a link reads as a web one ("example.com:8080/a").
const BARE_NAME = /^(?:[a-z0-9-]+\.)+[a-z]{2,}(?::\d+)?(?:[/?#].*)?$/iu;

/** Whether an address is a bare name (BARE_NAME): no scheme, not "localhost", not a path or anchor of the page's own. */
export function writtenBare(address: string) {
  return BARE_NAME.test(address);
}

// The stops an address written as words leaves as words at its end ("see example.com.").
const END_STOPS = ".,;:!?";

/**
 * Words with the stops at their end (END_STOPS) left off. Read from the end
 * a character at a time, so a long run of stops costs no more than its
 * length, whatever comes after it.
 */
export function withoutEndStops(words: string) {
  let end = words.length;
  while (end > 0 && END_STOPS.includes(words[end - 1]!)) end -= 1;
  return words.slice(0, end);
}
