import { api } from "@/api";
import type { TrashLegalHoldsAsked } from "@/trashApi";
import type { Session } from "@/types";
import { useEffect, useState } from "react";

const none: ReadonlySet<string> = new Set();

/** A held database's key among the held pages: its trash line's own key. */
export function heldDatabaseKey(blockId: string) {
  return `database:${blockId}`;
}

// The last answers, by who asked what and since when it is in the trash: a
// band opened again draws its hold at once, then reads it anew.
const answers = new Map<string, ReadonlySet<string>>();
const ANSWERS_KEPT = 200;

/**
 * The pages in a workspace's trash that an active legal hold keeps from
 * deletion for good, read as the trash or a trashed page's band opens, so
 * they say it before the press: the server tells the workspace's owners and
 * the organization's legal hold managers, and answers anyone else none.
 * Undefined until the server first answers this question (or its last answer
 * here is known), for a band to draw nothing that the answer would move;
 * none when it can't answer — the deletion itself still refuses then. `again`
 * reads anew when it changes. The held databases in the trash are among them
 * by heldDatabaseKey. A band asks of its own page or database alone
 * (`asked`), which is all the server judges.
 */
export function useTrashLegalHoldAnswer(
  session: Session | undefined, workspaceId: string, read: boolean, again = "", asked?: TrashLegalHoldsAsked,
): ReadonlySet<string> | undefined {
  // The ids asked, as words the effect reads anew only when they change.
  const pageKey = asked?.pageIds?.join("\n") ?? "", databaseKey = asked?.databaseIds?.join("\n") ?? "";
  const key = read && workspaceId && session ? [session.user.id, workspaceId, again, pageKey, databaseKey].join("\u0000") : "";
  const [answer, setAnswer] = useState<{ key: string; held: ReadonlySet<string> }>();
  useEffect(() => {
    if (!key || !session) return;
    const controller = new AbortController();
    const only: TrashLegalHoldsAsked | undefined = pageKey || databaseKey
      ? { pageIds: pageKey ? pageKey.split("\n") : [], databaseIds: databaseKey ? databaseKey.split("\n") : [] }
      : undefined;
    const answered = (held: ReadonlySet<string>) => {
      answers.delete(key);
      answers.set(key, held);
      if (answers.size > ANSWERS_KEPT) answers.delete(answers.keys().next().value ?? "");
      setAnswer({ key, held });
    };
    api.readTrashLegalHolds(session, workspaceId, controller.signal, only).then((reply) => {
      if (controller.signal.aborted) return;
      const keys = [...reply.pageIds, ...(reply.databaseIds ?? []).map(heldDatabaseKey)];
      answered(keys.length ? new Set(keys) : none);
    }, () => { if (!controller.signal.aborted) answered(none); });
    return () => controller.abort();
  }, [key, session, workspaceId, pageKey, databaseKey]);
  if (!key) return none;
  return answer?.key === key ? answer.held : answers.get(key);
}

/** The held pages as useTrashLegalHoldAnswer reads them, none until it answers. */
export function useTrashLegalHolds(
  session: Session | undefined, workspaceId: string, read: boolean, again = "", asked?: TrashLegalHoldsAsked,
): ReadonlySet<string> {
  return useTrashLegalHoldAnswer(session, workspaceId, read, again, asked) ?? none;
}
