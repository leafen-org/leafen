import {
  createOutboxBrowserRuntime,
  type OutboxBrowserRuntime,
  type OutboxPendingSettlement,
} from "./outbox";
import { createNativePageMutationLegacySource } from "./nativePageMutationLegacy";
import {
  createNativeLaneAnswers,
  createNativePageMutationOutbox,
  type NativeGraphLaneEvent,
  type NativeGraphMutation,
  type NativeGraphMutationDelivery,
  type NativeMetadataMutation,
  type NativePageCreation,
  type NativePageMutation,
  type NativePageMutationDelivery,
  type NativePageMutationLegacyPort,
  type NativePageMutationLegacyTurn,
  type NativePageMutationReplayTurn,
} from "./nativePageMutationOutbox";
import type { Page } from "@/workspaceMembershipWire.generated";
import { createAnsweredLately } from "./answeredLately";
import { pageLeaving } from "./pageLeaving";
import { BOOTSTRAP_CACHE, markCacheBehind } from "./cacheStaleness";
import { refuseCopiesLetGoElsewhere } from "./dataEpoch";
import { serverScopedName } from "./serverOrigin";
import { asStoreWorkNobodyAwaits, isDeviceStoreOut } from "./deviceStoreLock";
import { createNativePageLeavingChanges, type LeavingChangesStore, type LeavingPageChange } from "./nativePageMutationLeaving";
import { createNativePageMutationPastStore } from "./nativePageMutationPastStore";
import { createNativeGraphPagesTracker, type NativeGraphPagesWaiting } from "./nativeGraphPagesWaiting";
import { createNativePageStoreOpening } from "./nativePageStoreOpening";
import { createNativePageTextChains } from "./nativePageTextChain";
import { madeAgainWhenRefused, type RemakesGraph } from "./graphMadeAgain";
import { sendTextPastHeldStore } from "./nativePageTextPastStore";
import type { PagesWithKeptChanges } from "./nativeOutboxKeptPages";
import { createNativeKeptChangeReads } from "./nativePageMutationKeptReads";
import { OUTBOX_DATABASE_BOUNDS, unopenedOutbox } from "./outboxUnopened";
import { sendsOnce } from "./leavingSendsOnce";

const PAGE_MUTATION_TAB_ID = "native-page-mutations";

const NATIVE_PAGE_MUTATION_BOUNDS = {
  maxBaseCursor: Number.MAX_SAFE_INTEGER,
  maxContentCharacters: Number.MAX_SAFE_INTEGER,
  maxEntriesPerStep: 32,
  maxMutationIdCharacters: 128,
  maxPageIdCharacters: 128,
} as const;

const NATIVE_PAGE_MUTATION_RUNTIME_BOUNDS = {
  coordinator: { maxMutationsPerBatch: 32 },
  database: OUTBOX_DATABASE_BOUNDS,
  // As many parts of the screen as listen (2026-10-13: a ninth threw).
  invalidation: { maxListeners: Number.MAX_SAFE_INTEGER },
  maxUserIdCharacters: 64,
  operation: {
    maxEntries: 32,
    maxEntryKeyCharacters: 192,
    maxNestingDepth: 8,
    maxOperationItems: 32,
  },
  pending: {
    maxActiveUsers: 1,
    maxEntryKeyCharacters: 192,
    maxListeners: Number.MAX_SAFE_INTEGER,
    maxUserIdCharacters: 64,
  },
} as const;

/** What a page's editor needs of the outbox to keep its structure changes. */
export type NativeGraphMutationOutbox = Pick<
  NativePageMutationBrowser<unknown>,
  "admitAndSendGraph" | "graphPagesWaiting" | "keepGraph" | "pendingGraphOperations" | "pendingGraphWrites" | "subscribeChanges" | "subscribeChangesElsewhere"
  | "subscribeGraphLane"
>;

