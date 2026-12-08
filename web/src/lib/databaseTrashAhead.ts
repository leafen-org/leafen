import { useEffect, useRef } from "react";
import type { Session } from "@/types";

/*
 * Moving a database to the trash asks first, and the question counts the
 * sources of its own that go with it (editor/databaseBlockRemoval.ts), read
 * from the page holding them: a full-page database's own page, an inline
 * database's holder. A press answers on the next frame, so that page is
 * read ahead while what may send the database is open — its row chosen in
 * the library, a database page's "⋯", its line chosen on a page — and the
 * press asks from that read, waiting for it while it is under way; with
 * none read ahead it reads at the press. A read is kept only while what
 * asked for it stays open (each its own forget), so a later press reads the
 * page as it is then.
 */

/** What is read: a full-page database's page as its question counts it, or an inline database's holder. */
export type DatabaseTrashRead = "databasePage" | "holder";

type Ahead = { read: Promise<unknown>; holders: number };

const ahead = new Map<string, Ahead>();

function key(session: Session, kind: DatabaseTrashRead, pageId: string) {
  // A session a test makes up may name no one.
  return `${session.user?.id ?? ""}\u0000${kind}\u0000${pageId}`;
}

/** Reads a page by `read` ahead of a trash press, kept until the returned forget. */
export function readDatabaseTrashAhead<T>(session: Session, kind: DatabaseTrashRead, pageId: string, read: () => Promise<T>): () => void {
  const at = key(session, kind, pageId);
  // One that can't be read is read again at the press.
  const entry = ahead.get(at) ?? { read: read().catch(() => null), holders: 0 };
  entry.holders += 1;
  ahead.set(at, entry);
  let forgotten = false;
  return () => {
    if (forgotten) return;
    forgotten = true;
    entry.holders -= 1;
    if (entry.holders <= 0 && ahead.get(at) === entry) ahead.delete(at);
  };
}

/** The page as read ahead of the press, else as read now by `read`. */
export async function databaseTrashRead<T>(session: Session, kind: DatabaseTrashRead, pageId: string, read: () => Promise<T>): Promise<T> {
  const kept = ahead.get(key(session, kind, pageId));
  const value = kept ? await kept.read as T | null : null;
  return value ?? read();
}

/**
 * Reads pages ahead while the caller stays: `readAhead` starts the reads
 * (each with its forget) after each paint whose `deps` changed — never in
 * the press's own frame — and the reads it started before are forgotten
 * only then, so a page still wanted is read once, not again.
 */
export function useDatabaseTrashAhead(readAhead: () => (() => void)[], deps: readonly unknown[]) {
  const held = useRef<(() => void)[]>([]);
  useEffect(() => {
    const next = readAhead();
    for (const forget of held.current) forget();
    held.current = next;
  }, deps); // eslint-disable-line react-hooks/exhaustive-deps -- the caller names what its reads depend on
  useEffect(() => () => {
    for (const forget of held.current) forget();
    held.current = [];
  }, []);
}
