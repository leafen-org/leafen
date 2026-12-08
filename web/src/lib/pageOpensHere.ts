import { parseStored, personValue, storePersonValue } from "./browserStorage";

/**
 * The pages a person opened on this browser, each with its latest opens, for
 * the lists of a database's pages that put them first: the relation picker,
 * a relation filter's values, a relation group's "+ 신규 그룹"
 * (relationPageOrder.ts). The lists of sources to link, relate to or build
 * on don't read them: the reader's visits lead those, on any device
 * (databaseContainersApi.ts). Notion's lists of pages do so from what the
 * device itself opened, a whole page and a peek alike: the page opened in
 * the most minutes first, opens within one minute counting once, and among
 * as many the latest opened first (seen 2026-12-08 in Chrome at 1440, in two tabs at different
 * times, eleven lists alike: a page opened four times within a minute stood
 * below one opened in two minutes earlier, and below one opened once a
 * minute later; a page opened at a minute's end and again at the next's
 * start, in two; pages opened five times within a minute or in two minutes
 * 17 minutes before stood over ones opened once since). The device keeps a
 * page's latest ten opens, as Notion's does.
 */
const NAME = "leafen:page-opens";
/** As many pages as a person's visits list keeps on the server (pageVisitsKept). */
const KEPT = 200;
/** As many of a page's latest opens as count. */
const OPENS_KEPT = 10;
const MINUTE = 60_000;
/** Opens closer than this are one open noted twice: a row's page and the view that opened it both note it. */
const SAME_OPEN = 1_000;

/** A page's latest opens, the latest first. */
type Opened = { at: number[] };

function opensOf(userId: string): Record<string, Opened> {
  const stored = parseStored(personValue(NAME, { userId }));
  const opens: Record<string, Opened> = {};
  if (!stored || typeof stored !== "object") return opens;
  for (const [pageId, value] of Object.entries(stored as Record<string, unknown>)) {
    const { at, last } = (value ?? {}) as Record<string, unknown>;
    const times = (Array.isArray(at) ? at : [last]).filter((time): time is number => typeof time === "number" && Number.isFinite(time));
    if (times.length) opens[pageId] = { at: times.slice(0, OPENS_KEPT) };
  }
  return opens;
}

/** Notes a page opened on this browser (usePageVisitRecorder), the pages opened latest kept. */
export function notePageOpenHere(userId: string, pageId: string, at = Date.now()): void {
  const opens = opensOf(userId);
  const before = opens[pageId]?.at ?? [];
  const earlier = before.length && Math.abs(at - before[0]) < SAME_OPEN ? before.slice(1) : before;
  opens[pageId] = { at: [at, ...earlier].sort((left, right) => right - left).slice(0, OPENS_KEPT) };
  const kept = Object.entries(opens).sort(([, left], [, right]) => right.at[0] - left.at[0]).slice(0, KEPT);
  storePersonValue(NAME, JSON.stringify(Object.fromEntries(kept)), { userId });
}

// In how many minutes a page's kept opens fell.
function minutesOpened(opened: Opened) {
  return new Set(opened.at.map((time) => Math.floor(time / MINUTE))).size;
}

/** The pages opened on this browser in their places: opened in the most minutes first, the latest opened first among as many. */
function pagesOpenedHere(userId: string): string[] {
  return Object.entries(opensOf(userId))
    .map(([pageId, opened]) => ({ pageId, minutes: minutesOpened(opened), last: opened.at[0] }))
    .sort((left, right) => right.minutes - left.minutes || right.last - left.last)
    .map(({ pageId }) => pageId);
}

/** Each page opened on this browser and its place, 0 first (pagesOpenedHere). */
export function pageOpenPlacesHere(userId: string): ReadonlyMap<string, number> {
  return new Map(pagesOpenedHere(userId).map((pageId, place) => [pageId, place]));
}
