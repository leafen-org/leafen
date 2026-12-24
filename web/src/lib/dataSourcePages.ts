import { useEffect, useMemo, useState } from "react";
import { api } from "@/api";
import { LeafenApiError } from "@/apiErrors";
import type { DataSourcePageNamesResponse } from "@/databaseDataSourceApi";
import { databaseDataSourceErrorCodes } from "@/databaseDataSourceWire.generated";
import type { Page } from "@/lib/types";
import { placesById } from "@/lib/rowsReplaced";
import { isServerUnreachable, readUntilServerAnswers } from "@/lib/serverReach";
import type { Session } from "@/types";

/**
 * A database's pages by name and icon, read from the server for a list that
 * picks one of them where the screen doesn't hold that database's rows: the
 * last edited first, a few at once and the rest behind them, some thousands
 * at a time (internal/app/data_source_page_names.go). Whoever may not read
 * the database reads those of its pages shared with them by themselves, or
 * none.
 */
export type DataSourcePagesRead = { pages: readonly Page[]; whole: boolean };

// What a list shows first, and what each read behind it holds.
const FIRST_PAGES = 500;
const NEXT_PAGES = 5_000;

const NONE: readonly Page[] = [];
const NOTHING_THERE: DataSourcePagesRead = { pages: NONE, whole: true };

// The databases last read whole, each by its reader: a list opened again
// shows what it held while it is read again.
const lastRead = new Map<string, DataSourcePagesRead>();
const LAST_READ_KEPT = 8;

function keepRead(key: string, read: DataSourcePagesRead) {
  lastRead.delete(key);
  lastRead.set(key, read);
  if (lastRead.size > LAST_READ_KEPT) lastRead.delete(lastRead.keys().next().value!);
}

/** A page as a list of its database last read it, for a line that names one just picked there before its own read comes. */
export function dataSourcePageLastRead(session: Session | null | undefined, dataSourceId: string | undefined, id: string): Page | undefined {
  const pages = session && dataSourceId ? lastRead.get(`${session.user.id}:${dataSourceId}`)?.pages : undefined;
  return pages?.[placesById(pages, idOf).get(id) ?? -1];
}

const idOf = (page: Page) => page.id;

export function namedPages(answer: DataSourcePageNamesResponse, workspaceId: string, dataSourceId: string, from: number): Page[] {
  return answer.pages.map((page, index): Page => ({
    id: page.id, workspaceId, parentId: dataSourceId, parentType: "database", kind: "page", title: page.title, untitledName: answer.untitledRowName,
    icon: page.icon ?? "", iconType: (page.iconType || "none") as Page["iconType"], hasContent: page.hasContent, updatedAt: page.updatedAt, position: from + index,
  }));
}

/** A refusal (a database gone or closed to the reader) is nothing there; a server out of reach is asked again. */
function nothingWhereRefused(error: unknown): null {
  if (isServerUnreachable(error)) throw error;
  return null;
}

async function readWhole(session: Session, workspaceId: string, dataSourceId: string, signal: AbortSignal, onPart: (pages: readonly Page[]) => void) {
  let pages: Page[] = [], cursor: string | undefined;
  do {
    const answer: DataSourcePageNamesResponse | null = await api.dataSourcePageNames(session, dataSourceId,
      { limit: cursor ? NEXT_PAGES : FIRST_PAGES, cursor, signal }).catch(nothingWhereRefused);
    if (!answer) return NOTHING_THERE;
    // A database closed to the reader gives its archived pages too, which no list offers.
    const listed = answer.alone ? { ...answer, pages: answer.pages.filter(({ archived }) => !archived) } : answer;
    pages = [...pages, ...namedPages(listed, workspaceId, dataSourceId, pages.length)];
    cursor = answer.nextCursor;
    if (cursor) onPart(pages);
  } while (cursor && !signal.aborted);
  return { pages, whole: true };
}

