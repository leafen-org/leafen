import { useActiveCommentThreads } from "@/components/comments/commentPanelEvents";
import { useSettlingSuggestions } from "@/lib/suggestionSettling";

// A block with no words of its own suggested away — a table, a divider, a
// picture — is a faint gray box as high as the block, what it holds hidden,
// where a line of text has its words struck through. Its card open, the box
// is ringed as open words are lined (CommentAnchorMarks). The suggestion's
// thread says which blocks they are, by their kinds, so nothing is written
// on the block. Rejected from here, the box is gone at the press; accepted,
// the block is (SettlingSuggestionMarks).

/** An open removal that takes blocks without words: every block it takes whole, and those blocks' kinds. */
export type SuggestedRemovalBox = { id: string; blockIds: readonly string[]; types: readonly string[] };

export function SuggestedRemovalBoxes({ pageId, removals }: { pageId: string; removals: readonly SuggestedRemovalBox[] }) {
  const active = useActiveCommentThreads(), settling = useSettlingSuggestions(pageId);
  const drawn = removals.filter(({ id }) => settling.get(id)?.decision !== "reject");
  if (!drawn.length) return null;
  const bodies = ({ blockIds, types }: SuggestedRemovalBox) => {
    const kinds = types.map((type) => `[data-block-type="${CSS.escape(type)}"]`).join(", ");
    return blockIds.flatMap((blockId) => {
      const block = `[data-page-id="${CSS.escape(pageId)}"][data-block-id="${CSS.escape(blockId)}"]:is(${kinds})`;
      return [`${block} > [data-type] > [data-block-body]`, `${block} > [data-direction]`];
    });
  };
  const all = drawn.flatMap(bodies), open = drawn.filter(({ id }) => active.includes(id)).flatMap(bodies);
  return <style data-suggested-removal-boxes>{[
    `${all.join(",\n")} { background: var(--suggestion-delete-line); border-radius: 4px; }`,
    `${all.map((body) => `${body} > *`).join(",\n")} { visibility: hidden; }`,
    ...open.length ? [`${open.join(",\n")} { box-shadow: inset 0 0 0 1px var(--suggestion-delete-open-line); }`] : [],
  ].join("\n")}</style>;
}
