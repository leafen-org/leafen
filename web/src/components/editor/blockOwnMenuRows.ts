import type { GraphBlock } from "@/contentGraph";
import { requestBlockIconEdit } from "./CalloutIcon";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/** What a button does on screen as it is pressed: Notion's "효과 클릭", none or confetti (confettiBurst). */
export type ButtonClickEffect = "confetti" | "none";

/** A button's "효과 클릭 ›" in its block menu: the effect it has and the choice of another. */
export type BlockClickEffect = { active: ButtonClickEffect; onSelect(effect: ButtonClickEffect): void };

/** The effect a button keeps in its own content, where every device and agent reads it: none unless set. */
export function buttonClickEffect(block: Pick<GraphBlock, "content">): ButtonClickEffect {
  return block.content.clickEffect === "confetti" ? "confetti" : "none";
}

/**
 * The block menu's rows a callout's or a button's own kind adds after its
 * color, for someone who may edit the page: "아이콘 편집" for both, and a
 * button's "효과 클릭 ›" before it, as Notion's button menu has them (seen
 * 2026-12-06 in two tabs: "버튼" — 색, 효과 클릭, 아이콘 편집). Each choice
 * closes the menu.
 */
export function blockOwnMenuRows(adapter: NativeEditorGraphAdapter, block: GraphBlock, close: () => void): {
  onEditIcon?: () => void; clickEffect?: BlockClickEffect;
} {
  if (adapter.readOnly || block.type !== "callout" && block.type !== "button") return {};
  const onEditIcon = () => { close(); requestBlockIconEdit(block.id); };
  if (block.type === "callout") return { onEditIcon };
  return { onEditIcon, clickEffect: { active: buttonClickEffect(block), onSelect: (effect) => {
    close();
    const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
    if (live && buttonClickEffect(live) !== effect) adapter.updateBlock(live, { clickEffect: effect === "confetti" ? "confetti" : undefined });
  } } };
}
