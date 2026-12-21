import { recordCommittedNativeEditorCommand } from "@/components/editor/nativeEditorUndoOwner";
import { landingNativeEditorCommand } from "@/components/editor/nativeEditorCommandSteps";
import { dropNativeEditorCommandWherever } from "@/components/editor/nativeEditorUndoScopes";
import type { ProductPages } from "@/components/product/productPagesContext";
import { writeDatabaseRowPageValues } from "@/databaseRowPageApi";
import type { DatabaseRowPageActionResponse, DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { newId } from "@/lib/ids";
import type { Session } from "@/types";

type RowDateStep = (forward: boolean) => Promise<boolean>;

/** A row's date shown set ahead of its save (rowDatesShown): the key of its step, and what lands its date command or lets it go. */
export type RowDatesAhead = { key: string; hosted: boolean; land(step: RowDateStep): void; fail(): void };

/**
 * A row's date shown set before its save is answered is a step of ⌘Z from
 * the moment it shows, where its date command goes (recordRowDateCommand): a
 * ⌘Z pressed before the answer waits for that command and takes it back
 * (pressed at once, it took back nothing while the save was on its way). The
 * answer lands it, or, naming no command or refused, takes it out again.
 */
export function rowDatesShown(input: { session: Session; snapshot: DatabaseRowPageSnapshot; product: ProductPages | null; isCurrent(): boolean }) {
  const { session, snapshot, product } = input;
  const landing = landingNativeEditorCommand(() => Promise.resolve(true));
  const key = `${snapshot.row.containerPageId}/dates-shown/${newId()}`;
  const hosted = product?.recordDateCommand?.(key, landing.step) === true;
  if (!hosted && !(input.isCurrent()
    && recordCommittedNativeEditorCommand(`${snapshot.workspaceId}/${snapshot.row.id}/${session.user.id}`, key, landing.step))) return undefined;
  let settled = false;
  return {
    key,
    hosted,
    land: (step: RowDateStep) => { if (!settled) { settled = true; landing.land(step); } },
    fail: () => { if (!settled) { settled = true; landing.fail(); dropNativeEditorCommandWherever(key); } },
  } satisfies RowDatesAhead;
}

/** A row peek records on its host; a standalone row records on its own body; dates shown ahead land their step (`ahead`). */
export function recordRowDateCommand(input: {
  session: Session;
  snapshot: DatabaseRowPageSnapshot;
  response: DatabaseRowPageActionResponse;
  product: ProductPages | null;
  isCurrent(): boolean;
  reload(): Promise<boolean>;
  failed(): void;
  ahead?: RowDatesAhead;
}) {
  const { response, session, snapshot, product, ahead } = input;
  if (!response.dateCommand) return void ahead?.fail();
  const key = `${response.containerPageId}/${response.dateCommand}`;
  const write = async (forward: boolean) => {
    await writeDatabaseRowPageValues(session, snapshot.row.id, {
      mutationId: newId(), values: {}, restoreDateCommand: response.dateCommand, redo: forward,
    });
  };
  // The host owns a closed peek's command too. Its callback fences the page
  // and principal; only rereading the peek depends on that peek still living.
  const hosted = async (forward: boolean) => {
    await write(forward);
    return input.isCurrent() ? input.reload() : true;
  };
  const own = async (forward: boolean) => {
    if (!input.isCurrent()) return false;
    try { await write(forward); return input.isCurrent() && await input.reload() && input.isCurrent(); }
    catch { if (input.isCurrent()) input.failed(); return false; }
  };
  if (ahead) return ahead.land(ahead.hosted ? hosted : own);
  if (product?.recordDateCommand?.(key, hosted)) return;
  if (!input.isCurrent()) return;
  recordCommittedNativeEditorCommand(`${snapshot.workspaceId}/${snapshot.row.id}/${session.user.id}`, key, own);
}