export interface NativePageMutationBrowser<TResult> {
  admitAndSend(input: NativePageMutation): Promise<NativePageMutationDelivery<TResult>>;
  /** Keeps a page's structure changes and sends them after every older change kept. */
  admitAndSendGraph(input: NativeGraphMutation, signal?: AbortSignal): Promise<NativeGraphMutationDelivery>;
  /** Keeps a page's structure changes on the device as they are made, to be sent by admitAndSendGraph in turn; `ahead`, the part of a big one still collected, only written down (nativeLeavingAtOnce.ts). */
  keepGraph(input: NativeGraphMutation, ahead?: boolean): Promise<void>;
  /** Keeps a page's settings change on the device as it is made, to be sent by admitAndSendMetadata in turn. */
  keepMetadata(input: NativeMetadataMutation): Promise<void>;
  /** Keeps a page's settings change (title, icon, …) and sends it after every older change kept. */
  admitAndSendMetadata(input: NativeMetadataMutation, signal?: AbortSignal): Promise<NativeGraphMutationDelivery>;
  /**
   * Keeps a page made here on the device before it opens, and says whether it
   * could: a read of the page waits until the server made it.
   */
  keepPageCreation(input: NativePageCreation): Promise<boolean>;
  /** Sends a page made here, kept with keepPageCreation, after every older change kept. */
  admitAndSendPageCreation(input: NativePageCreation, signal?: AbortSignal): Promise<NativeGraphMutationDelivery>;
  /** The pages made here the server doesn't have yet: what a page list read from it is shown with. */
  pendingNewPages(): Promise<Page[]>;
  graphPagesWaiting: NativeGraphPagesWaiting;
  /**
   * Holds what asks the server about a page made here until this outbox made
   * it (pagesNotYetMade), from when the outbox is the one in use until the
   * returned function or dispose: one made and never used holds nothing.
   */
  tellPagesNotYetMade(): () => void;
  /** The structure changes kept for a page, oldest first, but those of the writes named `shown`. */
  pendingGraphOperations(pageId: string, shown?: readonly string[]): Promise<unknown[]>;
  /** The writes of structure changes kept for a page, oldest first, each with its id, and a row's values or a form written by its own route. */
  pendingGraphWrites(pageId: string): Promise<{ mutationId: string; operations: unknown[]; rowValues?: NativeGraphMutation["rowValues"]; formSave?: NativeGraphMutation["formSave"] }[]>;
  /** The settings changes kept for each page, oldest first: what a page list read from the server is shown with until they go. */
  pendingPageMetadata(): Promise<Map<string, NativeMetadataMutation[]>>;
  /** The pages whose changes this device keeps, of any app's format, or "every" when that can't be read now (nativeOutboxKeptPages.ts). */
  pagesWithKeptChanges(): Promise<PagesWithKeptChanges>;
  subscribeGraphLane(listener: (event: NativeGraphLaneEvent) => void): () => void;
  clearEmptyUnderCustody(): Promise<void>;
  discardAll(): Promise<void>;
  dispose(): Promise<void>;
  hasPending(): Promise<boolean>;
  /**
   * The changes of the account this device holds, asked before they are let
   * go with it (a sign-out, the server's data taken anew). Some behind a lock
   * this tab goes on without (online only) can't be told: it throws then,
   * where readPendingCount says none of them waits to be sent from here.
   */
  readHeldCount(): Promise<number>;
  migrateLegacy(): Promise<NativePageMutationLegacyTurn>;
  /** The changes waiting here to be sent from this tab. */
  readPendingCount(): Promise<number>;
  replay(): Promise<NativePageMutationReplayTurn>;
  resetCustody(): Promise<void>;
  runCustodyExclusive<T>(work: () => Promise<T>): Promise<T>;
  subscribeChanges(listener: () => void): () => void;
  /** Hears only what another tab changed in the outbox. */
  subscribeChangesElsewhere(listener: () => void): () => void;
  subscribePending(listener: (
    pendingCount: number,
    settlement?: OutboxPendingSettlement,
  ) => void): () => void;
}

type NativePageMutationOpenResult<TResult> = { kind: "network-only" } | { kind: "unavailable" } | {
  kind: "ready"; legacy: NativePageMutationLegacyPort; owner: ReturnType<typeof createNativePageMutationOutbox<TResult>>; runtime: OutboxBrowserRuntime;
  /** Puts what tabs gone left on this device where it goes — the store, the pages' copies: as it opens, and again as another tab goes (nativePageMutationPastStore.ts). */
  takeLeft(): Promise<void>;
  /** Puts what is written down there into it alone. */
  takePast(): Promise<void>;
};

