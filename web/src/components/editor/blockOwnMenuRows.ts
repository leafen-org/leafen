import type { GraphBlock } from "@/contentGraph";
import { requestBlockIconEdit } from "./CalloutIcon";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/** What a button does on screen as it is pressed, its "효과 클릭": none or confetti (confettiBurst). */
export type ButtonClickEffect = "confetti" | "none";

/** A button's "효과 클릭 ›" in its block menu: the effect it has and the choice of another. */
export type BlockClickEffect = { active: ButtonClickEffect; onSelect(effect: ButtonClickEffect): void };

/** The effect a button keeps in its own content, where every device and agent reads it: none unless set. */
export function buttonClickEffect(block: Pick<GraphBlock, "content">): ButtonClickEffect {
  return block.content.clickEffect === "confetti" ? "confetti" : "none";
}

/**
 * An empty video, sound, PDF, file, embed or web bookmark's menu, nothing
 * chosen or uploaded for it yet: it neither turns nor colors — a file and a
 * bookmark keep their color — and has no comment or presenting on a file.
 * A bookmark's, a Google Drive block's and a Figma block's lead with their source's link, which
 * with no source yet copies nothing and closes the menu (`onCopySource`), the clipboard left as it
 * was.
 */
export type EmptyMediaMenu = { color: boolean; talk: boolean; onCopySource?: () => void };

const EMPTY_MENU_TYPES: ReadonlySet<string> = new Set(["video", "audio", "pdf", "file", "embed", "bookmark"]);
const SOURCE_LINK_SERVICES: ReadonlySet<unknown> = new Set(["google_drive", "figma"]);

function emptyMediaMenu(block: GraphBlock, close: () => void): EmptyMediaMenu | undefined {
  const { fileId, url } = block.content;
  if (!EMPTY_MENU_TYPES.has(block.type) || typeof fileId === "string" && fileId || typeof url === "string" && url.trim()) return undefined;
  const source = block.type === "bookmark" || block.type === "embed" && SOURCE_LINK_SERVICES.has(block.content.service);
  return { color: block.type === "file" || block.type === "bookmark", talk: block.type !== "file",
    ...(source ? { onCopySource: close } : {}) };
}

/**
 * The block menu's rows a callout's or a button's own kind adds after its
 * color, for someone who may edit the page: "아이콘 편집" for both, and a
 * button's "효과 클릭 ›" before it ("버튼" — 색, 효과 클릭, 아이콘 편집). Each choice
 * closes the menu.
 */
export function blockOwnMenuRows(adapter: NativeEditorGraphAdapter, block: GraphBlock, close: () => void): {
  onEditIcon?: () => void; clickEffect?: BlockClickEffect; emptyMedia?: EmptyMediaMenu;
} {
  const emptyMedia = adapter.readOnly ? undefined : emptyMediaMenu(block, close);
  if (emptyMedia) return { emptyMedia };
  if (adapter.readOnly || block.type !== "callout" && block.type !== "button") return {};
  const onEditIcon = () => { close(); requestBlockIconEdit(block.id); };
  if (block.type === "callout") return { onEditIcon };
  return { onEditIcon, clickEffect: { active: buttonClickEffect(block), onSelect: (effect) => {
    close();
    const live = adapter.graph.blocks.find((candidate) => candidate.id === block.id);
    if (live && buttonClickEffect(live) !== effect) adapter.updateBlock(live, { clickEffect: effect === "confetti" ? "confetti" : undefined });
  } } };
}
