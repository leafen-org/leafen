import { useEffect, useRef } from "react";
import type { Editor } from "@tiptap/core";
import type { EditorState } from "@tiptap/pm/state";
import { historyArrival } from "@/lib/historyStep";
import { touchScreen } from "@/lib/screenKind";
import { closedToggleHolderDepth } from "./closedToggleLines";
import type { ContentGraph } from "@/contentGraph";
import { blocksOfChosenWords } from "./chosenWordBlocks";
import { nativeTiptapSelectionContext } from "./nativeTiptapSelectionContext";

/*
 * The block written in as the person reloads the page comes back chosen, as
 * do the blocks words were chosen across: they see where they were, and what
 * they type goes nowhere till they put the caret back. Blocks chosen as such
 * come back on their own (selectionMemory.ts).
 *
 * It is kept as the page goes, for this tab, account and address alone, and
 * read once as the app loads again: a reload alone takes it. A touch screen
 * comes back with nothing chosen, as does a page only read, which had no
 * caret to come back to.
 */
const KEY = "leafen:written-in";
// A page or a row open beside or over the page: its title takes the caret as it opens again.
const PEEK = '[data-row-page-mode="side"], [data-row-page-mode="center"], [data-page-peek]';

/** Each block with the place it is drawn at: a line may show in a synced copy too. */
type Places = [id: string, place: string][];
type WrittenIn = { address: string; account: string; page: string; blocks: Places };

const address = () => `${window.location.pathname}${window.location.search}`;

function takeKept(): WrittenIn | null {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(KEY) ?? "null") as WrittenIn | null;
    window.sessionStorage.removeItem(KEY);
    return kept && Array.isArray(kept.blocks) && historyArrival().by === "reload" ? kept : null;
  } catch {
    return null;
  }
}

let kept: WrittenIn | null = null;
if (typeof window !== "undefined") {
  kept = takeKept();
  // A page the browser held and shows again was not reloaded: what it kept as it went is let go.
  window.addEventListener("pageshow", (event) => { if (event.persisted) takeKept(); });
}

// A caption's caret and a table cell's choose nothing, nor one in a closed toggle's lines, which aren't drawn.
function writtenIn(state: EditorState, page: { graph: ContentGraph; pageId: string }): Places {
  const line = nativeTiptapSelectionContext(state);
  if (!line) return [...blocksOfChosenWords(state, page).places];
  return line.field === "text" && !closedToggleHolderDepth(state.selection.$from) ? [[line.block.nativeId, line.block.id]] : [];
}

/** Keeps the blocks written in on this page as the tab reloads, and chooses them once the page is back (`ready`), of those it still has. */
export function useBlocksWrittenInAtReload({ page, account, editor, graph, ready, has, choose }: {
  page: string | null; account: string | undefined; editor: Editor | undefined;
  graph: () => ContentGraph; ready: () => boolean; has: (id: string) => boolean; choose: (ids: readonly string[], places: Places) => void;
}) {
  const taken = useRef(false);
  const latestGraph = useRef(graph);
  useEffect(() => { latestGraph.current = graph; });
  useEffect(() => {
    if (!page || taken.current || !ready()) return;
    taken.current = true;
    const back = kept;
    if (back?.page !== page) return;
    kept = null;
    if (back.account !== account || back.address !== address() || historyArrival().by !== "reload" || touchScreen()) return;
    const blocks = back.blocks.filter(([id]) => has(id));
    if (blocks.length) choose(blocks.map(([id]) => id), blocks);
  });
  useEffect(() => {
    if (!page || !account || !editor) return undefined;
    const keep = () => {
      if (editor.isDestroyed || !editor.isEditable || !editor.view.hasFocus() || editor.view.dom.closest(PEEK)) return;
      const blocks = writtenIn(editor.state, { graph: latestGraph.current(), pageId: page });
      try {
        if (blocks.length) window.sessionStorage.setItem(KEY, JSON.stringify({ address: address(), account, page, blocks } satisfies WrittenIn));
      } catch {
        // Storage closed or full: nothing is chosen after the reload.
      }
    };
    window.addEventListener("pagehide", keep);
    return () => window.removeEventListener("pagehide", keep);
  }, [page, account, editor]);
}
