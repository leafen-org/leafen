import { useEffect, useMemo, useSyncExternalStore } from "react";
import { api } from "@/api";
import { LeafenApiError } from "@/apiErrors";
import { databaseDataSourceErrorCodes } from "@/databaseDataSourceWire.generated";
import type { Page } from "@/lib/types";
import type { Session } from "@/types";
import { namedPages } from "./dataSourcePages";
import { readUntilServerAnswers } from "./serverReach";
import { onWindowReturn } from "./windowReturn";

/**
 * The pages of databases closed to the reader that are shared with them by
 * themselves — one client's project of all the projects — as the relations
 * naming them show them: by name, as they open for the reader, where each
 * other page of the database says "사용 권한 없음". A view's graph carries no
 * row of a database closed to its reader, so these are asked for by the
 * database (internal/app/data_source_page_names_alone.go), once for every
 * view that relates to it, and again as what is shared with the reader
 * changes or the window comes back.
 */
export type RelatedPagesAlone = {
  /** Those pages by ID, each held by its name alone (Page.namedAlone). */
  pages: Readonly<Record<string, Page>>;
  /** The databases the server said are closed to the reader. */
  closed: ReadonlySet<string>;
  /** The databases not answered for yet, whose pages aren't known to be out of sight. */
  waiting: ReadonlySet<string>;
};

type Kept = { state: "waiting" | "closed" | "open" | "away"; pages: readonly Page[] };
type Asked = { shared: string; users: number; stop(): void; again(): void };

const NO_PAGES: readonly Page[] = [];
const WAITING: Kept = { state: "waiting", pages: NO_PAGES };
const kept = new Map<string, Kept>();
const asked = new Map<string, Asked>();
const listeners = new Set<() => void>();
let version = 0;

const keyOf = (userId: string, dataSourceId: string) => `${userId}:${dataSourceId}`;
const subscribe = (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener); }; };

const samePage = (left: Page, right: Page | undefined) => Boolean(right) && left.id === right!.id && left.title === right!.title && left.icon === right!.icon
  && left.iconType === right!.iconType && left.hasContent === right!.hasContent && left.untitledName === right!.untitledName;

function keep(key: string, next: Kept) {
  const before = kept.get(key);
  // Read again and the same, it draws no cell again.
  if (before?.state === next.state && before.pages.length === next.pages.length && next.pages.every((page, index) => samePage(page, before.pages[index]))) return;
  kept.set(key, next);
  version += 1;
  for (const listener of [...listeners]) listener();
}

async function readAlone(session: Session, workspaceId: string, dataSourceId: string): Promise<Kept> {
  const pages: Page[] = [];
  let cursor: string | undefined;
  do {
    try {
      const answer = await api.dataSourcePageNames(session, dataSourceId, { limit: 500, cursor });
      // Its reader's after all: its rows come with the view's own read.
      if (!answer.alone) return { state: "open", pages: NO_PAGES };
      pages.push(...namedPages(answer, workspaceId, dataSourceId, pages.length).map((page): Page => ({ ...page, namedAlone: true })));
      cursor = answer.nextCursor;
    } catch (error) {
      if (error instanceof LeafenApiError && error.code === databaseDataSourceErrorCodes.notFound) return { state: "closed", pages: NO_PAGES };
      throw error;
    }
  } while (cursor);
  return { state: "closed", pages };
}

function ask(session: Session, workspaceId: string, dataSourceId: string, shared: string) {
  const key = keyOf(session.user.id, dataSourceId);
  let entry = asked.get(key);
  if (!entry) {
    let stopRead = () => {};
    const again = () => {
      stopRead();
      stopRead = readUntilServerAnswers(() => readAlone(session, workspaceId, dataSourceId).catch((error: unknown) => {
        // Out of reach or refused, what was known stands, and nothing more is waited for.
        if ((kept.get(key) ?? WAITING).state === "waiting") keep(key, { state: "away", pages: NO_PAGES });
        throw error;
      }), (next) => keep(key, next));
    };
    const stopReturn = onWindowReturn(again);
    entry = { shared, users: 0, again, stop: () => { stopRead(); stopReturn(); } };
    asked.set(key, entry);
    again();
  } else if (entry.shared !== shared) {
    entry.shared = shared;
    entry.again();
  }
  entry.users += 1;
  const mine = entry;
  return () => {
    mine.users -= 1;
    if (mine.users > 0) return;
    mine.stop();
    if (asked.get(key) === mine) asked.delete(key);
  };
}

/**
 * What the databases `closed` names by ID (none given twice, joined by
 * spaces) give their reader alone; undefined where there are none, or no
 * reader signed in. `shared` is what is shared with the reader now: asked
 * again as it changes.
 */
export function useRelatedPagesAlone(session: Session | null | undefined, workspaceId: string, closed: string, shared: string): RelatedPagesAlone | undefined {
  const userId = session?.user.id ?? "";
  useEffect(() => {
    if (!session || !closed) return undefined;
    const stops = closed.split(" ").map((dataSourceId) => ask(session, workspaceId, dataSourceId, shared));
    return () => { for (const stop of stops) stop(); };
  }, [closed, session, shared, workspaceId]);
  const now = useSyncExternalStore(subscribe, () => closed ? version : 0, () => 0);
  return useMemo(() => {
    if (!userId || !closed) return undefined;
    const ids = closed.split(" "), read = new Map(ids.map((id) => [id, kept.get(keyOf(userId, id)) ?? WAITING]));
    const among = (state: Kept["state"]) => new Set(ids.filter((id) => read.get(id)!.state === state));
    return {
      pages: Object.fromEntries([...read.values()].flatMap(({ pages }) => pages.map((page) => [page.id, page]))),
      closed: among("closed"), waiting: among("waiting"),
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `now` says what was kept changed
  }, [closed, now, userId]);
}
