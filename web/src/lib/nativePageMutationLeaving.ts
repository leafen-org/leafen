import type {
  NativeGraphLaneEvent,
  NativeGraphMutation,
  NativeMetadataMutation,
  NativePageCreation,
} from "./nativePageMutationOutbox";
import { graphWireErrorCodes } from "@/contentGraphWire.generated";
import { copiesLetGoElsewhere } from "./dataEpoch";
import { errorField } from "./errorField";
import { hearPageGoLast, holdGoingFor, pageLeaving } from "./pageLeaving";
import { leavingKeptElsewhere } from "./leavingKeptElsewhere";
import { tabsAlive, thisTab } from "./typedDrafts";
import { serverScopedName } from "./serverOrigin";
import { localBoxIfSettled, localEncryptionMode } from "./localLock";
import { changesGoingTogether, settingsGoingTogether } from "./nativeLeavingTogether";
import { leavingChangesListName, leavingOverflow } from "./nativeLeavingOverflow";
import { leavingListReader } from "./nativeLeavingListRead";
import { nameUnnamedAgain } from "./nativeLeavingUnnamed";
import { leavingAtOnce } from "./nativeLeavingAtOnce";
import { keepLeavingChange, leavingChangeAsKept, sendLeavingChange, type ElsewhereLeavingChange, type LeavingChangesStore, type LeavingPageChange } from "./nativeLeavingKinds";
import {
  leavingMutationId,
  openLeavingChange,
  sealLeavingChange,
  sealLeavingForDevice,
  readyLeavingSeal,
  type SealedLeavingChange,
} from "./leavingChangeRecord";

export type { ElsewhereLeavingChange, LeavingChangesStore, LeavingPageChange } from "./nativeLeavingKinds";
// `tab` on a change written down on its way: the live tab that wrote it, which sends it itself while it lives;
// `copied`, a copy of it lies past the list too (nativeLeavingOverflow.ts copy), taken away with it.
type LeavingRecord = ((LeavingPageChange & { tab?: string }) | SealedLeavingChange) & { copied?: true } | ElsewhereLeavingChange;

/**
 * The page changes that would go with the page: the ones written down as it
 * goes, and the ones on their way to the store or the server meanwhile.
 */
export interface NativePageLeavingChanges {
  /** Writes a change made as the page goes down, after those on their way, sealed under the passphrase lock. */
  keep(change: LeavingPageChange): void;
  /** Writes a change down the store couldn't take (nativePageMutationPastStore.ts); whether it could. */
  writeDown(change: LeavingPageChange): Promise<boolean>;
  /** Whether a change is written down, not yet sent nor moved into the store. */
  hasKept(): boolean;
  /** The changes written down that can be read here, oldest first. */
  keptChanges(): Promise<LeavingPageChange[]>;
  /** A change the store hasn't taken and the server hasn't answered yet, written down now, in the task that made it, till the store has it (nativeLeavingAtOnce.ts). */
  nowOnItsWay(change: LeavingPageChange): void;
  /** The part of a big change still collected, written down now under the change it goes as, till that one is (nativeLeavingAtOnce.ts). */
  writeAhead(change: LeavingPageChange): void;
  /** The store has the change: what was written of it at once goes, though it stays on its way till answered. */
  inStore(mutationId: string): void;
  noLongerOnItsWay(mutationId: string): void;
  /**
   * A change made as the page goes behind the page's older ones not yet
   * answered here: it joins them, and they go as one change when they can
   * (nativeLeavingTogether.ts).
   */
  goTogether(input: NativeGraphMutation): void;
  /** Sends what was written down straight out while another tab keeps the store. */
  sendPastStore(): Promise<void>;
  /** Moves what was written down into the store once it opens, after what it holds. */
  moveInto(store: LeavingChangesStore): Promise<void>;
  /**
   * Names again in the list what lies past it that no list has named a while (nativeLeavingUnnamed.ts); whether it named
   * any. What goes in after what was written down waits for it: a row made by a tab killed before the list naming it
   * reached the disk lay past it, and the title typed into it, taken in first, was refused, the row not made yet (2026-12-14).
   */
  nameUnnamed(): Promise<boolean>;
  /** The pages of what was written down and not yet moved; "every" for one sealed, whose page isn't read without opening it. */
  pagesKept(): ReadonlySet<string> | "every";
  /**
   * Hears another tab of this browser write a change down — one going, or
   * one past the store — or go (`went`), maybe leaving changes in the store
   * it was sending; answers what stops it.
   */
  onWrittenElsewhere(listener: (went: boolean) => void): () => void;
  /**
   * Runs `work` unless another tab runs it now: what is written down is one
   * list for every tab of this browser, taken by one of them at a time.
   */
  oneTabAtATime(work: () => Promise<void>): Promise<void>;
  discard(): void;
  dispose(): void;
}

