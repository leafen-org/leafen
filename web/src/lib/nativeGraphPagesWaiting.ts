import type {
  NativeGraphLaneEvent,
  NativeGraphMutation,
} from "./nativePageMutationOutbox";
import { tellPagesNotYetMade } from "./pagesNotYetMade";
import { notePageMade, notePageMaking } from "./pagesMadeAheadOfLists";
import type { NativeLaneAnswers } from "./nativeLaneKeeping";
import { hearRefusedElsewhere, tellRefused, tellRowsRefused } from "./refusedElsewhere";
import { createOwnGraphChangesUnanswered } from "./ownGraphChangesUnanswered";

// How long the outbox stays still before a tab whose pages wait reads it again, and the longest it waits so.
const STILL_MS = 1_000;
const LATEST_READ_MS = 30_000;

/**
 * The pages whose structure changes the outbox keeps for the server, and the
 * pages made here it hasn't made yet: a read of such a page waits until they
 * went, so it doesn't take them off screen or find no page.
 */
export interface NativeGraphPagesWaiting {
  has(pageId: string): boolean;
  /** The page's graph changes kept or sent from this tab and not yet answered to it, oldest first. */
  unanswered(pageId: string): readonly string[];
  /**
   * Those, and the page's graph changes the outbox kept before this tab
   * opened — before its reload — and hasn't sent yet: what shows the page
   * here waits for them all before it draws the server's state of it.
   */
  ownUnanswered(pageId: string): readonly string[];
  /** Settles once the pages kept before this tab opened are known. */
  ready(): Promise<void>;
  subscribe(listener: () => void): () => void;
}

/** What the outbox keeps for the server, as one read of its store finds it. */
export interface NativeGraphKept {
  graph: Map<string, unknown[]>;
  made: { pageId: string }[];
}

/**
 * This tab's account of the pages that wait for the server (the graph lane's
 * kept pages and the pages made here not yet made), and of the order of a
 * page's graph changes not yet answered.
 */
export interface NativeGraphPagesTracker {
  pages: NativeGraphPagesWaiting;
  /** What the outbox tells of its graph lane: kept, drained, made or refused. */
  onGraphLane(event: NativeGraphLaneEvent): void;
  subscribeLane(listener: (event: NativeGraphLaneEvent) => void): () => void;
  unsettle(input: NativeGraphMutation): void;
  /**
   * The page's graph changes made in this tab and not yet answered, oldest
   * first, as they were made; null while changes kept before this tab
   * opened wait ahead of them (what goes together as the page goes,
   * nativeLeavingTogether.ts).
   */
  unansweredChanges(pageId: string): NativeGraphMutation[] | null;
  /** The pages that have such changes. */
  pagesUnanswered(): string[];
  /** A change kept before this tab opened, moved into the outbox as it opens (one kept past it as a page went). */
  keptBefore(input: Pick<NativeGraphMutation, "mutationId" | "pageId">): void;
  settle(input: NativeGraphMutation): void;
  /** A change of this tab's not yet answered is in the store by now, where the lane finds it as it next reads what is kept. */
  inStore(input: NativeGraphMutation): void;
  /** Marks a settings change or a text that stays kept here as this tab's, which hears another tab's turn refused it (refusedElsewhere.ts). */
  waitsHere<Delivery extends { state: string }>(input: { mutationId: string }, delivered: Promise<Delivery>): Promise<Delivery>;
  /**
   * A change of this tab's kept past the store, which can't be had: its page
   * waits for it as for one kept in it, until it is answered
   * (nativePageMutationPastStore.ts).
   */
  keptPast(input: NativeGraphMutation): void;
  /** The changes kept past the store and not yet answered. */
  keptPastStore(): NativeGraphMutation[];
  /** One of them went into the store this tab has open: its page waits for the store's changes. */
  pastIntoStore(input: NativeGraphMutation): void;
  /** Whether an older change to the page, kept or sent, hasn't been answered. */
  olderGraphUnsettled(input: NativeGraphMutation): boolean;
  creationKept(pageId: string): void;
  creationAnswered(pageId: string): void;
  /** Forgets the pages made here and what was kept past the store, as this device's changes are let go. */
  forgetCreations(): void;
  /**
   * Tells what asks the server about a page that its making waits in this
   * outbox (pagesNotYetMade), until the returned function or dispose stops it.
   */
  tellNotYetMade(): () => void;
  dispose(): void;
}

