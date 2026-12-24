import type { PageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsGone, writeRowPage } from "@/lib/rowsShownAtPress";
import type { RowTrashPlace } from "@/lib/rowTrashKept";
import type { Session } from "@/types";
import { noteCopyStep, noteTrashStep, takeNoticedBack, turningStep } from "../editor/pageChangeSteps";

// What a database's page's own menus — on its page, in the sidebar — do to it, as steps of ⌘Z: what its table's menus do
// is the table's (nativeTableRowSteps.ts).

type RowPage = {
  session: Session;
  rowId: string;
  /** The open page's graph, whose databases show the row gone or back at the press. */
  store: PageGraphStore | null;
  place: RowTrashPlace;
  /** The server took a step, or refused it. */
  settled?(): void;
  refused(error: unknown): void;
};

// Shown on the open page at the press, the server told behind it.
async function sendRowPage({ session, rowId, store, place, settled, refused }: RowPage, trash: boolean) {
  const release = holdRowsGone(store, place.drawn ?? [], !trash);
  try {
    release(await writeRowPage(session, rowId, trash ? "trash" : "restore", place) === "kept" ? "kept" : false);
  } catch (error) {
    release(true);
    refused(error);
    return false;
  }
  settled?.();
  return true;
}

/** Notes a row's page's going to the trash (`trashing`), pressed on its own menu; what its notice's "복원하기" does. */
export function trashRowPageAsStep(row: RowPage, trashing: Promise<unknown>) {
  noteTrashStep(row.rowId, trashing, (forward) => sendRowPage(row, forward));
  return () => { void trashing.then(() => takeNoticedBack("trash", row.rowId, () => sendRowPage(row, false)), () => undefined); };
}

/** Notes a copy made of a row from its page's own menu. */
export function copyRowPageAsStep(row: Omit<RowPage, "place">, copying: Promise<{ rowId: string } | null | undefined>) {
  noteCopyStep(row.rowId, copying.then((copy) => copy?.rowId), (rowId, trash) => sendRowPage({ ...row, rowId, place: {} }, trash));
  return copying;
}

/** A row's page's lock, each press of it a step from then on, as its page turns at the press; `again` for a step taken, not a press. */
export function rowLockAsStep(row: { id: string; workspaceId: string }, session: Session | null, change: (locked: boolean, again: boolean) => Promise<boolean>) {
  return (locked: boolean) => {
    const note = turningStep(row, session?.user.id ?? ""), saving = change(locked, false);
    note(saving, (forward) => change(forward ? locked : !locked, true), undefined, { atPress: true });
    return saving;
  };
}
