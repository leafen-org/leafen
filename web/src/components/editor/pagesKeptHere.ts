import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, type Dispatch, type SetStateAction } from "react";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { dimmedRowTip, type DimmedRowTip } from "@/lib/dimmedRowTips";
import { useOptionalPageActionAccessReader, pageEditRefused, usePageEditRefused } from "@/lib/pageActionAccessContext";
import { pageKeptWords } from "@/lib/pagesKeptFromTrash";
import type { useOptionalProductToast } from "@/lib/productToast";
import type { Page } from "@/types";
import { blocksById, keepChoicePlaces } from "./blockOccurrences";
import { removedPages } from "./databaseBlockRemoval";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { childPageBlockPageId } from "./pageBlock";

/**
 * A page's block goes to the trash, or turns into something else, with its
 * page, which takes leave to edit that page and not only the one around it
 * (the server's child_page_change_refusal.go refuses the same). A page the
 * person surely may only view, by its access as read, keeps its block: its
 * line's menu has only what changes nothing, with the reason under it, and
 * the keys that would take it — Delete, ⌘X, a turn — change nothing and say
 * why. Several blocks chosen leave its line out (useKeptLinesLeft), so that
 * what is done to them goes to the others; one inside a chosen block is not
 * a line of its own there: that block's trash is dimmed with the reason, and
 * its keys say it. One not read yet goes, and the server's refusal brings it
 * back and says the same (lib/pagesKeptFromTrash.ts).
 */
type Holder = Pick<NativeEditorGraphAdapter, "graph" | "moveContext" | "readOnly">;

// More pages than this among the chosen blocks aren't read ahead: the server answers for them.
const READ_AHEAD = 20;

const holdsPages = (graph: Pick<ContentGraph, "blocks">) => graph.blocks.some((block) => block.type === "child_page" || block.type === "child_database");

function pagesTaken({ graph, moveContext, readOnly }: Holder, ids: readonly string[]): Page[] {
  return readOnly || !moveContext || ids.length === 0 || !holdsPages(graph) ? [] : removedPages(graph, ids, moveContext.pages);
}

/**
 * For the keys over chosen blocks: whether what they do would take a page
 * the person surely can't edit, said as it is refused. The chosen blocks'
 * pages are read as they are chosen.
 */
export function usePagesKept(adapter: Holder, chosen: ReadonlySet<string>, toast: ReturnType<typeof useOptionalProductToast>) {
  const access = useOptionalPageActionAccessReader();
  const latest = useRef({ adapter, toast });
  latest.current = { adapter, toast };
  useEffect(() => {
    if (!access || chosen.size === 0) return;
    for (const page of pagesTaken(latest.current.adapter, [...chosen]).slice(0, READ_AHEAD)) void access.read(page.id).catch(() => undefined);
  }, [access, chosen]);
  return useCallback((ids: readonly string[]) => {
    const { adapter: now, toast: notices } = latest.current;
    if (!access || !pagesTaken(now, ids).some((page) => pageEditRefused(access, page.id))) return false;
    notices?.notify(pageKeptWords(ids.length === 1), "error");
    return true;
  }, [access]);
}

// The choice a page's line was left out of, by the choice left, and where its blocks stood then.
const leftFrom = new WeakMap<ReadonlySet<string>, { chosen: ReadonlySet<string>; places: string }>();

function placesOf(blocks: readonly GraphBlock[], chosen: ReadonlySet<string>) {
  const byId = blocksById(blocks);
  return [...chosen].map((id) => `${id} ${byId.get(id)?.parentId ?? ""} ${byId.get(id)?.position ?? ""}`).join("\n");
}

/**
 * A choice of blocks with the lines left out of it, for what goes on from its ends: ⇧↑ ⇧↓ stretching it past one.
 * Moved since, the blocks chosen have left those lines behind.
 */
export function choiceWithKeptLines<T extends ReadonlySet<string>>(chosen: T, blocks: readonly GraphBlock[]): T {
  const from = leftFrom.get(chosen);
  return from && from.places === placesOf(blocks, from.chosen) ? from.chosen as T : chosen;
}

/**
 * Leaves the lines of pages the person surely can't edit out of several
 * chosen blocks, at once where the pages' access is read and else as the
 * answer comes (usePagesKept reads the chosen ones'). One chosen alone
 * stays, and so do several with nothing else among them.
 */
export function useKeptLinesLeft(adapter: Holder, chosen: ReadonlySet<string>, choose: Dispatch<SetStateAction<ReadonlySet<string>>>) {
  const access = useOptionalPageActionAccessReader();
  const latest = useRef(adapter);
  latest.current = adapter;
  useLayoutEffect(() => {
    if (!access || chosen.size < 2 || latest.current.readOnly || !holdsPages(latest.current.graph)) return undefined;
    const leave = () => {
      const { blocks } = latest.current.graph, byId = blocksById(blocks);
      const left = new Set([...chosen].filter((id) => {
        const block = byId.get(id);
        return !block || !linesOfKeptPages([block], (pageId) => pageEditRefused(access, pageId));
      }));
      if (left.size === 0 || left.size === chosen.size) return;
      const from = choiceWithKeptLines(chosen, blocks);
      leftFrom.set(keepChoicePlaces(chosen, left), { chosen: from, places: placesOf(blocks, from) });
      choose((now) => now === chosen ? left : now);
    };
    leave();
    return access.subscribe(leave);
  }, [access, chosen, choose]);
}

/** For the block menu: the pages among the blocks in hand that the person surely can't edit, and its trash row's tip for one. */
export function useKeptPagesInHand(adapter: Holder, blocks: readonly GraphBlock[]): { keeps(pageId: string): boolean; tip?: DimmedRowTip } {
  const ids = blocks.map((block) => block.id).join(" "), { graph, moveContext, readOnly } = adapter;
  const taken = useMemo(() => pagesTaken({ graph, moveContext, readOnly }, ids.split(" ")).map((page) => page.id).slice(0, READ_AHEAD), [graph, moveContext, readOnly, ids]);
  const keeps = usePageEditRefused(taken);
  return { keeps, tip: taken.some(keeps) ? dimmedRowTip(pageKeptWords(blocks.length === 1)) : undefined };
}

/** Whether one of these blocks is itself the line of a page the person surely can't edit (`keeps`). */
export function linesOfKeptPages(blocks: readonly GraphBlock[], keeps: (pageId: string) => boolean): boolean {
  return blocks.some((block) => (block.type === "child_page" || block.type === "child_database") && keeps(childPageBlockPageId(block)));
}
