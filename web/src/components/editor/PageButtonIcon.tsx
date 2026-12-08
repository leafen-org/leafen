import { useEffect, useLayoutEffect, useState, type RefObject } from "react";
import type { GraphBlock } from "@/contentGraph";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { IconChoiceButton } from "@/components/page/IconChoiceButton";
import { AnchoredIconPicker, PICKER_WIDTH } from "@/components/page/AnchoredEmojiPicker";
import { POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { blockItemText } from "./blockItemLabels";
import { storedBlockIcon } from "./blockIconModel";
import { listenForBlockIconEdit } from "./CalloutIcon";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

function pickButtonIcon(adapter: NativeEditorGraphAdapter, block: GraphBlock, change: Record<string, unknown>) {
  if (!adapter.isCurrent() || adapter.readOnly) return;
  const live = adapter.graph.blocks.find(candidate => candidate.id === block.id);
  if (live) adapter.updateBlock(live, { customEmojiId: "", ...change });
}

export function PageButtonIcon({ adapter, block, picker = false }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; picker?: boolean;
}) {
  const icon = storedBlockIcon(block);
  if (!picker) return icon ? <PageIconGlyph page={{ ...icon, workspaceId: adapter.workspaceId }} size={16} emojiBox={18} fallback="" /> : null;
  const pick = (change: Record<string, unknown>) => pickButtonIcon(adapter, block, change);
  // Its head's icon is Notion's "아이콘 추가" button, as a "페이지 아이콘 설정" step's (IconChoiceButton): an emoji or a
  // built-in icon, no upload (seen 2026-11-21); a picture or workspace emoji kept from before still shows.
  return <IconChoiceButton icon={icon} label={blockItemText("button.icon")} workspaceId={adapter.workspaceId} disabled={adapter.readOnly}
    marker="page-button-icon-picker"
    onChoose={next => pick(next ? { icon: next.icon, iconType: next.iconType } : { icon: "", iconType: "none" })} />;
}

// Its middle by the block's handle, 21px left of the button, and its top 2px
// under the button (Notion's, seen 2026-12-06 in two tabs: 2px under it in
// both, its middle 17.5 and 24.5 left of it).
function underButtonHandle(button: HTMLElement | null) {
  if (!button) return null;
  const width = () => Math.min(PICKER_WIDTH, window.innerWidth - 2 * POPOVER_MARGIN);
  return {
    get top() { return button.getBoundingClientRect().top; },
    get bottom() { return button.getBoundingClientRect().bottom; },
    get left() { return button.getBoundingClientRect().left - 21 - width() / 2; },
    contextElement: button,
  };
}

/**
 * The icon picker a button's block menu "아이콘 편집" opens (requestBlockIconEdit),
 * as Notion's (seen 2026-12-06 at 1440, dpr 1, in two tabs): by the block's
 * handle and 2px under the button (underButtonHandle), 356 high,
 * "이모지" then "아이콘" and no upload, "제거" once it has one.
 */
export function PageButtonMenuIconPicker({ adapter, block, buttonRef }: {
  adapter: NativeEditorGraphAdapter; block: GraphBlock; buttonRef: RefObject<HTMLElement | null>;
}) {
  const [open, setOpen] = useState(false);
  const [anchor, setAnchor] = useState<ReturnType<typeof underButtonHandle>>(null);
  useEffect(() => listenForBlockIconEdit(block.id, () => { if (!adapter.readOnly) setOpen(true); }), [adapter.readOnly, block.id]);
  useLayoutEffect(() => { setAnchor(open ? underButtonHandle(buttonRef.current) : null); }, [open, buttonRef]);
  if (!open || !anchor || adapter.readOnly) return null;
  const icon = storedBlockIcon(block);
  const pick = (change: Record<string, unknown>) => { pickButtonIcon(adapter, block, change); setOpen(false); };
  return <AnchoredIconPicker anchor={anchor} gap={2} marker="page-button-menu-icon-picker" onClose={() => setOpen(false)} picker={{
    short: true, current: icon ?? undefined,
    onPick: (emoji) => pick({ icon: emoji, iconType: "emoji" }),
    onPickBuiltInIcon: (value) => pick({ icon: value, iconType: "icon" }),
    onRemove: icon ? () => pick({ icon: "", iconType: "none" }) : undefined,
  }} />;
}
