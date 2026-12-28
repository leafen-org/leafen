import { useMemo } from "react";
import type { GraphDataSource } from "@/contentGraph";
import { i18next } from "@/i18n";
import { POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { inlineStartX, readsRightToLeft } from "@/lib/readingDirection";
import type { Page } from "@/types";
import type { TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import { AnchoredIconPicker, PICKER_WIDTH } from "../page/AnchoredEmojiPicker";
import { PageRenamePopover, RENAME_WIDTH } from "../page/PageRenamePopover";

type IconType = NonNullable<GraphDataSource["iconType"]>;

/**
 * Where a database block's name box opens: 4 above the foot of its title row
 * and 42 before its start, its field starting where the title does — or, for
 * a view block with no title row (databaseViewBlock), over its tabs at the
 * handle, 42 before the block — for a dashboard and an inline or
 * linked database alike.
 */
export function viewBlockNameAt(block: { left: number; right: number }, tabsBottom: number, margin: number) {
  const start = inlineStartX(block, -42);
  return { top: tabsBottom - 4, left: readsRightToLeft() ? Math.min(window.innerWidth - margin, start) - RENAME_WIDTH : Math.max(margin, start) };
}

/**
 * Where a view block's icon picker opens, given its name box's place: its
 * middle under the block's handle, which stands where the box starts and is
 * 18 wide, and its top at the handle's foot, 4 above the box. The picker
 * opens 4 under its place and is kept inside the window
 * (AnchoredIconPicker).
 */
function viewBlockIconAnchor(at: { top: number; left: number }) {
  const width = Math.min(PICKER_WIDTH, window.innerWidth - 2 * POPOVER_MARGIN);
  return { top: at.top - 28, bottom: at.top - 8, left: inlineStartX({ left: at.left, right: at.left + RENAME_WIDTH }, 9) - width / 2 };
}

/**
 * A database block's name box: its source's name for an inline database's "이름
 * 바꾸기", and a view block's own name and icon, edited over its tabs with its
 * name row left hidden, a dashboard's and a waiting link's: "이름 바꾸기"
 * opens the small box, "제목 없음" while it has no name, whose icon opens the
 * whole picker, and "아이콘 편집" the picker under the block's handle as every
 * database block's menu opens it (InlineDatabaseIconPicker): two tabs, no
 * "업로드", and "제거" only while the block has an icon.
 */
export function ViewBlockNameEditor({ editing, at, blockId, workspaceId, uploadPageId, title, titleSpans, icon, iconType, onTitleChange, onIconChange, onClose }: {
  editing: "rename" | "icon";
  at: { top: number; left: number };
  blockId: string;
  workspaceId: string;
  /** The page an uploaded icon belongs to. */
  uploadPageId: string;
  title: string;
  /** The name's spans as its reader reads them: its mentions, which the rename popover keeps. */
  titleSpans?: readonly TextSpan[];
  icon: string;
  iconType: IconType;
  onTitleChange(title: string, spans?: TextSpan[], typedOn?: TitleValue): void;
  onIconChange(icon: string, iconType: IconType): void;
  onClose(): void;
}) {
  // One place while it is open, so the picker isn't placed again on each draw.
  const iconAnchor = useMemo(() => viewBlockIconAnchor(at), [at]);
  if (editing === "rename") {
    return <PageRenamePopover at={at} iconFallback="database" title={title} titleSpans={titleSpans} untitled={i18next.t("databaseView:untitled")}
      page={{ id: blockId, workspaceId, icon, iconType } as unknown as Page}
      // Its name goes with the page's typing, kept on the device as each key writes it (nativeContentGraphWriteCoordinator.ts).
      asTyped onTitleChange={onTitleChange}
      onPresentationChange={(change) => { if (change.iconType) onIconChange(change.icon ?? "", change.iconType as IconType); }}
      onClose={onClose} />;
  }
  const pick = (value: string, type: IconType) => { onIconChange(value, type); onClose(); };
  return (
    <AnchoredIconPicker anchor={iconAnchor} marker="view-block-icon-picker" onClose={onClose} picker={{
      uploadTarget: { workspaceId, pageId: uploadPageId }, current: { icon, iconType }, short: true,
      onPick: (emoji) => pick(emoji, "emoji"),
      onPickCustomEmoji: (emoji) => pick(emoji.id, "custom_emoji"),
      onPickBuiltInIcon: (value) => pick(value, "icon"),
      onRemove: icon ? () => pick("", "none") : undefined,
    }} />
  );
}
