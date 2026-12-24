// What a block standing in a canvas asks of the canvas: a comment on it, an
// emoji on it, or what a placeholder keeps its place for. A block is drawn by
// itself (a node view), so it asks over the screens' own line (liveBus), of
// the canvas it is in by its editor — the same canvas may stand open twice.
import type { Editor } from "@tiptap/core";

import { broadcast, useLive } from "../liveBus";
import type { PlaceKind } from "./placeholderKinds";

export type BlockAsk =
  | { ask: "comment"; anchor: string; quote: string }
  | { ask: "react"; anchor: string; quote: string; at: DOMRect }
  | { ask: "fill"; id: string; kind: PlaceKind };

export const askCanvas = (editor: Editor, asked: BlockAsk) => broadcast({ type: "canvas_asked", of: editor, asked });

/** Hears what the blocks of a canvas ask. */
export function useBlockAsks(editor: Editor, hear: (asked: BlockAsk) => void) {
  useLive((event) => {
    if (event.type === "canvas_asked" && event.of === editor) hear(event.asked as BlockAsk);
  });
}
