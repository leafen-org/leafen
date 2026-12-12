import { parseStored, personValue, storePersonValue } from "@/lib/browserStorage";

/**
 * The bar a page last had over it (PublishedSiteBanner) — its published
 * site's, naming the site's address, or none — kept for the
 * person on this browser, so a page opened again draws the bar it has from
 * its first frame and the page under it never moves (2026-12-09: a page
 * both published and open to its web link drew the web link's bar to a
 * member for a second or more under a slow server, the published one then
 * taking its place and pushing the page down). The reads that say the bar
 * still come and put it right where it changed meanwhile.
 */
export type PageBand = { kind: "site"; path: string } | { kind: "none" };

const NAME = "leafen:v2:page-bands";
// The pages kept, the last opened last: enough for the pages a person goes back to.
const KEPT_PAGES = 200;

let memory: { userId: string; bands: Record<string, string> } | null = null;

function bandsOf(userId: string): Record<string, string> {
  if (memory?.userId === userId) return memory.bands;
  const stored = parseStored(personValue(NAME, { userId }));
  const bands: Record<string, string> = {};
  if (stored && typeof stored === "object" && !Array.isArray(stored)) {
    for (const [pageId, value] of Object.entries(stored)) if (typeof value === "string") bands[pageId] = value;
  }
  memory = { userId, bands };
  return bands;
}

/** A bar said in words: "site:〈its address〉" or "none". */
export function pageBandWords(band: PageBand) {
  return band.kind === "site" ? `site:${band.path}` : band.kind;
}

/** A bar said in words (pageBandWords); none for words that say none of them. A web link's bar kept before is none now. */
export function pageBandOf(value: string | undefined): PageBand | undefined {
  if (value === "web" || value === "none") return { kind: "none" };
  return value?.startsWith("site:") ? { kind: "site", path: value.slice(5) } : undefined;
}

/** The bar a page last had, as kept here; none known for a page not kept. */
export function keptPageBand(userId: string, pageId: string): PageBand | undefined {
  return pageBandOf(bandsOf(userId)[pageId]);
}

/** Keeps the bar a page has now. */
export function keepPageBand(userId: string, pageId: string, band: PageBand) {
  const value = pageBandWords(band);
  const bands = bandsOf(userId);
  if (bands[pageId] === value) return;
  delete bands[pageId];
  bands[pageId] = value;
  const pages = Object.keys(bands);
  for (const old of pages.slice(0, Math.max(0, pages.length - KEPT_PAGES))) delete bands[old];
  storePersonValue(NAME, JSON.stringify(bands), { userId });
}