/**
 * The data sources a graph change makes or changes (its upsertDataSource
 * steps), and the databases it makes or changes by their blocks, whose IDs
 * are their addresses (inlineDatabaseAddress.ts).
 */
function dataSourcesUpserted(operations: readonly unknown[]): string[] {
  const ids: string[] = [];
  for (const operation of operations) {
    const kind: unknown = operation && typeof operation === "object" ? Reflect.get(operation, "kind") : undefined;
    const value: unknown = kind === "upsertDataSource" ? Reflect.get(operation as object, "dataSource")
      : kind === "upsertBlock" ? Reflect.get(operation as object, "block") : undefined;
    if (!value || typeof value !== "object" || (kind === "upsertBlock" && Reflect.get(value, "type") !== "inline_database")) continue;
    const id: unknown = Reflect.get(value, "id");
    if (typeof id === "string" && id) ids.push(id);
  }
  return ids;
}

// The pages whose making this tab heard answered, by any outbox of its, the latest few hundred; and what each tracker
// of this tab hears it by. A read of the store under way may still find such a making kept, its entry leaving the store
// only once the step that sent it ends; and an outbox let go (its account signed out and in again in this tab) leaves
// its step to go on, the one made after hearing nothing of what that step sent. Taken for one still being made, the
// page waited for an answer already given, and so did what asked the server about it (2026-12-14: a title typed in a
// new page as the tab reloaded at once, its making sent again by the first of two outboxes the app made as it opened
// and answered just before the second's first read; the title's send waited on the page, gave up, and the page stayed
// untitled, 3 in 6 — the tab keeps one outbox for an account now, components/auth/useAccountOutbox.ts).
const makingsAnswered = new Set<string>();
const MAKINGS_ANSWERED_MOST = 512;
const trackersHere = new Set<(pageId: string) => void>();
function makingAnswered(pageId: string) {
  makingsAnswered.delete(pageId);
  makingsAnswered.add(pageId);
  if (makingsAnswered.size > MAKINGS_ANSWERED_MOST) makingsAnswered.delete(makingsAnswered.values().next().value!);
  for (const heard of [...trackersHere]) heard(pageId);
}

