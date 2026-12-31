import type { Page } from "@/workspaceMembershipWire.generated";
import type { OutboxBrowserRuntime } from "./outbox";
import type { NativeGraphMutation, NativeMetadataMutation, NativePageCreation } from "./nativePageMutationOutbox";
import type { NativePageLeavingChanges } from "./nativePageMutationLeaving";
import { keptPastStoreAfter } from "./nativePageMutationPastStore";
import type { NativePageStoreOpening } from "./nativePageStoreOpening";
import type { NativeLaneAnswers } from "./nativeLaneKeeping";
import { isDeviceStoreOut } from "./deviceStoreLock";
import { pagesWithKeptChanges, type PagesWithKeptChanges } from "./nativeOutboxKeptPages";
import { rowCopyShown, rowTrashShown } from "./nativePageLaneEntries";

// What this device keeps of a person's page changes, read for the screen: the
// changes the store holds, then those kept past it (nativePageMutationLeaving.ts)
// that are not in it yet. The page outbox (nativePageMutationBrowser.ts) opens
// the store and sends; these only read.
//
// One the server refused for good is no part of them, though the store may
// hold it a while yet: it is told of first and leaves behind that, as the
// store lets it go, so that no tab finds it gone with no word why and takes it
// for saved (refusedElsewhere.ts). The tab that hears so reads the page again
// at once, and laid over what the server holds the refused change stayed on
// the screen as if saved, a row's value on its page until it was opened again.

/** The store as these reads see it: opened here, or not (the online-only choice, or none). */
export type NativeKeptStoreOpening =
  | {
      kind: "ready";
      owner: {
        pendingGraph(): Promise<Map<string, NativeGraphMutation[]>>;
        pendingMetadata(): Promise<Map<string, NativeMetadataMutation[]>>;
        pendingPageCreations(): Promise<NativePageCreation[]>;
      };
      runtime: Pick<OutboxBrowserRuntime, "listReplayStep">;
    }
  | { kind: "network-only" | "unavailable" };

export function createNativeKeptChangeReads(options: {
  /** The store as this tab has it open; refused while it can't be had (isDeviceStoreOut). */
  store: Pick<NativePageStoreOpening<NativeKeptStoreOpening>, "run">;
  leaving: Pick<NativePageLeavingChanges, "keptChanges" | "pagesKept">;
  /** What the lane's turns answered, another tab's refusals with them. */
  answers: Pick<NativeLaneAnswers, "answered">;
  maxEntriesPerStep: number;
}) {
  const { store, leaving } = options;
  // Asked once the changes are read: one refused meanwhile goes too.
  const standing = <Change extends { mutationId: string }>(kept: "native-graph" | "native-metadata" | "native-page-create", changes: readonly Change[]) => (
    changes.filter(({ mutationId }) => !("refused" in (options.answers.answered(`${kept}:${mutationId}`) ?? {}))));
  // What the store holds as `read` finds it, or `none` while it can't be had: what was kept past it still shows.
  const held = <T>(read: (result: Extract<NativeKeptStoreOpening, { kind: "ready" }>) => Promise<T>, none: T): Promise<T> => (
    store.run((result) => result.kind === "ready" ? read(result) : none).catch((error: unknown) => {
      if (isDeviceStoreOut(error)) return none;
      throw error;
    })
  );
  // What the store keeps for the page, then what was kept past it and isn't
  // in it yet; rows going to or out of the trash as they show (rowTrashShown), one moved where it went,
  // a database item's copies as drawn (rowCopyShown), and a row's values
  // written by its own route with them (keptRowChanges.ts), a form as saved too.
  const pendingGraphWrites = async (pageId: string) => {
    const kept = await held(async (result) => (await result.owner.pendingGraph()).get(pageId) ?? [], []);
    const past = (await leaving.keptChanges()).flatMap((change) => change.kind === "graph" && change.input.pageId === pageId ? [change.input] : []);
    return standing("native-graph", keptPastStoreAfter(kept, past)).map(({ mutationId, operations, rowTrash, rowCopy, rowMove, rowValues, formSave }) => ({
      mutationId, operations: rowTrash ? rowTrashShown(rowTrash) : rowCopy ? rowCopyShown(rowCopy) : rowMove?.shown ?? operations, ...(rowValues ? { rowValues } : {}),
      ...(formSave ? { formSave } : {}),
    }));
  };
  return {
    async pendingNewPages(): Promise<Page[]> {
      const kept = await store.run(async (result) => result.kind === "ready" ? result.owner.pendingPageCreations() : []);
      const past = (await leaving.keptChanges()).flatMap((change) => change.kind === "creation" ? [change.input] : []);
      return standing("native-page-create", keptPastStoreAfter(kept, past)).map(({ page }) => page);
    },
    async pendingPageMetadata() {
      const pages = await held((result) => result.owner.pendingMetadata(), new Map<string, NativeMetadataMutation[]>());
      for (const change of await leaving.keptChanges()) {
        if (change.kind === "metadata") pages.set(change.input.pageId, keptPastStoreAfter(pages.get(change.input.pageId) ?? [], [change.input]));
      }
      for (const [pageId, changes] of [...pages]) {
        const stand = standing("native-metadata", changes);
        if (stand.length) pages.set(pageId, stand);
        else pages.delete(pageId);
      }
      return pages;
    },
    async pendingGraphOperations(pageId: string, shown?: readonly string[]) {
      const pending = await pendingGraphWrites(pageId);
      return pending.flatMap((mutation) => shown?.includes(mutation.mutationId) ? [] : mutation.operations);
    },
    pendingGraphWrites,
    async pagesWithKeptChanges(): Promise<PagesWithKeptChanges> {
      // A store that can't be had can't be read: every page waits.
      return store.run((result) => {
        const leavingPages = leaving.pagesKept();
        return result.kind === "ready" ? pagesWithKeptChanges(result.runtime, options.maxEntriesPerStep, leavingPages) : leavingPages;
      }).catch(() => "every" as const);
    },
  };
}