export function createNativePageMutationOutboxBrowser<TResult>(options: {
  /** The cursor the server's answer to a page's text gave the page: the next text written here goes on it. */
  answeredCursor?: (result: TResult) => number | null | undefined;
  factory?: IDBFactory;
  send(input: NativePageMutation, signal?: AbortSignal): Promise<TResult>;
  sendGraph?: (input: NativeGraphMutation, signal?: AbortSignal) => Promise<unknown>;
  /** Sends a graph change refused for what it names made again (graphMadeAgain.ts). */
  remakeGraph?: RemakesGraph;
  sendMetadata?: (input: NativeMetadataMutation, signal?: AbortSignal) => Promise<unknown>;
  sendPageCreation?: (input: NativePageCreation, signal?: AbortSignal) => Promise<unknown>;
  userId: string;
  /** Whether a change kept here that failed waits for the server rather than being refused (nativePageMutationFailure.ts graphWriteWaitsForServer). */
  waitsForServer?: (error: unknown) => boolean;
  /** Takes, after what was written down as a page went, what a tab gone kept beside the store: typed values into it (typedDraftSender.ts), its pages' text into their copies (leftPageTextSend.ts). */
  takeLeftBeside?: (store: Pick<LeavingChangesStore, "keepGraph" | "keepMetadata" | "replay"> & Pick<ReturnType<typeof createNativePageMutationOutbox<TResult>>, "pendingGraph" | "pendingMetadata">) => Promise<void>;
}): NativePageMutationBrowser<TResult> {
  // Each page's texts take turns however the store opens, or without it, and each goes once (leavingSendsOnce.ts).
  const texts = createNativePageTextChains<TResult>(options.answeredCursor, options.waitsForServer), sendText = sendsOnce(options.send);
  // What the lane answered outlives an owner too, so no writer sends it twice; a change out or answered goes no more (leavingSendsOnce.ts).
  const answers = createNativeLaneAnswers();
  // Each is kept a while once answered, for a standby that takes the server's data over (answeredLately.ts).
  const lately = createAnsweredLately({ userId: options.userId, onGraphLane: (event) => onGraphLane(event), sends: {
    graph: options.sendGraph ?? (() => Promise.reject(new Error("Graph mutations have no transport."))),
    metadata: options.sendMetadata ?? (() => Promise.reject(new Error("Page settings changes have no transport."))),
    creation: options.sendPageCreation ?? (() => Promise.reject(new Error("Page creations have no transport."))),
  } });
  const graphTransport = lately.keeping("graph");
  // Refused for what it names, a change is made again within its one request, whose answer is its own (graphMadeAgain.ts).
  const sendGraph = (input: NativeGraphMutation, signal?: AbortSignal, goesBehind?: () => boolean | Promise<boolean>) => (
    sendsOnce(madeAgainWhenRefused(graphTransport, options.remakeGraph, (event) => onGraphLane(event), goesBehind))(input, signal));
  const sendMetadata = sendsOnce(lately.keeping("metadata"));
  const sendPageCreation = sendsOnce(lately.keeping("creation"));
  const tracker = createNativeGraphPagesTracker({
    answers,
    readKept: () => store.run(async (result) => (result.kind === "ready"
      ? { graph: await result.owner.pendingGraph(), made: await result.owner.pendingPageCreations() } : null)),
    watchChanges: (onChange) => subscribeReady((runtime) => runtime.subscribeChanges(onChange)),
  });
  const { onGraphLane } = tracker;
  const leaving = createNativePageLeavingChanges({
    olderGraphUnsettled: tracker.olderGraphUnsettled,
    unansweredChanges: tracker.unansweredChanges,
    pagesUnanswered: tracker.pagesUnanswered,
    unsettle: tracker.unsettle,
    onGraphLane,
    // One refused there may name what a change still in the store makes: it stays written down for the lane.
    sendGraph: (input, signal) => sendGraph(input, signal, () => true),
    sendMetadata,
    sendPageCreation,
    userId: options.userId,
    ...(options.waitsForServer ? { waitsForServer: options.waitsForServer } : {}),
  });
  const runtimeSubscriptions = new Set<{
    attach(runtime: OutboxBrowserRuntime): void;
    dispose(): void;
  }>();
  const store = createNativePageStoreOpening<NativePageMutationOpenResult<TResult>>((opening) => (
    createOutboxBrowserRuntime({
      bounds: NATIVE_PAGE_MUTATION_RUNTIME_BOUNDS,
      ...(options.factory === undefined ? {} : { factory: options.factory }),
      onCustodyInvalidated: opening.anew,
      onStoreLost: opening.lost,
      scope: serverScopedName(""),
      tabId: PAGE_MUTATION_TAB_ID,
      userId: options.userId,
    }).then((result) => {
      if (result.kind !== "ready") return result;
      const legacy = createNativePageMutationLegacySource(NATIVE_PAGE_MUTATION_BOUNDS, options.factory);
      // What was written down of a change as it was made goes once the store has it (nativeLeavingAtOnce.ts).
      const set: OutboxBrowserRuntime["set"] = async (entryKey, operation) => {
        refuseCopiesLetGoElsewhere(options.userId);
        const receipt = await result.runtime.set(entryKey, operation);
        leaving.inStore(entryKey.slice(entryKey.indexOf(":") + 1));
        return receipt;
      };
      const owner = createNativePageMutationOutbox({
        bounds: NATIVE_PAGE_MUTATION_BOUNDS,
        onGraphLane,
        outbox: { ...result.runtime, set },
        send: sendText,
        sendGraph,
        sendMetadata,
        sendPageCreation,
        texts,
        answers,
        ...(options.waitsForServer ? { waitsForServer: options.waitsForServer } : {}),
      });
      for (const subscription of runtimeSubscriptions) {
        subscription.attach(result.runtime);
      }
      // A change kept past the store as a page went, or typed by a tab gone, was kept before this tab opened (ownUnanswered); its turn goes again soon while the store is kept elsewhere.
      const keptBefore = { keepMetadata: owner.keepMetadata, keepPageCreation: owner.keepPageCreation, replay: owner.replaySoon,
        keepGraph: (input: NativeGraphMutation) => owner.keepGraph(input).then((kept) => { if (kept) tracker.keptBefore(input); return kept; }) };
      // What was typed, and a page's text, goes in after what was written down as a page went, what no list named a while named again too (its wait outside the store's work, nameUnnamed): the store holds what the fields sent before their records are read. One tab at a time (another moving it meanwhile takes it whole), and nobody waits on it.
      const take = (work: () => Promise<unknown> | undefined) => asStoreWorkNobodyAwaits(async () => { await work(); }).catch(() => undefined);
      const takeLeft = () => take(() => leaving.moveInto(keptBefore)).then(() => leaving.nameUnnamed().catch(() => false)).then((named) => named ? take(() => leaving.moveInto(keptBefore)) : undefined)
        .then(() => take(() => options.takeLeftBeside?.({ ...keptBefore, pendingGraph: owner.pendingGraph, pendingMetadata: owner.pendingMetadata })));
      void leaving.oneTabAtATime(takeLeft);
      return { ...result, legacy, owner, takeLeft, takePast: () => leaving.moveInto(keptBefore) };
    })
    // What is written down while the store can't be had goes as pastStore says: into the store had again, ahead of the next change handed in.
  ), () => pastStore.storeHeld(), (result) => result.kind === "ready" && pastStore.wrote() ? result.takePast() : null);
  const currentOpening = store.current;
  // A change made while the store can't be had goes straight to the server,
  // as without a store, and is kept past it when the server can't take it (`held`).
  const openingOrServer = async () => (await store.orOut()) ?? { held: true, kind: "network-only" } as const;
  const pastStore = createNativePageMutationPastStore({
    leaving,
    tracker,
    sendGraph,
    inStore: () => store.run((result) => result.kind === "ready" ? result.owner.pendingGraph() : null).catch(() => null),
    takeIntoStore: async (went) => {
      const result = await currentOpening();
      if (result.kind !== "ready") return false;
      await result.takeLeft();
      // A turn given up on a store that can't be had leaves more to send, at the next look (nativePageMutationRecovery.ts).
      return went && (await result.owner.replay().catch((error: unknown) => { if (isDeviceStoreOut(error)) return { hasMore: true }; throw error; })).hasMore;
    },
    onGraphLane,
    waitsForServer: options.waitsForServer ?? (() => true),
  });
  /**
   * Sends a page's structure or settings change through the store, or past it while it can't be had, in the place it
   * takes in the line of changes as this is called (nativePageStoreOpening.ts handIn); one neither the store nor the
   * server can take now is kept past the store, as is one behind such a one of its page (nativePageMutationPastStore.ts).
   * Without a store here (the online-only choice) it goes as it is or fails.
   */
  const sendKeeping = (change: Exclude<LeavingPageChange, { kind: "creation" }>, signal?: AbortSignal) => store.handIn(async (opened, handed) => {
    const keepsHere = !opened || opened.kind === "ready";
    const turn = { ...handed, past: () => handed.past().then(() => keepsHere ? pastStore.behind(change.input) : undefined) };
    const attempt = async (result: typeof opened): Promise<NativeGraphMutationDelivery> => {
      if (result?.kind === "ready") {
        return change.kind === "graph"
          ? result.owner.admitAndSendGraph(change.input, signal, turn)
          : result.owner.admitAndSendMetadata(change.input, signal, turn);
      }
      await turn.past();
      const sent = change.kind === "graph" ? sendGraph(change.input, signal) : sendMetadata(change.input, signal);
      return { result: await sent, state: "committed" };
    };
    try {
      return await attempt(opened);
    } catch (error) {
      if (!keepsHere) throw error;
      return pastStore.keep(change, error, async () => attempt(await store.orOut()));
    }
  }, change.input.mutationId);

  const requireAvailable = () => new Error("Browser outbox durable storage is unavailable.");
  const subscribeReady = (
    subscribe: (runtime: OutboxBrowserRuntime) => () => void,
  ) => {
    let active = true;
    let runtime: OutboxBrowserRuntime | null = null;
    let unsubscribe: (() => void) | null = null;
    const subscription = {
      attach(nextRuntime: OutboxBrowserRuntime) {
        if (!active || runtime === nextRuntime) return;
        unsubscribe?.();
        runtime = nextRuntime;
        unsubscribe = subscribe(nextRuntime);
      },
      dispose() {
        if (!active) return;
        active = false;
        runtime = null;
        unsubscribe?.();
        unsubscribe = null;
        runtimeSubscriptions.delete(subscription);
      },
    };
    runtimeSubscriptions.add(subscription);
    // The initial durable count read reports an opening that fails to the visible projection; subscriptions cannot publish
    // an asynchronous error.
    void currentOpening().then((result) => {
      if (active && result.kind === "ready") subscription.attach(result.runtime);
    }, () => undefined);
    return subscription.dispose;
  };

  // What a tab online only under the passphrase lock left unopened.
  const unopened = unopenedOutbox({ bounds: NATIVE_PAGE_MUTATION_RUNTIME_BOUNDS.database, ...(options.factory === undefined ? {} : { factory: options.factory }),
    scope: serverScopedName(""), userId: options.userId });
  // What this device keeps, in the store and past it, read for the screen (nativePageMutationKeptReads.ts).
  const keptReads = createNativeKeptChangeReads({ store, leaving, answers, maxEntriesPerStep: NATIVE_PAGE_MUTATION_BOUNDS.maxEntriesPerStep });

  return {
    // A store this browser can't keep (no IndexedDB, or its key couldn't be made) keeps nothing, as the online-only
    // choice: a change goes straight to the server, and nothing waits here (2026-10-26: such a page refused the change and
    // said the connection was lost). One kept elsewhere past the wait as it opens keeps it once it is free (nativePageTextPastStore.ts).
    // A page's texts are no part of the line the changes are handed in on: each goes by when it was written (nativePageTextChain.ts).
    async admitAndSend(input) {
      const result = await openingOrServer();
      if (result.kind === "ready") return tracker.waitsHere(input, result.owner.admitAndSend(input));
      return sendTextPastHeldStore(input, { send: (text) => texts.send(text, (next) => sendText(next), true), leave: () => undefined,
        keep: (text) => currentOpening().then((opened) => opened.kind === "ready" ? opened.owner.admitAndSend(text) : Promise.reject(requireAvailable())),
        unsaved: (pageId) => onGraphLane({ kind: "unsaved", pageId }), waitsForServer: (error) => "held" in result && (options.waitsForServer ?? (() => true))(error) });
    },
    // As the page goes there is no time to keep a change in the store: it goes straight out, in a request that outlives
    // the page (pageLeaving) — unless an older change to the page hasn't reached the server. Sent ahead of it, it would
    // be overwritten when that one is sent again after the reload, and not sent again itself, the server having it
    // already (2026-11-07: a new row's title typed and entered just before a reload was overwritten by the row's
    // making, its title empty). Then it is kept for the reload, after the older one — as the changes on their way are
    // as it goes (nativePageMutationLeaving.ts leaveOnItsWay): written down too should it not arrive, and older for the
    // next one the page makes as it goes, unanswered meanwhile — and goes with the older ones, as one change, when they
    // can go so (nativeLeavingTogether.ts).
    async admitAndSendGraph(input, signal) {
      if (pageLeaving()) {
        leaving.keep({ kind: "graph", input });
        store.wentPastLine(input.mutationId);
        if (tracker.olderGraphUnsettled(input)) { leaving.goTogether(input); return { state: "kept" }; }
        tracker.unsettle(input);
        try {
          return { result: await sendGraph(input, signal), state: "committed" };
        } finally {
          tracker.settle(input);
        }
      }
      leaving.nowOnItsWay({ kind: "graph", input });
      tracker.unsettle(input);
      // Answered, or refused (thrown: the change is gone), it no longer waits; kept, it does.
      let kept = false;
      try {
        const delivery = await sendKeeping({ kind: "graph", input }, signal);
        kept = delivery.state === "kept";
        return delivery;
      } finally {
        if (kept) tracker.inStore(input); else tracker.settle(input);
        leaving.noLongerOnItsWay(input.mutationId);
      }
    },
    async keepGraph(input, ahead) {
      if (ahead) return leaving.writeAhead({ kind: "graph", input });
      if (pageLeaving()) {
        leaving.keep({ kind: "graph", input });
        // Behind an older one not yet answered, it goes with it as admitAndSendGraph does.
        if (tracker.olderGraphUnsettled(input)) leaving.goTogether(input);
        return;
      }
      tracker.unsettle(input);
      leaving.nowOnItsWay({ kind: "graph", input });
      // It stands in the line till it is sent, but for a page's database (pageKind), sent once a change that may come after it made its page.
      const waits = await store.handInKeep((result) => result.kind === "ready" ? result.owner.keepGraph(input, true) : null, input.mutationId, !input.pageKind);
      if (waits === null) return;
      // One another writer's turn sent already is answered, not kept again.
      if (waits) tracker.inStore(input); else tracker.settle(input);
      leaving.noLongerOnItsWay(input.mutationId);
    },
    // Kept, a page's settings change stays on its way until admitAndSendMetadata hears it answered: as the page goes, the
    // page's changes not yet answered go as one (nativeLeavingTogether.ts), one made as it goes among them.
    async keepMetadata(input) {
      if (pageLeaving()) leaving.keep({ kind: "metadata", input });
      leaving.nowOnItsWay({ kind: "metadata", input });
      if (pageLeaving()) return;
      await store.handInKeep((result) => result.kind === "ready" && result.owner.keepMetadata(input, true), input.mutationId, true);
    },
    async admitAndSendMetadata(input, signal) {
      // The lists' cached copy shows the page as it was until the answer is kept there (cacheStaleness).
      markCacheBehind(options.userId, BOOTSTRAP_CACHE, Date.now());
      if (pageLeaving()) {
        store.wentPastLine(input.mutationId);
        return { result: await sendMetadata(input, signal), state: "committed" };
      }
      leaving.nowOnItsWay({ kind: "metadata", input });
      try {
        return await tracker.waitsHere(input, sendKeeping({ kind: "metadata", input }, signal));
      } finally {
        leaving.noLongerOnItsWay(input.mutationId);
      }
    },
    async keepPageCreation(input) {
      // Written down now, on its way till answered, refused or kept for the server, as the changes made in it are
      // (nativeLeavingAtOnce.ts). Made already by another writer's turn, it isn't kept again: its sending hears the answer.
      leaving.nowOnItsWay({ kind: "creation", input });
      if (!(await store.handInKeep((result) => result.kind === "ready" && result.owner.keepPageCreation(input, true), input.mutationId))) return false;
      tracker.creationKept(input.pageId);
      return true;
    },
    async admitAndSendPageCreation(input, signal) {
      try {
        return await store.handIn(async (result, turn): Promise<NativeGraphMutationDelivery> => {
          if (result?.kind !== "ready") return { result: await turn.past().then(() => sendPageCreation(input, signal)), state: "committed" };
          const delivery = await result.owner.admitAndSendPageCreation(input, signal, turn)
            .catch((error: unknown) => { tracker.creationAnswered(input.pageId); throw error; });
          if (delivery.state !== "kept") tracker.creationAnswered(input.pageId);
          return delivery;
        }, input.mutationId);
      } finally {
        leaving.noLongerOnItsWay(input.mutationId);
      }
    },
    async clearEmptyUnderCustody() {
      const result = await currentOpening();
      if (result.kind === "ready") return result.runtime.clearEmptyUnderCustody();
      throw requireAvailable();
    },
    async discardAll() {
      leaving.discard();
      tracker.forgetCreations();
      const result = await currentOpening();
      if (result.kind === "ready") return result.runtime.discardAllEntries();
      if (result.kind === "network-only") await unopened.clear();
    },
    async dispose() {
      store.dispose();
      tracker.dispose();
      pastStore.dispose();
      leaving.dispose();
      lately.dispose();
      for (const subscription of [...runtimeSubscriptions]) subscription.dispose();
      const result = await store.had();
      if (result?.kind === "ready") await result.runtime.dispose();
    },
    graphPagesWaiting: tracker.pages,
    tellPagesNotYetMade: () => tracker.tellNotYetMade(),
    hasPending: () => store.run((result) => result.kind === "ready" && result.runtime.hasAnyEntries()),
    async migrateLegacy() {
      // With the store held by another tab, that tab sends what it keeps.
      const result = await openingOrServer();
      if (result.kind === "ready") {
        return result.runtime.runReplayExclusive(() => result.owner.migrateLegacy(result.legacy));
      }
      return { hasMore: false, migrated: 0 };
    },
    pendingNewPages: keptReads.pendingNewPages,
    pendingPageMetadata: keptReads.pendingPageMetadata,
    pendingGraphOperations: keptReads.pendingGraphOperations,
    pendingGraphWrites: keptReads.pendingGraphWrites,
    pagesWithKeptChanges: keptReads.pagesWithKeptChanges,
    readHeldCount: () => store.run(async (result) => {
      if (result.kind === "ready") return result.runtime.durablePendingCount();
      if (result.kind === "network-only" && (leaving.hasKept() || await unopened.count() > 0)) throw new Error("Changes kept here are locked away from this tab.");
      return 0;
    }),
    readPendingCount: () => store.run((result) => result.kind === "ready" ? result.runtime.durablePendingCount() : 0),
    replay() {
      // A store kept elsewhere past the wait as it opens gives the turn up, and it goes again soon (nativePageMutationRecovery.ts).
      return store.run<NativePageMutationReplayTurn>((result) => result.kind === "ready" ? result.owner.replay() : { committed: 0, deferred: false, hasMore: false });
    },
    async resetCustody() {
      const previous = currentOpening();
      const result = await previous;
      if (result.kind === "ready") await result.runtime.dispose();
      await store.reopen(previous);
    },
    async runCustodyExclusive(work) {
      const result = await currentOpening();
      if (result.kind === "ready") return result.runtime.runCustodyExclusive(work);
      throw requireAvailable();
    },
    subscribeChanges(listener) {
      return subscribeReady((runtime) => runtime.subscribeChanges(listener));
    },
    subscribeChangesElsewhere(listener) {
      return subscribeReady((runtime) => runtime.subscribeChangesElsewhere(listener));
    },
    subscribeGraphLane(listener) {
      return tracker.subscribeLane(listener);
    },
    subscribePending(listener) {
      return subscribeReady((runtime) => runtime.subscribePending(listener));
    },
  };
}
