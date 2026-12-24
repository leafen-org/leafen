// Files read for a list, a page at a time (files.list), with when each was
// shared; and what is typed into a list's search field, asked of the server
// once the reader stops for a moment.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { filesOf, type ShownFile } from "./MessageFiles";
import type { Page } from "./useRead";

/** A file of a list: when it was made, last changed, and last opened by the reader (0 for never); whether it is a template. */
export type Filed = ShownFile & { created: number; updated?: number; viewed?: number; minutes?: number; template?: boolean };

const PAGE = 100;

/** A page of files; cursor is the page's number. */
export async function readFiles(args: Record<string, string>, cursor: string): Promise<Page<Filed>> {
  const page = Number(cursor || 1);
  const answer = await callMethod("files.list", { ...args, count: String(PAGE), page: String(page) });
  if (!answer.ok) return { why: answer.error };
  const raw = answer.files ?? [];
  const times = new Map(raw.map((one) => [one.id, one]));
  return {
    items: (filesOf(raw) ?? []).map((file) => {
      const one = times.get(file.id);
      return { ...file, created: one?.created ?? 0, updated: one?.updated ?? one?.created ?? 0, viewed: one?.last_viewed ?? 0, minutes: one?.minutes_to_read, template: one?.is_template };
    }),
    next: raw.length === PAGE ? String(page + 1) : "",
  };
}

/** A value once it has stood still for a moment. */
export function useSoon(value: string, wait = 250): string {
  const [soon, setSoon] = useState(value);
  useEffect(() => {
    const timer = window.setTimeout(() => setSoon(value), value ? wait : 0);
    return () => window.clearTimeout(timer);
  }, [value, wait]);
  return soon;
}