export function createNativeGraphPagesTracker(options: {
  /** What the lane's turns answered, another tab's refusals with them. */
  answers: NativeLaneAnswers;
  /** Reads what the outbox keeps, or null when there is no store to read. */
  readKept(): Promise<NativeGraphKept | null>;
  /** Watches the outbox's changes; the returned function stops it. */
  watchChanges(onChange: () => void): () => void;
}): NativeGraphPagesTracker {
  let disposed = false;
  // The pages with kept structure changes, as this tab knows them: a kept
  // write adds its page and a drained lane clears them, both under the
  // replay lock; a read of the outbox (on open, or after another tab
  // changed it) adds what it finds and drops what it no longer finds.
  const waiting = new Set<string>();
  // Pages made here whose making the server hasn't answered — in this tab,
  // or kept before it opened or by another tab, as a read of the outbox
  // finds them: they wait until it is made or refused, not only until a lane
  // drains, which a step listed before the page was kept could tell
  // meanwhile. What asks the server about one waits for it (pagesNotYetMade).
  const creating = new Set<string>();
  // A page's making answered by another outbox of this tab: made (or refused) for this one too.
  const answeredElsewhere = (pageId: string) => {
    if (!creating.delete(pageId)) return;
    notePageMade(pageId);
    announceWaiting();
  };
  trackersHere.add(answeredElsewhere);
  const waitingListeners = new Set<() => void>();
  const laneListeners = new Set<(event: NativeGraphLaneEvent) => void>();
  let drains = 0;
  let creationsAnswered = 0;
  let waitingRead: Promise<void> | null = null;
  let rereadTimer: ReturnType<typeof setTimeout> | null = null;
  // This tab's changes kept or sent and not yet answered, and when a page's change was last told kept (performance.now()).
  const own = createOwnGraphChangesUnanswered(), toldKeptAt = new Map<string, number>();
  // A page's graph changes the outbox kept before this tab opened, as its
  // first read of the outbox found them, until each is answered, the lane
  // drains or a read no longer finds it (another tab sent it). Kept before a
  // reload they are this tab's own: sent one by one as the server answered
  // again, a page read between two of them drew the server's state between,
  // a row trashed then brought back gone for a moment (2026-11-25).
  const keptBeforeOpening = new Map<string, string[]>();
  // This tab's graph changes kept past the store, by their IDs. A page read
  // without waiting for them drew what the server held as it answered again:
  // a line typed while neither could be had went from the screen, the caret
  // with it, until it was sent two to thirty seconds later (2026-12-13).
  const past = new Map<string, NativeGraphMutation>();
  const pastWaits = (pageId: string) => {
    for (const input of past.values()) if (input.pageId === pageId) return true;
    return false;
  };
  let openingRead = true;
  // The changes answered while that first read is under way, which it may still find.
  let answeredWhileOpening: Set<string> | null = null;
  // The data sources each graph change kept or sent and not yet answered
  // makes or changes, and its databases by their addresses, by the change:
  // what asks the server about one waits until they are answered
  // (pagesNotYetMade), a database made here being one the server doesn't
  // have till then (2026-11-14: "+ 속성 추가" opened on a database just made
  // asked for its ID property, refused with a 404; 2026-11-18: a full-page
  // database made from "/" and reloaded at once, its address asked for
  // before the outbox sent it, opened "페이지 찾지 못함" for good).
  const sourcesOfChange = new Map<string, readonly string[]>();
  const sourceChanging = (dataSourceId: string) => {
    for (const sources of sourcesOfChange.values()) if (sources.includes(dataSourceId)) return true;
    return false;
  };
  let sourceChangesAnswered = 0;
  const sourceChangeAnswered = (mutationId: string) => {
    if (!sourcesOfChange.delete(mutationId)) return false;
    sourceChangesAnswered += 1;
    return true;
  };
  const unsettle = (input: NativeGraphMutation) => {
    own.add(input);
    const sources = dataSourcesUpserted(input.operations);
    if (sources.length && !sourcesOfChange.has(input.mutationId)) sourcesOfChange.set(input.mutationId, sources);
  };
  // A change answered — taken or refused, as the lane answers it, or as its
  // writer hears — is no longer this tab's unanswered change to its page,
  // and what waits for the page's changes is told so: a read the page's room
  // asked for waits for them ("own", nativeContentGraphWriteCoordinator.ts),
  // and one made outside the page's own writes (a sidebar database's icon or
  // name, a menu's change, sendContentGraphChange) never let it go, the open
  // page following no change after it until it was opened again (2026-11-17:
  // an icon given from a favorite never reached the page's database title).
  const settle = (input: Pick<NativeGraphMutation, "mutationId" | "pageId">) => {
    answeredWhileOpening?.add(input.mutationId);
    const wentPast = past.delete(input.mutationId), went = own.remove(input);
    const before = forgetKeptBefore(input.pageId, (id) => id !== input.mutationId);
    if (sourceChangeAnswered(input.mutationId) || went || before || wentPast) announceWaiting();
  };
  const addKeptBefore = (pageId: string, mutationId: string) => {
    const kept = keptBeforeOpening.get(pageId) ?? [];
    if (kept.includes(mutationId)) return false;
    keptBeforeOpening.set(pageId, [...kept, mutationId]);
    return true;
  };
  // Keeps the page's changes kept before this tab opened that `stays`; whether any went.
  const forgetKeptBefore = (pageId: string, stays: (mutationId: string) => boolean) => {
    const kept = keptBeforeOpening.get(pageId);
    if (!kept) return false;
    const left = kept.filter(stays);
    if (left.length) keptBeforeOpening.set(pageId, left);
    else keptBeforeOpening.delete(pageId);
    return left.length !== kept.length;
  };
  const olderGraphUnsettled = (input: NativeGraphMutation) => {
    const kept = own.of(input.pageId), at = kept.indexOf(input.mutationId);
    return (at < 0 ? kept.length : at) > 0 || waiting.has(input.pageId);
  };
  const announceWaiting = () => {
    for (const listener of [...waitingListeners]) listener();
  };
  const onGraphLane = (event: NativeGraphLaneEvent) => {
    if (event.kind === "kept") toldKeptAt.set(event.pageId, performance.now());
    if (event.kind === "kept" && !waiting.has(event.pageId)) {
      waiting.add(event.pageId);
      announceWaiting();
    } else if (event.kind === "drained") {
      drains += 1;
      if (waiting.size > 0 || sourcesOfChange.size > 0 || own.pages().length > 0 || keptBeforeOpening.size > 0) {
        const since = own.drained(event.listedAt);
        keptBeforeOpening.clear();
        waiting.clear();
        sourcesOfChange.clear();
        for (const input of since) {
          unsettle(input);
          // Told kept since the lane read what it sent, one waits for the server still.
          if ((toldKeptAt.get(input.pageId) ?? -1) >= event.listedAt) waiting.add(input.pageId);
        }
        // What is kept past the store the store's lane didn't send.
        for (const input of past.values()) unsettle(input);
        announceWaiting();
      }
    } else if (event.kind === "answered") {
      settle(event);
    }
    // A page's settings refused say nothing of its making.
    if (event.kind === "made" || (event.kind === "rejected" && !event.settings)) {
      creationsAnswered += 1;
      // A page list read begun before lists it only as it read it (pagesMadeAheadOfLists.ts).
      if (event.kind === "made" || creating.has(event.pageId)) notePageMade(event.pageId);
      if (creating.delete(event.pageId)) announceWaiting();
      makingAnswered(event.pageId);
    }
    if (event.kind === "rejected") {
      tellRefused(event);
      tellRowsRefused(event);
    }
    for (const listener of [...laneListeners]) listener(event);
  };

  const readWaiting = async () => {
    for (let attempt = 0; attempt < 3 && !disposed; attempt += 1) {
      const before = new Set(waiting);
      const madeBefore = new Set(creating), storedBefore = own.stored();
      const drained = drains;
      const answered = creationsAnswered;
      const sourcesAnswered = sourceChangesAnswered;
      if (openingRead) answeredWhileOpening ??= new Set();
      const kept = await options.readKept();
      if (!kept) return;
      const pages = kept.graph;
      const made = kept.made;
      for (const { pageId } of made) pages.set(pageId, pages.get(pageId) ?? []);
      // A lane that drained, or a page made, meanwhile may have sent what was read.
      if (drains !== drained || creationsAnswered !== answered || sourceChangesAnswered !== sourcesAnswered) continue;
      let changed = false;
      // A page made here and kept before this read, no longer kept, was made by another tab.
      for (const pageId of madeBefore) {
        if (made.some((creation) => creation.pageId === pageId)) continue;
        notePageMade(pageId);
        changed = creating.delete(pageId) || changed;
      }
      for (const { pageId } of made) {
        if (!creating.has(pageId) && !makingsAnswered.has(pageId)) {
          creating.add(pageId);
          notePageMaking(pageId);
          changed = true;
        }
      }
      for (const pageId of before) {
        if (!pages.has(pageId)) changed = waiting.delete(pageId) || changed;
      }
      for (const pageId of pages.keys()) {
        if (!waiting.has(pageId)) {
          waiting.add(pageId);
          changed = true;
        }
      }
      // A change making a data source kept before this tab opened or by
      // another tab waits as one made here; one no longer kept, nor on its
      // way from here, went.
      const keptChanges = new Set<string>();
      for (const changes of kept.graph.values()) {
        for (const change of changes) {
          if (!change || typeof change !== "object") continue;
          const mutationId: unknown = Reflect.get(change, "mutationId");
          const operations: unknown = Reflect.get(change, "operations");
          if (typeof mutationId !== "string" || !Array.isArray(operations)) continue;
          keptChanges.add(mutationId);
          const sources = dataSourcesUpserted(operations);
          if (sources.length && !sourcesOfChange.has(mutationId)) {
            sourcesOfChange.set(mutationId, sources);
            changed = true;
          }
        }
      }
      // One of this tab's that was in the store before this read, and isn't in it now, another tab sent.
      for (const input of storedBefore) if (!keptChanges.has(input.mutationId) && !past.has(input.mutationId)) changed = own.remove(input) || changed;
      const onItsWay = own.ids();
      for (const mutationId of [...sourcesOfChange.keys()]) {
        if (!keptChanges.has(mutationId) && !onItsWay.has(mutationId)) changed = sourcesOfChange.delete(mutationId) || changed;
      }
      // The first read finds the changes kept before this tab opened; a later one, which went meanwhile.
      if (openingRead) {
        const answeredMeanwhile = answeredWhileOpening ?? new Set<string>();
        openingRead = false;
        answeredWhileOpening = null;
        for (const [pageId, changes] of kept.graph) {
          for (const change of changes) {
            const mutationId: unknown = change && typeof change === "object" ? Reflect.get(change, "mutationId") : undefined;
            if (typeof mutationId === "string" && !answeredMeanwhile.has(mutationId)) changed = addKeptBefore(pageId, mutationId) || changed;
          }
        }
      } else {
        for (const pageId of [...keptBeforeOpening.keys()]) changed = forgetKeptBefore(pageId, (id) => keptChanges.has(id)) || changed;
      }
      if (changed) announceWaiting();
      return;
    }
  };
  // Another tab may send what this one kept; once the outbox changes, read
  // it again while pages wait, once it stayed still a second — at the
  // latest half a minute after it first changed. Watched once someone
  // waits on the pages, so making the outbox opens nothing. Read again a
  // second after each change, a tab drawing a page of 30,000 lines just
  // reloaded read every change kept — thirty parts of a thousand lines —
  // twenty seconds to a minute at a time, its thread busy, as the tab beside
  // took them off one by one, sent: each waited for that read to end, and
  // the parts the server held stayed kept on the device two minutes
  // (2026-12-08, Chrome for Testing, CPU x4).
  let unsubscribeChanges: (() => void) | null = null;
  let changedSince: number | null = null;
  const readAgain = () => {
    if ((waiting.size === 0 && creating.size === 0 && sourcesOfChange.size === 0 && keptBeforeOpening.size === 0)
      || disposed) return;
    changedSince ??= Date.now();
    if (rereadTimer !== null) clearTimeout(rereadTimer);
    rereadTimer = setTimeout(() => {
      rereadTimer = null;
      changedSince = null;
      void readWaiting().catch(() => undefined);
    }, Math.max(0, Math.min(STILL_MS, changedSince + LATEST_READ_MS - Date.now())));
  };
  const pages: NativeGraphPagesWaiting = {
    has: (pageId) => waiting.has(pageId) || creating.has(pageId) || pastWaits(pageId),
    unanswered: (pageId) => [...own.of(pageId)],
    ownUnanswered: (pageId) => {
      const here = own.of(pageId);
      return [...(keptBeforeOpening.get(pageId) ?? []).filter((id) => !here.includes(id)), ...here];
    },
    ready: () => waitingRead ??= readWaiting().catch(() => undefined),
    subscribe(listener) {
      waitingListeners.add(listener);
      if (!disposed && !unsubscribeChanges) {
        unsubscribeChanges = options.watchChanges(readAgain);
        // What another tab sent before this one watched is read again too.
        readAgain();
      }
      return () => waitingListeners.delete(listener);
    },
  };
  const elsewhere = hearRefusedElsewhere({ answers: options.answers, onGraphLane, holds: (kind, pageId, mutationId) => (
    kind === "page_create" ? creating.has(pageId) : pages.ownUnanswered(pageId).includes(mutationId)) });
  // Told only once the outbox is the one in use (tellNotYetMade), not as it
  // is made: one made for a screen drawn and then thrown away was told too,
  // never heard its lane, and held a page made here as not yet made after
  // the lane in use had made it — the lane's next change to that page waited
  // for it with every change behind it, and the reads waiting for this tab's
  // writes with them (2026-11-14: a page made just before a reload, then 29
  // table changes kept and none sent, the title typed in a peek not saved).
  let stopTellingNotYetMade = () => {};

  return {
    pages,
    onGraphLane,
    subscribeLane(listener) {
      laneListeners.add(listener);
      return () => laneListeners.delete(listener);
    },
    unsettle,
    unansweredChanges(pageId) {
      const here = own.of(pageId);
      if ((keptBeforeOpening.get(pageId) ?? []).some((id) => !here.includes(id))) return null;
      const changes = here.map((id) => own.change(id));
      return changes.every((change): change is NativeGraphMutation => change !== undefined) ? changes : null;
    },
    pagesUnanswered: () => own.pages(),
    keptBefore(input) {
      if (!disposed && addKeptBefore(input.pageId, input.mutationId)) announceWaiting();
    },
    settle,
    inStore: ({ mutationId }) => own.inStore(mutationId),
    waitsHere: elsewhere.waitsHere,
    keptPast(input) {
      if (disposed) return;
      past.set(input.mutationId, input);
      announceWaiting();
    },
    keptPastStore: () => [...past.values()],
    pastIntoStore(input) {
      past.delete(input.mutationId);
      waiting.add(input.pageId);
      announceWaiting();
      readAgain();
    },
    olderGraphUnsettled,
    creationKept(pageId) {
      creating.add(pageId);
      notePageMaking(pageId);
      announceWaiting();
    },
    creationAnswered(pageId) {
      notePageMade(pageId);
      if (creating.delete(pageId)) announceWaiting();
    },
    forgetCreations() {
      if (creating.size || past.size) {
        for (const pageId of creating) notePageMade(pageId);
        creating.clear();
        past.clear();
        announceWaiting();
      }
    },
    tellNotYetMade() {
      stopTellingNotYetMade();
      if (disposed) return () => {};
      const stop = tellPagesNotYetMade({
        has: (pageId) => creating.has(pageId) || sourceChanging(pageId),
        hasDataSource: sourceChanging,
        ready: pages.ready,
        subscribe: pages.subscribe,
      });
      stopTellingNotYetMade = stop;
      return () => {
        stop();
        if (stopTellingNotYetMade === stop) stopTellingNotYetMade = () => {};
      };
    },
    dispose() {
      disposed = true;
      trackersHere.delete(answeredElsewhere);
      elsewhere.stop();
      // What waits for a page made here asks the outbox that follows.
      stopTellingNotYetMade();
      announceWaiting();
      unsubscribeChanges?.();
      if (rereadTimer !== null) clearTimeout(rereadTimer);
      waitingListeners.clear();
      laneListeners.clear();
    },
  };
}
