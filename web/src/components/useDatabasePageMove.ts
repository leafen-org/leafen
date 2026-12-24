import { useMemo, useRef, type Dispatch, type SetStateAction } from "react";
import type { GraphRow } from "@/contentGraph";
import { api } from "@/api";
import { movePageIntoDatabase } from "@/databaseRowPageApi";
import { commitNativePageMetadata, keepAndSendPageMetadata } from "@/lib/nativePageMetadata";
import { createDatabaseRowPageService, type DatabaseRowMoveDestination } from "@/lib/databaseRowPageService";
import { newId } from "@/lib/ids";
import { holdPageThroughMove } from "@/lib/pageBecomingRow";
import { useOpenPageGraphStore, type PageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsMoved } from "@/lib/rowsMovedAtPress";
import { holdRowsGone, rowsDrawn } from "@/lib/rowsShownAtPress";
import type { Bootstrap, Page, Session } from "@/types";
import { moveRowPagesAsking } from "./database/rowPagesMove";
import type { MoveToDialogRow } from "./useRowPagesMoved";
import { appendMovePosition } from "./pageMoveDialogModel";
import { useProductPages } from "./product/productPagesContext";

/**
 * A database's page moved from a place that doesn't say it is one — a wiki's
 * page in the sidebar, the page's own top bar or menu — goes a database page's
 * way: the values its place can't keep are asked about, and it comes out as a
 * page or goes into another database, as the favorite row's menu moves it. A
 * page's move doesn't find a database page (2026-11-09: a wiki's first page
 * moved out of it answered "page not found"). Under its own wiki's page or
 * another page of its wiki, it stays in the wiki, last under that page, as
 * another page of its wiki, it stays in the wiki, last under that page,
 * and "실행 취소" puts it back where it was.
 * from the wiki until the list is read again — and back where it was when it
 * stays (a press answers on the next frame); gone
 * from the wiki, it leaves the open page's view of the wiki at the press too.
 * Its notice's "실행 취소" shows it back where it was at the press, in the
 * sidebar and the wiki's views, until the server put it back.
 */
export function useDatabasePageMove(
  session: Session, page: Page | undefined, given: MoveToDialogRow | undefined, pagesById: Readonly<Record<string, Page>> = {},
) {
  const service = useMemo(() => createDatabaseRowPageService(session, () => {}), [session]);
  const databasePage = !given && page && isWikiPage(page) ? page : undefined;
  const pagesRef = useRef(pagesById);
  pagesRef.current = pagesById;
  // The sidebar and the page's path read the wiki again for where it went.
  const productPages = useProductPages();
  const refreshPages = productPages?.refreshPages, setData = productPages?.setData, outbox = productPages?.mutationOutbox;
  const store = useOpenPageGraphStore();
  return useMemo<MoveToDialogRow | undefined>(() => {
    const page = databasePage;
    if (given || !page) return given;
    const withinWiki = (target: DatabaseRowMoveDestination) => target.kind === "page" && target.id !== page.id
      && (target.id === page.wikiRootId || pagesRef.current[target.id]?.wikiRootId === page.wikiRootId);
    // The database it came from and its place there, read when it moves, and
    // where it was listed and drawn at the press, for "실행 취소".
    let source = "", position: string | undefined, listedBefore: Page | undefined, drawn: readonly GraphRow[] = [];
    // The press's hold, let go or taken back; and its move, which its way back waits for: the server says where it came from.
    let letGo: (refused?: boolean) => void = () => undefined, going: Promise<unknown> = Promise.resolve();
    // Out of the database or the wiki's place it went to, back where it was.
    // Moved within its wiki, it is a change of its place kept and sent as its
    // menu's changes are (keepAndSendPageMetadata, by the wiki's route).
    // The list read after it, which fails without the server, is no failure of the move kept: offline it still
    // stands moved, said so, and goes once the server answers.
    const placeInWiki = (change: { parentId: string; position?: number }) => keepAndSendPageMetadata(session, outbox, page, change);
    const listAgain = () => Promise.resolve(refreshPages?.()).catch(() => undefined);
    const putBack = async (target: DatabaseRowMoveDestination) => {
      if (withinWiki(target)) {
        await placeInWiki({ parentId: page.parentId ?? page.wikiRootId ?? "", position: page.position });
        await listAgain();
        return;
      }
      if (!source) return;
      if (target.kind === "page") {
        await movePageIntoDatabase(session, page.id, { requestId: newId(), dataSourceId: source, ...(position ? { position } : {}) }, new AbortController().signal);
        return;
      }
      await service.refresh(page.id);
      await service.move(page.id, { kind: "database", id: source, position }, [], { step: { from: target.id, back: true } });
    };
    const leave = (target: DatabaseRowMoveDestination) => {
      const listed = pagesRef.current[page.id];
      listedBefore = listed;
      drawn = withinWiki(target) ? [] : rowsDrawn(store, [page.id]);
      const shown = listed && withinWiki(target) ? { ...listed, parentId: target.id, position: appendMovePosition({ ...pagesRef.current }, target.id, page.id) } : null;
      const gone = withinWiki(target) ? () => undefined : target.kind === "database" && target.id ? holdRowsMoved(store, drawn, target.id) : holdRowsGone(store, drawn);
      // Into another database, the open one is drawn till it is its row there (pageBecomingRow.ts).
      const turned = target.kind === "database" ? holdPageThroughMove(session, [page.id]) : () => undefined;
      if (setData && listed) {
        setData((current) => ({ ...current, pages: shown
          ? current.pages.map((item) => item.id === page.id ? shown : item) : current.pages.filter(({ id }) => id !== page.id) }));
      }
      letGo = (refused = false) => {
        gone(refused);
        if (refused && setData && listed) setData((current) => ({ ...current, pages: [...current.pages.filter(({ id }) => id !== page.id), listed] }));
        turned(refused);
      };
    };
    const go: MoveToDialogRow["move"] = async (target, ask, again) => {
      if (withinWiki(target)) {
        await placeInWiki({ parentId: target.id });
        await listAgain();
        return { count: 1 };
      }
      const held = (await service.refresh(page.id))?.row;
      [source, position] = [held?.dataSourceId ?? "", held?.position];
      const step = again && source ? { from: source, back: false } : undefined;
      const { moved, refused } = await moveRowPagesAsking([page.id], { ask, send: (rowId, accepted) => service.move(rowId, target, accepted, { step }),
        preview: (rowId) => service.previewMove(rowId, target), waiting: () => letGo(true), going: () => leave(target) });
      if (refused) throw refused;
      await listAgain();
      return { count: moved.length };
    };
    return {
      page,
      leave: (target) => {
        leave(target);
        return (refused) => letGo(refused);
      },
      move: (target, ask, again) => {
        const moving = go(target, ask, again);
        going = moving;
        return moving;
      },
      undo: async (target: DatabaseRowMoveDestination) => {
        const listed = listedBefore, back = holdRowsGone(store, drawn, true);
        if (setData && listed) setData((current) => ({ ...current, pages: [...current.pages.filter(({ id }) => id !== page.id), listed] }));
        try {
          await going.catch(() => undefined);
          await putBack(target);
          back();
        } catch (error) {
          back(true);
          await listAgain();
          throw error;
        }
      },
    };
  }, [databasePage, given, outbox, refreshPages, service, session, setData, store]);
}