/** A database's pages while a list of them shows; undefined before the first of them come, and for no database. */
export function useDataSourcePages(session: Session | null | undefined, workspaceId: string | undefined, dataSourceId: string | undefined): DataSourcePagesRead | undefined {
  const key = session && workspaceId && dataSourceId ? `${session.user.id}:${dataSourceId}` : "";
  const [read, setRead] = useState<{ key: string; read: DataSourcePagesRead }>();
  useEffect(() => {
    if (!key || !session || !workspaceId || !dataSourceId) return undefined;
    const controller = new AbortController(), again = lastRead.has(key);
    const show = (next: DataSourcePagesRead) => { if (!controller.signal.aborted) setRead({ key, read: next }); };
    const stop = readUntilServerAnswers(
      // Read again, the pages it held stay until all of them have come, so no line moves under the pointer meanwhile.
      () => readWhole(session, workspaceId, dataSourceId, controller.signal, (pages) => { if (!again) show({ pages, whole: false }); }),
      (whole) => { keepRead(key, whole); show(whole); });
    return () => { controller.abort(); stop(); };
  }, [dataSourceId, key, session, workspaceId]);
  return read && read.key === key ? read.read : key ? lastRead.get(key) : undefined;
}

/**
 * Pages asked for by their IDs, each by its database, archived ones and those
 * in the trash among them; "unseen", one that is there and out of the
 * reader's sight, as each page of a database they may not read is; `whole`
 * once each of them has been asked for, one left out then being there no more.
 */
export type DataSourcePagesNamed = { byId: ReadonlyMap<string, Page | "unseen">; whole: boolean };

// The IDs one read names (internal/app/data_source_page_names.go).
const IDS_AT_ONCE = 100;
const NONE_NAMED: DataSourcePagesNamed = { byId: new Map(), whole: true };

type NamedEntry = [id: string, page: Page | "unseen"];

async function readNamed(session: Session, workspaceId: string, dataSourceId: string, ids: readonly string[], signal: AbortSignal): Promise<NamedEntry[]> {
  try {
    const answer = await api.dataSourcePageNames(session, dataSourceId, { ids, signal });
    return [...namedPages(answer, workspaceId, dataSourceId, 0).map((page): NamedEntry => [page.id, page]),
      ...(answer.unseen ?? []).map((id): NamedEntry => [id, "unseen"])];
  } catch (error) {
    if (error instanceof LeafenApiError && error.code === databaseDataSourceErrorCodes.notFound) return ids.map((id): NamedEntry => [id, "unseen"]);
    nothingWhereRefused(error);
    return [];
  }
}

/** The pages `asked` names by ID, those of each database under its ID, read together. */
export function useDataSourcePagesNamed(session: Session | null | undefined, workspaceId: string | undefined,
  asked: Readonly<Record<string, readonly string[]>>): DataSourcePagesNamed {
  const wanted = JSON.stringify(Object.entries(asked).filter(([dataSourceId, ids]) => dataSourceId && ids.length));
  const key = session && workspaceId && wanted !== "[]" ? `${session.user.id}:${wanted}` : "";
  const [read, setRead] = useState<{ key: string; byId: ReadonlyMap<string, Page | "unseen"> }>();
  useEffect(() => {
    if (!key || !session || !workspaceId) return undefined;
    const controller = new AbortController();
    const parts = (JSON.parse(wanted) as [string, string[]][]).flatMap(([dataSourceId, ids]) =>
      Array.from({ length: Math.ceil(ids.length / IDS_AT_ONCE) }, (_, at) => ({ dataSourceId, ids: ids.slice(at * IDS_AT_ONCE, (at + 1) * IDS_AT_ONCE) })));
    const stop = readUntilServerAnswers(
      () => Promise.all(parts.map((part) => readNamed(session, workspaceId, part.dataSourceId, part.ids, controller.signal))),
      (answers) => setRead({ key, byId: new Map(answers.flat()) }));
    return () => { controller.abort(); stop(); };
  }, [key, session, wanted, workspaceId]);
  // While one more of them is read, those read before keep their names.
  return useMemo(() => key ? { byId: read?.byId ?? NONE_NAMED.byId, whole: read?.key === key } : NONE_NAMED, [key, read]);
}
