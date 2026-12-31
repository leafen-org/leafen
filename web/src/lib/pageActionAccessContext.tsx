import { createContext, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import type { Page, Session } from "@/types";
import { createPageActionAccess, holdsFullAccess, type PageActionAccessReader } from "./pageActionAccess";
import { forgetPlaceChanges } from "./pageAccessPlaceChanges";
import { pageBusyNoticeKey } from "./pageBusy";
import { movesFromPage } from "./pageReaderChrome";

const PageActionAccessContext = createContext<PageActionAccessReader | null>(null);

const noSubscribe = () => () => {};

/**
 * Whether the person has the page's full access, read while they edit it
 * (`edits`): as its read answers once it has; until then — not read yet, or
 * read again after its place changed (the reader's forget) — and where no
 * account's access owner is, a screen outside the product, as their edit, so
 * a read not answered dims nothing (holdsFullAccess).
 */
export function usePageFullAccess(pageId: string, edits: boolean): boolean {
  const access = useContext(PageActionAccessContext);
  const holds = useSyncExternalStore(access?.subscribe ?? noSubscribe, () => (access ? holdsFullAccess(access, pageId, edits) : edits), () => edits);
  usePageAccessRead(access, pageId, edits);
  return holds;
}

/**
 * Reads the page's access while active: again for each new snapshot, and
 * again once what was read of it is forgotten (the reader's forget).
 */
function usePageAccessRead(access: PageActionAccessReader | null, pageId: string, active: boolean) {
  const snapshot = useSyncExternalStore(access?.subscribe ?? noSubscribe, () => access?.snapshot() ?? 0, () => 0);
  const forgotten = useSyncExternalStore(access?.subscribe ?? noSubscribe, () => (access && pageId ? access.forgotten(pageId) : 0), () => 0);
  useEffect(() => {
    if (active && access && pageId) void access.read(pageId).catch(() => undefined);
  }, [access, active, pageId, snapshot, forgotten]);
}

/**
 * Whether the person may edit the page, read while active; null where no
 * account's access owner is (a screen outside the product).
 */
export function usePageEditAccess(pageId: string, active: boolean): boolean | null {
  const access = useContext(PageActionAccessContext);
  const edits = useSyncExternalStore(access?.subscribe ?? noSubscribe, () => Boolean(pageId) && (access?.canEdit(pageId) ?? false), () => false);
  usePageAccessRead(access, pageId, active);
  return access ? edits : null;
}

/**
 * Whether the person may comment on the page, read while active; null where
 * no account's access owner is (a screen outside the product).
 */
export function usePageCommentAccess(pageId: string, active: boolean): boolean | null {
  const access = useContext(PageActionAccessContext);
  const comments = useSyncExternalStore(access?.subscribe ?? noSubscribe, () => Boolean(pageId) && (access?.canComment(pageId) ?? false), () => false);
  usePageAccessRead(access, pageId, active);
  return access ? comments : null;
}

/**
 * Whether a guest's page menu offers what changes the page above: one who
 * edits the page above has "복제", which copies the page beside it, and
 * "휴지통으로 이동"; where they only read the page above, or the page tops
 * what is shared with them, "복제" is gone and "휴지통으로 이동" dimmed (the
 * server's page_metadata_guest.go and page_duplication_guest.go refuse the
 * same). True for a member, whose page alone decides.
 */
export function useGuestEditsPageAbove(parentId: string | null | undefined, guest: boolean): boolean {
  const above = guest ? parentId ?? "" : "";
  const editable = usePageEditAccess(above, above !== "");
  return !guest || (above !== "" && editable === true);
}

/**
 * Whether the page may leave where it is — the page it is in, or the
 * teamspace it tops — for elsewhere or for the trash, as its own access read
 * says: not when that isn't the person's to edit: "옮기기" and "휴지통으로 이동" are dimmed then, for anyone
 * (the server's page_move_access.go refuses the same). Until
 * that read is answered nothing is dimmed; outside the product, nothing is.
 */
export function usePageLeavesAbove(pageId: string): boolean {
  const access = useContext(PageActionAccessContext);
  return useSyncExternalStore(access?.subscribe ?? noSubscribe, () => !(access && pageId && access.knows(pageId) && access.aboveClosed(pageId)), () => true);
}

export function pageActionHintKey(canEdit: boolean, favoritesList = false) {
  if (!canEdit) return "openActions";
  return favoritesList ? "favoriteActionsTitle" : "actionsTitle";
}

export function PageActionAccessProvider({ session, revision, pages, children }: {
  session: Session;
  revision: number;
  /** The reader's pages, whose places — the trash among them — their access follows. */
  pages: readonly Page[];
  children: ReactNode;
}) {
  const access = useMemo(() => createPageActionAccess(session), [session]);
  useLayoutEffect(() => {
    access.activate();
    return () => access.cancel();
  }, [access]);
  const readAt = useRef(revision);
  useLayoutEffect(() => {
    if (readAt.current === revision) return;
    readAt.current = revision;
    access.invalidate();
  }, [access, revision]);
  // A restore, a trash or a move changes no snapshot; the list tells it
  // (pageAccessPlaceChanges.ts), after the change is drawn.
  const listBefore = useRef<readonly Page[] | null>(null);
  const settling = useMemo(() => new Map<string, number>(), [access]);
  useEffect(() => {
    forgetPlaceChanges(access, pages, listBefore.current, settling);
    listBefore.current = pages;
  }, [access, pages, settling]);
  return <PageActionAccessContext.Provider value={access}>{children}</PageActionAccessContext.Provider>;
}

/** What holds the page's changes back for now, as its access read named it; empty if nothing. */
export function usePageHeldBy(pageId: string): string {
  const access = useContext(PageActionAccessContext);
  return useSyncExternalStore(access?.subscribe ?? noSubscribe, () => access?.busy(pageId) ?? "");
}

/**
 * Why what takes a page's full access is closed on it, one rule for every
 * place that says so: what holds the page for now, which closes it to its
 * owner too, or else `words`, the access it takes. A page whose database is
 * being taken back (pageBusyDatabaseMovingBack) is edited meanwhile, and its
 * "옮기기" told its owner it takes the full access they have.
 */
export function useFullAccessReason(pageId: string, words: string): string {
  const { t } = useTranslation();
  return fullAccessReason(t, usePageHeldBy(pageId), words);
}

/** The same outside a component's drawing, `held` what holds the page for now (the reader's `busy`). */
export function fullAccessReason(t: TFunction, held: string, words: string): string {
  return held ? t(pageBusyNoticeKey(held)) : words;
}

export function usePageActionAccessReader() {
  const access = useContext(PageActionAccessContext);
  if (!access) throw new Error("Page actions require their current account's access owner.");
  return access;
}

/** The account's page access, or null on a screen outside the product. */
export function useOptionalPageActionAccessReader() {
  return useContext(PageActionAccessContext);
}

export function usePageActionAccess(pageId: string, active = false) {
  const access = usePageActionAccessReader();
  const [approached, setApproached] = useState(false);
  const canEdit = useSyncExternalStore(access.subscribe, () => access.canEdit(pageId), () => false);
  const canComment = useSyncExternalStore(access.subscribe, () => access.canComment(pageId), () => false);
  const canManage = useSyncExternalStore(access.subscribe, () => access.canManage(pageId), () => false);
  const known = useSyncExternalStore(access.subscribe, () => access.knows(pageId), () => false);
  // Only a reader that reads the page's access (active, or approached) reads
  // it again for a new snapshot, so only such a reader draws again for one:
  // a sidebar's other rows stay as they are.
  const reads = active || approached;
  const snapshot = useSyncExternalStore(access.subscribe, () => (reads ? access.snapshot() : -1), () => 0);
  // And again once what was read of it is forgotten (the reader's forget).
  const forgotten = useSyncExternalStore(access.subscribe, () => (reads ? access.forgotten(pageId) : 0), () => 0);
  useEffect(() => {
    if (active || approached) void access.read(pageId).catch(() => undefined);
  }, [active, approached, access, pageId, snapshot, forgotten]);
  return {
    canEdit,
    canComment,
    canManage,
    known,
    approach() {
      setApproached(true);
      // Failed reads may be tried again when the person returns to the row.
      void access.read(pageId).catch(() => undefined);
    },
  };
}

/** The longest a menu waits unseen for the access its rows follow, from its
 * opening: it still answers its press within the press's 150 ms, a frame left
 * to draw it (a press answers on the next frame).
 * Over a 100 ms round trip an access read takes some 240 ms, so there it shows
 * what it has by then and grows as the answer comes (2026-11-21, NAS
 * condition, CPU ×2: a sidebar row right-pressed as the pointer came to it
 * showed its four rows at 136 ms, its ten at 245, where it showed them at 98
 * and 237 without the wait); a server near at hand answers within it. */
export const ACCESS_HOLD_MS = 120;

/**
 * Whether a menu whose rows follow the person's access, opened before that
 * access is read, waits unseen for it, so it is first drawn with the rows it
 * keeps, whole and in its place, rather than growing under the pointer (a
 * sidebar row right-pressed the moment the pointer came to it once drew
 * four rows over the point, then grew to its ten a frame or two later, its
 * top jumping from 443 to 182). `opening`
 * names the opening, null while closed; it waits while `waiting`, until
 * what it waits for comes, `read` settles, or ACCESS_HOLD_MS pass from the
 * opening's first drawing. What it shows then grows as the rest comes,
 * placed again in that task (popoverPlaceAgain.ts).
 */
export function useAccessHold(opening: string | null, waiting: boolean, read?: () => Promise<unknown>): boolean {
  const [released, setReleased] = useState<string | null>(null);
  const readRef = useRef(read);
  readRef.current = read;
  // When this opening was first drawn, which its wait counts from.
  const opened = useRef<{ opening: string | null; at: number }>({ opening: null, at: 0 });
  if (opened.current.opening !== opening) opened.current = { opening, at: performance.now() };
  const holds = opening !== null && waiting && released !== opening;
  useEffect(() => {
    if (!holds || opening === null) return undefined;
    let live = true;
    const release = () => { if (live) setReleased(opening); };
    const timer = window.setTimeout(release, Math.max(0, ACCESS_HOLD_MS - (performance.now() - opened.current.at)));
    void readRef.current?.().then(release, release);
    return () => { live = false; window.clearTimeout(timer); };
  }, [holds, opening]);
  useEffect(() => { if (opening === null) setReleased(null); }, [opening]);
  return holds;
}

/** How a held menu stands: placed as it is, unseen and out of the pointer's way (useAccessHold). */
export const accessHeldStyle = { opacity: 0, pointerEvents: "none" } as const;

/**
 * useAccessHold for a menu, or a window opened by its key, that follows the
 * page's access, while it is open (`pageId` given). Drawn once, it stands: an
 * access forgotten while it is open (forget: the page moved elsewhere
 * meanwhile) is read again with it in its place, as was typed in it.
 */
export function usePageAccessHold(pageId: string | undefined): boolean {
  const access = useContext(PageActionAccessContext), drawn = useRef<string | undefined>(undefined);
  const unknown = useSyncExternalStore(access?.subscribe ?? noSubscribe, () => Boolean(access && pageId && !access.knows(pageId)), () => false);
  const holds = useAccessHold(pageId ?? null, unknown && drawn.current !== pageId, () => (access && pageId ? access.read(pageId) : Promise.resolve()));
  useEffect(() => { drawn.current = holds ? undefined : pageId; }, [holds, pageId]);
  useEffect(() => { if (unknown && pageId) void access?.read(pageId).catch(() => undefined); }, [access, unknown, pageId]);
  return holds;
}

/**
 * Whether the person surely can't edit a page: its access was read and says
 * so. The pages asked about are read, once each for every reader of them;
 * a page not read yet counts as one they may edit until its answer comes.
 * Outside the product (no access owner) nothing is refused. A page held by
 * a move of blocks under way (busy "moving") is not refused: blocks sent
 * there take their turn after it (the server's block move), where it was
 * dimmed and Enter on it chose nothing (2026-11-30: another tab's move into
 * "Target place" under way, "페이지 위치:" closed without moving the line).
 */
export function usePageEditRefused(readPageIds: readonly string[]): (pageId: string) => boolean {
  return usePageAccessRefused(readPageIds, editRefused);
}

/**
 * Whether the person surely can't move a page, or blocks out of it to
 * another page: its access was read and gives no full access
 * (movesFromPage). The pages are read as usePageEditRefused reads them; one
 * not read yet may move until its answer comes, so no row dims for a moment.
 */
export function usePageMoveRefused(readPageIds: readonly string[]): (pageId: string) => boolean {
  return usePageAccessRefused(readPageIds, moveRefused);
}

/** usePageEditRefused's answer for one page, asked as a key is pressed, of what was read. */
export function pageEditRefused(access: PageActionAccessReader, pageId: string): boolean {
  return access.knows(pageId) && editRefused(access, pageId);
}

const editRefused = (access: PageActionAccessReader, pageId: string) => !access.canEdit(pageId) && access.busy(pageId) !== "moving";
const moveRefused = (access: PageActionAccessReader, pageId: string) => !movesFromPage(access.canManage(pageId));

function usePageAccessRefused(readPageIds: readonly string[], refused: (access: PageActionAccessReader, pageId: string) => boolean) {
  const access = useContext(PageActionAccessContext);
  const version = useSyncExternalStore(access?.subscribe ?? noSubscribe, () => access?.snapshot() ?? 0, () => 0);
  // Each answer that comes in gives a new judge, which those who use it draw again with.
  const [answers, redraw] = useState(0);
  useEffect(() => access?.subscribe(() => redraw((count) => count + 1)), [access]);
  const key = readPageIds.join(" ");
  useEffect(() => {
    if (!access) return;
    for (const pageId of key.split(" ")) if (pageId) void access.read(pageId).catch(() => undefined);
  }, [access, key, version]);
  // eslint-disable-next-line react-hooks/exhaustive-deps -- a new answer is a new judge
  return useMemo(() => (pageId: string) => Boolean(access?.knows(pageId) && refused(access, pageId)), [access, answers, version, refused]);
}
