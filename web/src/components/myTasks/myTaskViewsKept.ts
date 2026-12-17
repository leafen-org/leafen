import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { GraphView } from "@/contentGraph";
import { readMyTaskViews, saveMyTaskViews } from "@/databaseToolbarConfigApi";
import { databaseToolbarConfigErrorCodes } from "@/databaseToolbarConfigWire.generated";
import { errorField } from "@/lib/errorField";
import { formFavoritesChanged } from "@/lib/formFavorites";
import { keepRowPageReads, readKeptRowPage } from "@/lib/keptRowPage";
import { graphWriteWaitsForServer } from "@/lib/nativePageMutationFailure";
import { retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import type { Session } from "@/types";
import { mergeMyTaskViews, sameMyTaskViews, withPageKept, withPageSaid } from "./myTaskViewsMerge";

/**
 * A person's views of "내 작업" in a workspace, as every screen that shows
 * them has them — its page, Home's widget: shown at once as changed, and
 * saved one after another over the list as it was read. The server keeps the
 * list whole, so a list never read, or changed elsewhere since it was read,
 * is never saved over: what is changed meanwhile is held, the list read, and
 * the change laid on it (myTaskViewsMerge.ts). A read that fails is no
 * answer: until one comes the view a new person has shows, said to be in
 * their place (`failed`), and the list is read again as the server may
 * answer (2026-12-13: a star pressed over that view, the read having failed,
 * took the place of five views, their order and the cover, unsaid).
 * The list as last read or saved is kept on this device too, and shows until
 * the server's comes; with none kept nothing shows in its place meanwhile
 * (`waiting`): the new person's view drawn first, opened "내 작업" showed
 * another view's rows for a quarter of a second, then the person's own.
 */
export interface MyTaskViewsKept {
  /** The views as they show now. */
  views(): readonly GraphView[];
  /** Shows the views changed, and saves them; settles once they are kept, or fails as they can't be now — one the server refuses is put back. */
  save(next: readonly GraphView[]): Promise<void>;
  /** Reads the views again, then saves what waited for them. */
  read(): Promise<void>;
}

interface Shown {
  failed: boolean;
  /** Whether the list was read: until then this device's copy, or the view a new person has, stands in its place. */
  known: boolean;
  /** Whether neither the list nor a copy of it has come yet, nor the read failed: the views are no one's to draw. */
  waiting: boolean;
  views: readonly GraphView[];
}

interface Kept extends MyTaskViewsKept {
  open(session: Session, firstView: GraphView): () => void;
  shown(): Shown;
  subscribe(listener: () => void): () => void;
}

// How many times a list changed elsewhere as it was being saved is read again before the save is given up.
const MAX_READS_AGAIN = 5;

type ViewsAnswer = Awaited<ReturnType<typeof readMyTaskViews<GraphView>>>;
const keyOf = (session: Session, workspaceId: string) => `${session.user.id}\u0000${workspaceId}`;
// Where this device keeps them, among the reads pages are kept by (lib/keptRowPage.ts).
const copyOf = (workspaceId: string) => `my-tasks:${workspaceId}`;

// Read with the tasks they show, the screen opening on both at once (readMyTaskViewsAhead).
const ahead = new Map<string, { answer: Promise<ViewsAnswer>; at: number }>();
const AHEAD_MS = 30_000;

/** Reads a person's views while their tasks are read, for the screen that draws them once those are in. */
export function readMyTaskViewsAhead(session: Session, workspaceId: string): void {
  const key = keyOf(session, workspaceId);
  if (keptViews.get(key)?.shown().known) return;
  const asked = { answer: readMyTaskViews<GraphView>(session, workspaceId), at: Date.now() };
  ahead.set(key, asked);
  asked.answer.catch(() => { if (ahead.get(key) === asked) ahead.delete(key); });
}

const starred = (views: readonly GraphView[]) => views[0]?.config.myTasksFavorite === true;

function createMyTaskViewsKept(workspaceId: string, asShown: (view: GraphView) => GraphView, opened: Session, startsWith: GraphView): Kept {
  const listeners = new Set<() => void>();
  let session = opened;
  // The list what shows was made over: the one the server keeps as last read or saved, the new person's view until it was read.
  let base: readonly GraphView[] = [startsWith];
  let shown: Shown = { failed: false, known: false, waiting: true, views: base };
  let revision: number | undefined;
  let read = false;
  // Whether `base` is this device's copy of the list, which what is changed here is made over as over the list itself.
  let copied = false;
  let reading: Promise<void> | null = null;
  let saving: Promise<void> | null = null;
  let stopRetry: (() => void) | undefined;
  let open = 0;
  const readTries = triesInRow();

  const show = (next: Partial<Shown>) => {
    const views = next.views && !sameMyTaskViews(next.views, shown.views) ? next.views : shown.views;
    const failed = next.failed ?? shown.failed, known = next.known ?? shown.known, waiting = next.waiting ?? shown.waiting;
    if (views === shown.views && failed === shown.failed && known === shown.known && waiting === shown.waiting) return;
    shown = { failed, known, waiting, views };
    for (const listener of [...listeners]) listener();
  };
  const keepCopy = () => keepRowPageReads(session, copyOf(workspaceId), { taskViews: base });
  const showCopy = async () => {
    const views = (await readKeptRowPage(session, copyOf(workspaceId)))?.taskViews?.map(asShown);
    if (!views?.length || read || copied || !sameMyTaskViews(base, shown.views)) return;
    copied = true;
    base = views;
    show({ views, waiting: false, failed: false });
  };
  // Tried again as the server may answer, while a screen shows them.
  const again = () => {
    stopRetry?.();
    stopRetry = open > 0 ? retryWhenServerMayAnswer(() => void readAndSave().catch(() => undefined), readTries) : undefined;
  };
  // `anew`: refused as changed elsewhere, the list is taken as read whatever was known.
  const readNow = async (anew = false) => {
    let answer: ViewsAnswer;
    const key = keyOf(session, workspaceId), asked = ahead.get(key);
    ahead.delete(key);
    try {
      answer = await (asked && Date.now() - asked.at < AHEAD_MS ? asked.answer : readMyTaskViews<GraphView>(session, workspaceId));
    } catch (error) {
      if (!read) show({ failed: !copied, waiting: false });
      again();
      throw error;
    }
    stopRetry?.();
    stopRetry = undefined;
    // An answer to a read asked before the last save tells of the list as it was before it.
    if (!anew && read && answer.revision !== undefined && revision !== undefined && answer.revision <= revision) return show({ failed: false });
    const theirs = answer.views.map(asShown);
    let views = shown.views;
    if (theirs.length) {
      views = mergeMyTaskViews(base, views, theirs, !read && !copied);
      base = theirs;
    } else if (copied && !read) {
      // The server keeps none: the copy here gives way to the view a new person has, what was changed over it staying.
      if (sameMyTaskViews(base, views)) views = [startsWith];
      base = [startsWith];
    }
    revision = answer.revision;
    read = true;
    show({ failed: false, known: true, waiting: false, views });
    if (theirs.length) keepCopy();
  };
  const readList = (): Promise<void> => reading ??= readNow().finally(() => { reading = null; });
  const saveWaiting = (): Promise<void> => saving ??= (async () => {
    for (let readAgain = 0; ;) {
      if (!read) await readList();
      if (sameMyTaskViews(base, shown.views)) return;
      const sent = shown.views;
      try {
        ({ revision } = await saveMyTaskViews(session, workspaceId, withPageSaid(base, sent), revision) ?? {});
        const starChanged = starred(sent) !== starred(base);
        base = sent;
        keepCopy();
        // The sidebar's favorites read the star from the server.
        if (starChanged) formFavoritesChanged();
      } catch (error) {
        if (errorField(error, "code") === databaseToolbarConfigErrorCodes.revisionChanged && (readAgain += 1) <= MAX_READS_AGAIN) {
          await readNow(true);
          continue;
        }
        // Not answered, it waits here and goes as the server answers; refused, it goes back to what is kept.
        if (graphWriteWaitsForServer(error)) again();
        else show({ views: base });
        throw error;
      }
    }
  })().finally(() => { saving = null; });
  const readAndSave = () => readList().then(saveWaiting);

  return {
    views: () => shown.views,
    shown: () => shown,
    save(next) {
      show({ views: withPageKept(shown.views, next) });
      // One on its way saves what shows as it ends; what changed after its last look goes after it.
      return saving ? saving.catch(() => undefined).then(saveWaiting) : saveWaiting();
    },
    read() {
      show({ failed: false });
      return readAndSave();
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    open(current, firstView) {
      session = current;
      open += 1;
      // Nothing read nor changed yet, the new person's view is named in the language now.
      if (!read && !copied && sameMyTaskViews(base, shown.views)) {
        base = [firstView];
        show({ views: base });
        void showCopy();
      }
      void readAndSave().catch(() => undefined);
      return () => {
        open -= 1;
        if (open > 0) return;
        stopRetry?.();
        stopRetry = undefined;
      };
    },
  };
}

// Each person's in each workspace, kept through the visit: a screen opened again shows them at once as last known, and what waits is saved still.
const keptViews = new Map<string, Kept>();

/** The person's views of "내 작업" in the workspace as they are kept and show (MyTaskViewsKept), read as the screen opens. */
export function useMyTaskViews({ session, workspaceId, firstView, asShown }: {
  session: Session; workspaceId: string;
  /** The one view a person with none saved has. */
  firstView: GraphView;
  /** A view as read, made as this version shows one. */
  asShown(view: GraphView): GraphView;
}): Shown & { kept: MyTaskViewsKept } {
  const key = keyOf(session, workspaceId);
  const kept = useMemo(() => {
    const known = keptViews.get(key);
    if (known) return known;
    const made = createMyTaskViewsKept(workspaceId, asShown, session, firstView);
    keptViews.set(key, made);
    return made;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- one for the person and the workspace; how a view shows depends on them alone
  }, [key]);
  // eslint-disable-next-line react-hooks/exhaustive-deps -- read as the screen opens, not as its words change
  useEffect(() => kept.open(session, firstView), [kept, session]);
  const shown = useSyncExternalStore(kept.subscribe, kept.shown);
  return { ...shown, kept };
}
