import { useEffect, useRef, useState } from "react";
import type { DatabaseMyTaskSources } from "@/databaseToolbarConfigWire.generated";
import { afterOwnWrites } from "@/lib/ownWritesInFlight";
import { useGraphChangesHeard } from "@/lib/sidebarGraphFollow";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";

// A list read again rests this many times as long as its last read took, so a
// long one whose databases change without end is read a quarter of the time at most.
const REST_PER_READ = 3;

/** A list's last read as it stands: whether it is back, when, and how long it took. */
export type TasksReadEnd = { attempt: number; at: number; took: number };

/**
 * Reads a list of tasks again once its task databases changed elsewhere —
 * on another screen or device, through the API or by an agent — as the
 * sidebar's drawings of a page are (useGraphChangesHeard): 내 작업 kept a
 * task's name, status and date as first read until it was opened again, and
 * a task someone else had finished was done twice. Read again too once what
 * the person may open moved, so a task of a database closed to them goes.
 * A read under way isn't called off for a word: the words heard meanwhile are
 * read for once it is back, after this tab's own changes on their way have
 * landed, and after a rest when reading the list takes long. `end` is null
 * till the list was read. A database that left the sources — in the trash,
 * itself or with a page above it — is heard on, so its tasks are there again
 * once it is brought back.
 */
export function useTaskChangesHeard(sources: DatabaseMyTaskSources | null, end: TasksReadEnd | null, attempt: number, readAgain: () => void) {
  const [pageIds, setPageIds] = useState<readonly string[]>([]);
  const met = new Set((sources?.sources ?? []).map((source) => source.pageId).filter((pageId) => !pageIds.includes(pageId)));
  if (met.size) setPageIds([...met, ...pageIds]);
  const heard = useGraphChangesHeard(pageIds), access = useAccessRevision();
  const word = [...heard.values()].reduce((sum, count) => sum + count, access);
  const readFor = useRef(word);
  const settled = end?.attempt === attempt;
  useEffect(() => {
    if (!settled || !end || readFor.current === word) return undefined;
    let live = true;
    const timer = setTimeout(() => void afterOwnWrites().then(() => {
      if (!live) return;
      readFor.current = word;
      readAgain();
    }), Math.max(0, end.at + REST_PER_READ * end.took - performance.now()));
    return () => { live = false; clearTimeout(timer); };
  }, [end, readAgain, settled, word]);
}