/**
 * Whether a page is one of a wiki's: every page in a wiki's tree is its
 * database's page, and names the wiki's page it is under (bootstrap's wiki
 * metadata); the wiki's own page is a page.
 */
function isWikiPage(page: Page) {
  return Boolean(page.wikiRootId && page.wikiRootId !== page.id);
}

/**
 * Puts a page moved into a database back where it was, for its notice's
 * "실행 취소": out of the database as a page under the page
 * it was under, or at the top of its place, then in its old place there.
 */
export async function putPageBackFromDatabase(session: Session, before: Page) {
  await createDatabaseRowPageService(session, () => {}).move(before.id,
    before.parentId ? { kind: "page", id: before.parentId } : { kind: "page", id: "", teamspaceId: before.teamspaceId ?? "" });
  const current = await api.readPage(session, before.id);
  return (await commitNativePageMetadata(session, current, {
    parentId: before.parentId, teamspaceId: before.teamspaceId ?? "", position: before.position,
  })).page;
}

/**
 * putPageBackFromDatabase shown at the press (a
 * press answers on the next frame — the sidebar and the database's views
 * changed once the server had put it back): the page, with the pages
 * `listed` under it, is back in the sidebar where it was, edited now, as the
 * server writes it and — a section listing by last edit shows it first,
 * as it does once read again — and its row leaves the databases the open
 * page and the sidebar draw, until the server put it back; refused, it is a
 * row again and gone from the sidebar.
 */
export async function putPageBackShown(input: {
  session: Session; before: Page; listed: readonly Page[]; store: PageGraphStore | null;
  setData?: Dispatch<SetStateAction<Bootstrap>>;
}) {
  const { session, before, store, setData } = input;
  const edited = new Date().toISOString();
  const listed = input.listed.map((page) => page.id === before.id ? { ...page, updatedAt: edited } : page);
  const ids = new Set(listed.map(({ id }) => id));
  const gone = holdRowsGone(store, rowsDrawn(store, [before.id]));
  setData?.((current) => ({ ...current, pages: [...current.pages.filter(({ id }) => !ids.has(id)), ...listed] }));
  try {
    const page = await putPageBackFromDatabase(session, before);
    gone();
    return page;
  } catch (error) {
    gone(true);
    setData?.((current) => ({ ...current, pages: current.pages.filter(({ id }) => !ids.has(id)) }));
    throw error;
  }
}
