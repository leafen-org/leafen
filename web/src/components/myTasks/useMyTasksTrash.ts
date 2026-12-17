import { useCallback, useEffect, useMemo, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { askRowsTrash } from "@/components/database/rowTrashAsk";
import { createRowTrashAlong } from "@/components/database/rowTrashAlong";
import { lineRowId } from "@/components/database/viewGroupLines";
import type { DatabaseMyTask, DatabaseMyTaskSource } from "@/databaseToolbarConfigWire.generated";
import { newId } from "@/lib/ids";
import { keptSentFor } from "@/lib/keptSentFor";
import { useProductToast } from "@/lib/productToast";
import { sendRowTrash } from "@/lib/rowTrashKept";
import { chooseAsAtUndo, chooseStepRows, keepChoiceForRedo } from "@/lib/stepRowChoice";
import type { Session } from "@/types";
import { tasksGoingToTrash } from "./myTaskSubitems";
import type { MyTasksStep, useMyTasksUndo } from "./useMyTasksUndo";

/** Puts a task made or brought back here in the list at once, kept there though a read misses it until the server `has` it. */
export type MyTaskShown = (task: DatabaseMyTask, first?: boolean, has?: Promise<unknown>) => void;

/**
 * Tasks sent to the trash from "내 작업", by their menu or Delete on the
 * chosen ones: they leave the list at the press (`gone`), their sub-items with
 * them, until the list read again leaves them out, and each goes by the page
 * holding its database, kept for a server out of reach (rowTrashKept.ts);
 * refused, they are back. It is a step of the page's ⌘Z, which brings them
 * back as they were, chosen, as the toast's "복원하기" does; ⌘⇧Z sends them
 * again, the choice as it was at that ⌘Z (stepRowChoice.ts). A task made in a
 * view is a step too (`taskMadeStep`): ⌘Z sends it there, ⌘⇧Z brings it back.
 */
export function useMyTasksTrash({ session, sources, list, tasks, recordStep, onChanged, onTaskShown }: {
  session: Session; sources: readonly DatabaseMyTaskSource[];
  /** The tasks as read, and the same by row as last drawn. */
  list: readonly DatabaseMyTask[];
  tasks: RefObject<ReadonlyMap<string, DatabaseMyTask>>;
  recordStep: ReturnType<typeof useMyTasksUndo>;
  onChanged(): void;
  onTaskShown: MyTaskShown;
}) {
  const { t } = useTranslation(["rowMenu", "common"]);
  const { notify } = useProductToast();
  const [gone, setGone] = useState<ReadonlySet<string>>(() => new Set());
  useEffect(() => setGone((current) => {
    const kept = [...current].filter((id) => list.some(({ rowId }) => rowId === id));
    return kept.length === current.size ? current : new Set(kept);
  }), [list]);
  // Their sub-items, which go with them, don't show here: the question says how many, as the server counts them
  // under the tasks sent — ahead as a task's menu opens (trashAskAhead), else at the press (rowTrashAlong.ts).
  const trashAlong = useMemo(() => createRowTrashAlong(session), [session]);
  const holding = useCallback((id: string) => ({ id, holdsSubitems: tasks.current.get(id)?.holdsSubitems }), [tasks]);
  const trashAskAhead = useCallback((rowId: string) => trashAlong.readAhead(holding(rowId)), [holding, trashAlong]);
  // A task the pointer goes down on, or the focus comes to, as it is chosen, so Delete on the chosen asks at once too.
  useEffect(() => {
    const ahead = (event: Event) => {
      const line = event.target instanceof Element ? event.target.closest<HTMLElement>("[data-card-choice], [data-list-row-id], [data-table-row-id]") : null;
      const rowId = line?.dataset.listRowId ?? line?.dataset.tableRowId ?? lineRowId(line?.dataset.cardChoice ?? "");
      if (rowId && tasks.current.get(rowId)?.holdsSubitems) trashAskAhead(rowId);
    };
    document.addEventListener("pointerdown", ahead, true);
    document.addEventListener("focusin", ahead, true);
    return () => {
      document.removeEventListener("pointerdown", ahead, true);
      document.removeEventListener("focusin", ahead, true);
    };
  }, [tasks, trashAskAhead]);
  const trashAsks = useCallback(async (ids: readonly string[]) => {
    const { sent } = tasksGoingToTrash(tasks.current, ids);
    return askRowsTrash(t, sent.length, await trashAlong.along(sent.map(holding)));
  }, [holding, t, tasks, trashAlong]);
  // The tasks and what goes with them, as they are sent to the trash and brought back.
  const going = useCallback((ids: readonly string[], { listed, sent }: ReturnType<typeof tasksGoingToTrash>) => {
    const leaving = listed.flatMap((id) => tasks.current.get(id) ?? []);
    const pageOf = (id: string) => sources.find(({ dataSourceId }) => dataSourceId === leaving.find(({ rowId }) => rowId === id)?.dataSourceId)?.pageId;
    const send = (trash: boolean) => Promise.all(sent.map((id) => sendRowTrash(session, [id], trash, { pageId: pageOf(id) })));
    const hide = () => setGone((current) => new Set([...current, ...listed]));
    const show = () => setGone((current) => new Set([...current].filter((id) => !listed.includes(id))));
    const trash = () => {
      hide();
      return send(true).catch((error: unknown) => { show(); throw error; }).finally(onChanged);
    };
    const bringBack = () => {
      show();
      const sending = send(false);
      // One kept for a server out of reach is there once what is kept for its page went.
      const has = sending.then(async (states) => {
        if (states.includes("kept")) await Promise.all([...new Set(sent.map(pageOf))].map((pageId) => pageId ? keptSentFor(session, pageId) : undefined));
      }, () => undefined);
      for (const task of leaving) onTaskShown(task, false, has);
      chooseStepRows(ids);
      void sending.catch(() => { hide(); notify(t("toast.couldntRestorePage"), "error"); }).finally(onChanged);
    };
    return { trash, bringBack };
  }, [notify, onChanged, onTaskShown, session, sources, t, tasks]);
  const taskMadeStep = useCallback((rowId: string): MyTasksStep => {
    let way: ReturnType<typeof going> | undefined;
    return {
      key: `made:${newId()}`,
      back: () => {
        way = going([rowId], tasksGoingToTrash(tasks.current, [rowId]));
        void way.trash().catch(() => notify(t("toast.couldntMoveToTrash"), "error"));
      },
      again: () => way?.bringBack(),
    };
  }, [going, notify, t, tasks]);
  const deleteRows = useCallback(async (ids: readonly string[], _isCurrent: () => boolean, asked = false) => {
    const taken = tasksGoingToTrash(tasks.current, ids);
    if (!asked && !await trashAsks(ids)) return;
    const { trash, bringBack } = going(ids, taken);
    const step = { key: `trash:${newId()}`,
      back: () => { keepChoiceForRedo(step); bringBack(); },
      again: () => { chooseAsAtUndo(step); void trash().catch(() => notify(t("toast.couldntMoveToTrash"), "error")); } };
    recordStep(step);
    try {
      await trash();
    } catch (error) {
      recordStep.drop(step.key);
      throw error;
    }
    // "휴지통으로 이동됨 · 복원하기".
    notify(t("toast.movedToTrash"), "success", { label: t("trashDatabase.restore"), onClick: () => { keepChoiceForRedo(step); recordStep.drop(step.key, true); bringBack(); } });
  }, [going, notify, recordStep, t, tasks, trashAsks]);
  return useMemo(() => ({ gone, trashAsks, trashAskAhead, deleteRows, taskMadeStep }), [deleteRows, gone, taskMadeStep, trashAskAhead, trashAsks]);
}
