import { useCallback, useLayoutEffect, useRef, useState } from "react";
import type { WorkspaceSearchContentState } from "@/lib/pageArchive";
import {
  EMPTY_SEARCH_FILTERS, SEARCH_SORTS,
  type SearchFilters,
} from "./searchFilterModel";
import { parseStored, personValue, storePersonValue } from "@/lib/browserStorage";
import { serverScopedName } from "@/lib/serverOrigin";

// The words and filters of the last search come back for the next one in the
// same tab, however it was closed — Escape, a press beside it, a result opened
// — the chips left with nothing chosen gone, for two minutes: a search shut
// longer starts over, as Notion's (seen 2026-12-08 in two tabs at different
// times: kept at 1:24, 1:50 and 1:55 shut, gone at 2:06, 2:11, 3:00 and 10:00).
// Notion's "검색 설정" switch "세션 전반에 걸쳐 필터 유지" (seen 2026-09-30,
// off at first) keeps the filters past that: on, they come back on this device
// after a reload, in a new tab or after those minutes too; off, those start
// with none.

const KEEP_KEY = "leafen:search:keep-filters";
const FILTERS_KEY = "leafen:search:kept-filters";
const CONTENT_STATES: readonly WorkspaceSearchContentState[] = ["active", "archived", "all", "verified"];

export type KeptSearchFilters = { filters: SearchFilters; contentState: WorkspaceSearchContentState };

const NONE: KeptSearchFilters = { filters: EMPTY_SEARCH_FILTERS, contentState: "active" };

// The switch and the filters are the person's, as the search settings are.
function readStored(key: string): unknown {
  return parseStored(personValue(key, { previous: [serverScopedName(key)] }));
}

function store(key: string, value: unknown) {
  storePersonValue(key, value === null ? null : JSON.stringify(value));
}

const strings = (value: unknown) => Array.isArray(value)
  ? value.filter((item): item is string => typeof item === "string") : [];

/** Stored filters as the search reads them; anything else is no filter. */
function keptSearchFilters(value: unknown): KeptSearchFilters {
  if (!value || typeof value !== "object") return NONE;
  const stored = value as { filters?: Partial<SearchFilters>; contentState?: unknown };
  const filters = stored.filters ?? {};
  const date = filters.date && typeof filters.date === "object" ? filters.date : EMPTY_SEARCH_FILTERS.date;
  return {
    filters: {
      titleOnly: filters.titleOnly === true,
      createdBy: Array.isArray(filters.createdBy)
        ? filters.createdBy.filter((person) => typeof person?.userId === "string" && typeof person?.label === "string")
        : [],
      teamspaces: strings(filters.teamspaces),
      inPages: strings(filters.inPages),
      date: ["any", "today", "week", "month", "custom"].includes(date.preset)
        ? { preset: date.preset, from: typeof date.from === "string" ? date.from : undefined, to: typeof date.to === "string" ? date.to : undefined,
          ...(date.field === "created" || date.field === "edited" ? { field: date.field } : {}) }
        : EMPTY_SEARCH_FILTERS.date,
      sort: SEARCH_SORTS.includes(filters.sort as SearchFilters["sort"]) ? filters.sort as SearchFilters["sort"] : "best",
    },
    contentState: CONTENT_STATES.includes(stored.contentState as WorkspaceSearchContentState)
      ? stored.contentState as WorkspaceSearchContentState : "active",
  };
}

/** How long a shut search keeps its words and filters for the next one. */
export const SEARCH_KEPT_MS = 2 * 60_000;

/** The search's filters as it starts and as it closes; `forget` hears, as it opens after staying shut too long, what it starts over with. */
export function useSearchKeptFilters(open: boolean, forget: (start: KeptSearchFilters) => void) {
  const [keep, setKeepState] = useState(() => readStored(KEEP_KEY) === true);
  const [initial] = useState<KeptSearchFilters>(() => keep ? keptSearchFilters(readStored(FILTERS_KEY)) : NONE);
  const setKeep = useCallback((next: boolean) => {
    setKeepState(next);
    store(KEEP_KEY, next ? true : null);
    if (!next) store(FILTERS_KEY, null);
  }, []);
  const closedAt = useRef<number | null>(null);
  /** The filters the next search starts with, once this one closes: these, unless `startOver` (a search for a new tab, which
   * starts as a new tab's does) and the switch is off. */
  const onClose = useCallback((current: KeptSearchFilters, startOver = false): KeptSearchFilters => {
    closedAt.current = Date.now();
    if (keep) store(FILTERS_KEY, current);
    return keep || !startOver ? current : NONE;
  }, [keep]);
  // Read as it opens, before its first frame is painted, so the old words never show.
  const forgetting = useRef({ forget, keep }); forgetting.current = { forget, keep };
  useLayoutEffect(() => {
    if (!open || closedAt.current === null || Date.now() - closedAt.current <= SEARCH_KEPT_MS) return;
    closedAt.current = null;
    const { forget: startOver, keep: kept } = forgetting.current;
    startOver(kept ? keptSearchFilters(readStored(FILTERS_KEY)) : NONE);
  }, [open]);
  return { keep, setKeep, initial, onClose };
}
