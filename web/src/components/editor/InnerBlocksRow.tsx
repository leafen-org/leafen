import { useEffect, useLayoutEffect, useMemo, useRef } from "react";
import type { Node as ProseNode } from "@tiptap/pm/model";
import { STRUCTURAL_BLOCK_TYPES } from "@/lib/blockSemantics";
import { ChevronRight } from "@/icons/leafen";
import { blockItemText } from "./blockItemText";
import { keepInnerBlocksRow } from "./innerBlockWindows";
import styles from "./InnerBlocks.module.css";

/** How many blocks a block's children come to, all those in them too: not a table's rows nor columns, which no one counts as blocks. */
function blocksIn(held: ProseNode) {
  let count = 0;
  held.descendants((node) => {
    if (node.type.name === "nativeBlock" && !STRUCTURAL_BLOCK_TYPES.has(node.attrs.kind as never)) count += 1;
    return !node.isTextblock;
  });
  return count;
}

/**
 * Keeps a row within its editor's width: boxes one inside another (callouts,
 * columns) can stand it past the page's side, where nothing scrolls to it.
 */
function keepOnPage(row: HTMLElement) {
  const editor = row.closest<HTMLElement>("[data-editor-root]");
  if (!editor) return;
  const place = () => {
    row.style.translate = "";
    const page = editor.getBoundingClientRect(), own = row.getBoundingClientRect();
    const past = own.right > page.right ? page.right - own.right : own.left < page.left ? page.left - own.left : 0;
    if (past) row.style.translate = `${Math.round(past)}px`;
  };
  place();
  const watch = new ResizeObserver(place);
  watch.observe(editor);
  return () => watch.disconnect();
}

/**
 * What stands for the blocks a block holds where they aren't drawn in it
 * (blockOccurrences.ts, BLOCKS_DRAWN_DEEP and COPIED_BLOCKS_DRAWN): how many
 * there are — `held`, none for a synced copy's — and the way to them, which
 * a link to one of them takes too, by the block holding them (`holderId`): a
 * window, or, `elsewhere`, their own page.
 */
export function InnerBlocksRow({ held, holderId, elsewhere = false, open }: {
  held?: ProseNode; holderId?: string; elsewhere?: boolean; open(): void;
}) {
  const latest = useRef(open);
  latest.current = open;
  useEffect(() => holderId ? keepInnerBlocksRow(holderId, () => latest.current()) : undefined, [holderId]);
  const row = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => row.current ? keepOnPage(row.current) : undefined, []);
  const count = useMemo(() => held ? blocksIn(held) : 0, [held]);
  return <button ref={row} type="button" contentEditable={false} className={styles.row} data-inner-blocks-row aria-haspopup={elsewhere ? undefined : "dialog"} onClick={open}>
    {held ? blockItemText("innerBlocks.openInside", { count }) : blockItemText("innerBlocks.openCopy")}
    <ChevronRight size="small" aria-hidden="true" />
  </button>;
}