// A change kept as the page goes has no time for the store: it is written
// down at once and moved into the store, after what it already holds, when
// the store next opens (2026-11-04: a title's last letters typed while its
// earlier save was answered were gone after a reload). A change the store
// couldn't take while another tab keeps it, the server out of reach, is
// written down here too (nativePageMutationPastStore.ts). Under the passphrase
// lock it is written down only sealed (leavingChangeRecord), so what the
// lock keeps never lies on the disk as it is (2026-11-05); under the device's
// own key sealed at once.
// The most a page's changes going together as it goes carry, in characters.
const LEAVING_TOGETHER_MOST = 32 * 1024;
// How long after a change kept elsewhere wasn't whole yet the list is looked at again: it lands, or its tab is known to be gone.
const LOOK_AGAIN_MS = 3_000;
// How long after a tab went what it left goes only through the store (sendPastStore).
const PAST_STORE_AFTER_WENT_MS = 30_000;

export function createNativePageLeavingChanges(options: {
  /**
   * Whether an older change to the page, kept or sent, hasn't been answered
   * (nativeGraphPagesWaiting.ts): one behind it doesn't go as the page goes.
   */
  olderGraphUnsettled?: (input: NativeGraphMutation) => boolean;
  /** The page's graph changes made in this tab and not yet answered, oldest first (nativeGraphPagesWaiting.ts). */
  unansweredChanges?: (pageId: string) => NativeGraphMutation[] | null;
  /** The pages with such changes. */
  pagesUnanswered?: () => string[];
  /** Counts a change among its page's not yet answered. */
  unsettle?: (input: NativeGraphMutation) => void;
  onGraphLane(event: NativeGraphLaneEvent): void;
  sendGraph(input: NativeGraphMutation, signal?: AbortSignal): Promise<unknown>;
  sendMetadata(input: NativeMetadataMutation, signal?: AbortSignal): Promise<unknown>;
  sendPageCreation(input: NativePageCreation, signal?: AbortSignal): Promise<unknown>;
  userId: string;
  waitsForServer?: (error: unknown) => boolean;
}): NativePageLeavingChanges {
  const leavingKey = leavingChangesListName(options.userId);
  // When a tab of this browser last went: the others hear it (onWrittenElsewhere). A key of its own, apart from the
  // list's name: what reads the list by its name doesn't take it for a change written down.
  const wentKey = serverScopedName(`leafen:page-went:${options.userId}`);
  // The list as it is to be written while the page goes: written once at
  // the end of the step that wrote changes down (a microtask), not once for
  // each — each written alone rewrote the whole list, and a tab closed after
  // 30,000 lines pasted ran past the half second the browser gives a closing
  // page, its last parts gone with it (2026-12-06).
  let unwritten: LeavingRecord[] | null = null;
  const readStored = leavingListReader<LeavingRecord>(leavingKey);
  const readLeaving = (): LeavingRecord[] => unwritten ?? readStored();
  const overflow = leavingOverflow(options.userId);
  // Kept elsewhere: the record put there, and what holds its place in the list; null when it couldn't be.
  const putElsewhere = (record: LeavingPageChange | SealedLeavingChange, text = JSON.stringify(record)): ElsewhereLeavingChange | null => {
    const mutationId = leavingMutationId(record);
    if (!overflow.write(mutationId, text)) return null;
    const pageId = record.kind === "sealed" ? ("pageId" in record ? record.pageId : undefined) : record.input.pageId;
    const tab = (record as { tab?: string }).tab;
    return { kind: "elsewhere", mutationId, at: Date.now(), by: thisTab(), ...(pageId ? { pageId } : {}), ...(tab ? { tab } : {}) };
  };
  // Each record as written, made once however often the list is written.
  const written = new WeakMap<LeavingRecord, string>();
  const textOf = (record: LeavingRecord) => written.get(record) ?? written.set(record, JSON.stringify(record)).get(record)!;
  // Writes the list whatever its size; whether it could. With no room left
  // the largest written down is kept elsewhere, the newest of those as large,
  // its place in the list held by a few words naming it, until the list fits.
  const writeList = (list: LeavingRecord[]): boolean => {
    let records = list;
    const putThere: string[] = [];
    for (;;) {
      try {
        if (records.length) localStorage.setItem(leavingKey, `[${records.map(textOf).join(",")}]`);
        else localStorage.removeItem(leavingKey);
        return true;
      } catch {
        const sizes = records.map((other) => (other.kind === "elsewhere" ? 0 : textOf(other).length));
        const largest = sizes.lastIndexOf(Math.max(...sizes));
        const moved = sizes[largest] > 0 ? putElsewhere(records[largest] as LeavingPageChange | SealedLeavingChange) : null;
        if (!moved) {
          for (const id of putThere) overflow.drop(id);
          return false;
        }
        putThere.push(moved.mutationId);
        records = records.map((other, at) => (at === largest ? moved : other));
      }
    }
  };
  // Whether it is written down (once: one written down again stays where it was), whatever its size (writeList).
  const writeLeaving = (record: LeavingPageChange | SealedLeavingChange, batched = pageLeaving()): boolean => {
    // Let go in another tab, what this one holds is of a history the server no longer has.
    if (copiesLetGoElsewhere(options.userId)) return false;
    try {
      const records = readLeaving();
      const mutationId = leavingMutationId(record);
      const at = records.findIndex((other) => leavingMutationId(other) === mutationId);
      // The change itself takes the place of what was written ahead of it (nativeLeavingAtOnce.ts).
      if (at >= 0 && atOnce.isAhead(mutationId)) return atOnce.replaceAhead(record, mutationId);
      // One written at once as it was made and now kept here for itself (the store held by another tab, the server out
      // of reach) is no longer its tab's alone, nor taken off as if the store had it: it was the only copy, and went.
      if (at >= 0 && (pageLeaving() || !atOnce.forItself(mutationId))) return true;
      const own = { ...records[at] } as LeavingRecord & { tab?: string };
      delete own.tab;
      // In the list itself, which a page reloaded at once reads, and a copy past it where the browser may finish that
      // as the page goes, for a browser killed before the list reached the disk (nativeLeavingOverflow.ts copy).
      const placed = at < 0 && overflow.copy(mutationId, textOf(record)) ? { ...record, copied: true as const } : record;
      const list = at < 0 ? [...records, placed] : records.map((other, place) => (place === at ? own : other));
      if (!batched) return writeList(list);
      if (!unwritten) {
        queueMicrotask(() => {
          const pending = unwritten;
          unwritten = null;
          if (pending) writeList(pending);
        });
      }
      unwritten = list;
      return true;
    } catch {
      // Without storage the change goes as it can, as before.
      return false;
    }
  };
  // Takes a change off what is written down once it went or the store took it; whether it could.
  const dropLeaving = (mutationIds: string | ReadonlySet<string>): boolean => {
    try {
      const gone = typeof mutationIds === "string" ? new Set([mutationIds]) : mutationIds;
      const records = readLeaving();
      const rest = records.filter((other) => !gone.has(leavingMutationId(other)));
      unwritten = null;
      if (rest.length) localStorage.setItem(leavingKey, `[${rest.map(textOf).join(",")}]`);
      else localStorage.removeItem(leavingKey);
      for (const other of records) if ((other.kind === "elsewhere" || "copied" in other) && gone.has(leavingMutationId(other))) overflow.drop(leavingMutationId(other));
      return true;
    } catch {
      return false;
    }
  };
  // Big changes written down as they are made (nativeLeavingAtOnce.ts), in the list as it stands now.
  // Sealed at once under the device's own key (leavingChangeRecord.ts); null while this tab has no key yet.
  const sealForDevice = <Record extends LeavingPageChange & { tab?: string; made?: number }>(record: Record) => sealLeavingForDevice(options.userId, leavingKey, record);
  const atOnce = leavingAtOnce<LeavingRecord>({ userId: options.userId, read: readLeaving, idOf: leavingMutationId, putElsewhere, copy: overflow.copy, drop: dropLeaving,
    seal: sealForDevice, write: (list) => { unwritten = null; return writeList(list); } });
  const lockBox = () => {
    const gate = localBoxIfSettled(options.userId);
    return gate && gate !== "device" && gate !== "pending" ? gate : null;
  };
  const sealedOnItsWay = new Map<string, SealedLeavingChange>();
  // Written at once where it can be — in the clear, or sealed already —
  // before anything is awaited: the page may have no more time.
  const writeDown = async (change: LeavingPageChange): Promise<boolean> => {
    if (localEncryptionMode(options.userId) !== "passphrase") {
      const record = sealForDevice(change);
      return record ? writeLeaving(record) : false;
    }
    const sealed = sealedOnItsWay.get(change.input.mutationId);
    if (sealed) return writeLeaving(sealed);
    // Sealing takes a moment the page may not have: it goes by its request then.
    const box = lockBox();
    if (!box) return false;
    try {
      return writeLeaving(await sealLeavingChange(box, leavingKey, change.input.mutationId, change));
    } catch {
      return false;
    }
  };
  // A page the app closes goes once it is written (sealed, under the lock: a moment it has then).
  const keepLeaving = (change: LeavingPageChange) => holdGoingFor(writeDown(change));
  // The change a record holds; undefined while it can't be read here now (sealed by a lock not open here, kept
  // elsewhere and not read), "gone" for one kept elsewhere that never came whole (its page went first).
  const openLeaving = async (record: LeavingRecord): Promise<LeavingPageChange | undefined | "gone"> => {
    if (record.kind === "elsewhere") {
      const text = await leavingKeptElsewhere(overflow, { key: record.mutationId, at: record.at, tab: record.by }).catch(() => undefined);
      if (text === null || text === undefined) return text === null ? "gone" : undefined;
      return openLeaving(JSON.parse(text) as LeavingPageChange | SealedLeavingChange);
    }
    return record.kind === "sealed" ? openLeavingChange<LeavingPageChange>(lockBox(), leavingKey, record, options.userId) : record;
  };
  const sendChange = (change: LeavingPageChange, signal?: AbortSignal) => sendLeavingChange(change, options, signal);
  // A change the store hasn't taken and the server hasn't answered goes with
  // the page unless it is written down as the page goes, and the store may be
  // what it waits for (another tab keeps it, deviceStoreLock.ts; 2026-11-05: a
  // line typed, an image or a table row made then was gone after a reload).
  const onItsWay = new Map<string, LeavingPageChange>();
  // A change is written down as it is made (nativeLeavingAtOnce.ts), marked as this tab's while it lives: other
  // tabs leave it to this one (liveTabRecord); taken into the store by another meanwhile, it went there ahead of the
  // changes before it and was refused.
  const nowOnItsWay = (change: LeavingPageChange) => {
    const { mutationId } = change.input;
    atOnce.onItsWay(change);
    onItsWay.set(mutationId, change);
    if (!pageLeaving()) going.last();
    const box = localEncryptionMode(options.userId) === "passphrase" ? lockBox() : null;
    if (!box) return;
    // Sealed now, for the page's going, when there is no more time.
    void sealLeavingChange(box, leavingKey, mutationId, change).then((sealed) => {
      if (onItsWay.has(mutationId)) sealedOnItsWay.set(mutationId, sealed);
    }, () => undefined);
  };
  const noLongerOnItsWay = (mutationId: string) => {
    // A request out as the page goes fails before the page's going is heard
    // here: that one is still on its way.
    if (pageLeaving()) return;
    onItsWay.delete(mutationId);
    sealedOnItsWay.delete(mutationId);
    // Taken off together once the store has them all: each taken off alone rewrote the whole list.
    atOnce.taken(mutationId);
  };
  // A page's changes not yet answered here go as one change as the page
  // goes, when they can (nativeLeavingTogether.ts); sent again as it goes
  // only with one more among them, made then — a field's save as it goes
  // may come before the page's going is heard here — and anew once the
  // page is shown again from the back-forward cache and goes again.
  const wentTogether = new Map<string, string>();
  const shownAgain = () => wentTogether.clear();
  const sendTogether = (pageId: string): readonly string[] => {
    const chain = options.unansweredChanges?.(pageId);
    const together = chain ? changesGoingTogether(chain) : null;
    // A request that outlives the page carries little (the browser lets such
    // requests carry 64 KiB in all): a larger one goes after the reload as kept.
    if (!together || JSON.stringify(together.change).length > LEAVING_TOGETHER_MOST) return [];
    const members = together.members.join(" ");
    if (wentTogether.get(pageId) === members) return together.members;
    wentTogether.set(pageId, members);
    void options.sendGraph(together.change).catch(() => undefined);
    return together.members;
  };
  // Each goes as the page goes, once, outliving it where it can (leavingSendsOnce.ts), written down
  // too should it not arrive — but one behind an older change to its page
  // that hasn't been answered is only written down, and goes behind it after
  // the reload: sent beside it, the two reach the server in either order
  // (2026-11-25: a template chosen on a new row's empty body, its making not
  // yet answered, filled the row, then the making arrived and wrote its
  // empty title over the template's). As a change made while the page goes
  // (nativePageMutationBrowser.ts admitAndSendGraph). The page's changes
  // that go together go so first, whether on their way or kept in the store.
  // It hears the page go after what saves as the page goes — a field's
  // words, a write held for its typing to end — that was there when the last
  // change went on its way: such a save joins the changes going together, sent
  // once with the one on its way, instead of that one going by itself first
  // and the two reaching the server in either order (2026-11-27: a row page's
  // title saved as its window went, behind its letter not yet sent).
  // A page's settings changes not yet answered go as one too (settingsGoingTogether).
  const settingsTogether = (): string[] => {
    const byPage = new Map<string, NativeMetadataMutation[]>();
    for (const change of onItsWay.values()) {
      if (change.kind === "metadata") byPage.set(change.input.pageId, [...byPage.get(change.input.pageId) ?? [], change.input]);
    }
    return [...byPage.values()].flatMap((chain) => {
      const joined = settingsGoingTogether(chain);
      if (!joined) return [];
      void options.sendMetadata(joined).catch(() => undefined);
      return joined.after ?? [];
    });
  };
  const leaveOnItsWay = () => {
    const together = new Set([...(options.pagesUnanswered?.() ?? []).flatMap(sendTogether), ...settingsTogether()]);
    for (const change of onItsWay.values()) {
      keepLeaving(change);
      if (together.has(change.input.mutationId) || (change.kind === "graph" && options.olderGraphUnsettled?.(change.input))) continue;
      void sendChange(change).catch(() => undefined);
    }
    onItsWay.clear();
    sealedOnItsWay.clear();
    try {
      localStorage.setItem(wentKey, String(Date.now()));
    } catch {
      // No other tab hears it then: what this one left goes as the store next opens.
    }
  };
  const going = hearPageGoLast(leaveOnItsWay);
  if (typeof window !== "undefined") {
    window.addEventListener("pageshow", shownAgain);
    readyLeavingSeal(options.userId);
  }
  // Whether a record is one a tab alive now (this one too) wrote on its way: that tab sends it.
  const liveTabRecord = async () => {
    const alive = await tabsAlive().catch(() => new Set<string>());
    return (record: LeavingRecord) => {
      const { tab } = record as { tab?: string };
      return !!tab && (tab === thisTab() || alive.has(tab));
    };
  };
  // Another tab keeps the store, so what a page left can't go through it for now: it goes straight out, each taken
  // off as it is answered, and its page's writer hears it answered as the store's lane tells it. One the server can't
  // be reached for waits, with the ones after it. Older changes of its page may lie in the store: right after a tab
  // went the tab keeping the store takes the list behind them, and one sent ahead of them that names what they make
  // waits for them there. Sent past them, the lines of a paste were refused and dropped (2026-12-07: 30,000 lines
  // pasted and the Mac app quit at once, its two tabs opening again, 8,000 lost).
  let sendingLeaving: Promise<void> | null = null;
  const sendLeavingPastStore = () => sendingLeaving ??= (async () => {
    let wentAt = 0;
    try { wentAt = Number(localStorage.getItem(wentKey) ?? 0); } catch { /* No storage: no tab's going is known here. */ }
    if (Date.now() - wentAt < PAST_STORE_AFTER_WENT_MS) return;
    const alive = await liveTabRecord();
    for (const record of readLeaving()) {
      if (alive(record)) continue;
      const change = await openLeaving(record).catch(() => undefined);
      if (change === "gone") {
        if (!dropLeaving(leavingMutationId(record))) return;
        continue;
      }
      // Sealed by a lock not open here, or kept elsewhere and not read: it waits for the store.
      if (!change) return;
      const { mutationId, pageId } = change.input;
      try {
        await sendChange(change);
        if (change.kind === "graph") options.onGraphLane({ kind: "answered", mutationId, pageId });
        else if (change.kind === "creation") options.onGraphLane({ kind: "made", pageId });
      } catch (error) {
        if ((options.waitsForServer?.(error) ?? true) || errorField(error, "code") === graphWireErrorCodes.referenceInvalid) return;
        if (change.kind === "graph") options.onGraphLane({ kind: "answered", mutationId, pageId, refused: true, error });
        // Told with what it wrote, as one refused in the store's lane is: a row's page is read again, its words offered to copy.
        // A page's settings refused say nothing of its making; a page made here refused, or a structure change, do.
        options.onGraphLane({ error, kind: "rejected", pageId, ...leavingChangeAsKept(change), ...(change.kind === "metadata" ? { settings: true as const } : {}) });
      }
      if (!dropLeaving(mutationId)) return;
    }
  })().finally(() => { sendingLeaving = null; });
  // One tab at a time takes what is written down: it is one list for every tab of this browser.
  const oneTabAtATime = async (work: () => Promise<void>) => {
    const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
    if (!locks) return work();
    await locks.request(`${leavingKey}:taking`, { ifAvailable: true }, (lock) => (lock ? work() : undefined));
  };
  // Each is taken off once the store keeps it, so one the store doesn't take (another tab keeps it), or the page
  // going meanwhile, leaves it written down for the next time. One moved twice (two tabs opening the store) is the
  // store's one entry of its mutation, taken by the server once. Those that can be read now, in their order, are
  // kept together — the store takes keeps in the order asked — and taken off in one write: one at a time, each
  // waited for the store behind the page's copy and wrote the list again (30,000 lines reloaded: 21 s to move).
  let movingLeaving: Promise<void> | null = null, lookAgain: ReturnType<typeof setTimeout> | undefined;
  const moveLeaving = (store: LeavingChangesStore) => movingLeaving ??= (async () => {
    const alive = await liveTabRecord();
    const taken = new Set<string>();
    const readable: { change: LeavingPageChange; mutationId: string }[] = [];
    for (const record of readLeaving()) {
      if (alive(record)) continue;
      const change = await openLeaving(record).catch(() => undefined);
      if (change === "gone") taken.add(leavingMutationId(record));
      else if (change) readable.push({ change, mutationId: leavingMutationId(record) });
      else {
        // Not whole yet, it holds back those behind it: looked at once, they waited for the next tab to go.
        if (record.kind === "elsewhere") lookAgain ??= setTimeout(() => { lookAgain = undefined; void oneTabAtATime(() => moveLeaving(store)).catch(() => undefined); }, LOOK_AGAIN_MS);
        break;
      }
    }
    const kept = await Promise.allSettled(readable.map(({ change }) => keepLeavingChange(change, store)));
    kept.forEach((result, at) => { if (result.status === "fulfilled") taken.add(readable[at].mutationId); });
    if (taken.size) dropLeaving(taken);
    if (kept.some((result) => result.status === "fulfilled")) void store.replay().catch(() => undefined);
  })().finally(() => { movingLeaving = null; });

  return {
    writeDown,
    hasKept: () => readLeaving().length > 0,
    async keptChanges() {
      const changes: LeavingPageChange[] = [];
      for (const record of readLeaving()) {
        const change = await openLeaving(record).catch(() => undefined);
        if (change && change !== "gone") changes.push(change);
      }
      return changes;
    },
    // Made as the page goes, it comes after the changes on their way to the
    // store or the server, and is written down after them, to go after them
    // when the store next opens (2026-11-30: a new line's deletion, collected
    // as the tab closed, was written down before the line's turning into a
    // link on its way to the store; after the reload the deletion went first
    // and the line stood on the server again, a link).
    keep(change) {
      for (const older of onItsWay.values()) if (older.input.mutationId !== change.input.mutationId) keepLeaving(older);
      keepLeaving(change);
    },
    nowOnItsWay,
    writeAhead: atOnce.ahead,
    inStore: atOnce.taken,
    noLongerOnItsWay,
    goTogether(input) {
      options.unsettle?.(input);
      sendTogether(input.pageId);
    },
    sendPastStore: sendLeavingPastStore,
    moveInto: moveLeaving,
    nameUnnamed: () => nameUnnamedAgain(options.userId, (record) => writeList([...readLeaving(), record])),
    pagesKept() {
      const pages = new Set<string>();
      for (const record of readLeaving()) {
        const pageId = record.kind === "elsewhere" || record.kind === "sealed" ? ("pageId" in record ? record.pageId : undefined) : record.input.pageId;
        if (!pageId) return "every";
        pages.add(pageId);
      }
      return pages;
    },
    onWrittenElsewhere(listener) {
      if (typeof window === "undefined") return () => undefined;
      // A tab hears "storage" only of the other tabs' writes; a list taken off whole leaves nothing to take.
      const heard = (event: StorageEvent) => {
        if (event.key === leavingKey && event.newValue) listener(false);
        else if (event.key === wentKey && event.newValue) listener(true);
      };
      window.addEventListener("storage", heard);
      return () => window.removeEventListener("storage", heard);
    },
    oneTabAtATime,
    discard() {
      unwritten = null;
      overflow.clear();
      try {
        localStorage.removeItem(leavingKey);
      } catch {
        // Nothing was kept there then.
      }
    },
    dispose() {
      clearTimeout(lookAgain);
      going.stop();
      if (typeof window !== "undefined") window.removeEventListener("pageshow", shownAgain);
    },
  };
}
