import type { GraphDataSource } from "@/contentGraph";
import type { IconRequestRow } from "@/lib/inlineDatabaseRequests";
import { POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { inlineStartX } from "@/lib/readingDirection";
import type { WorkspaceFileTarget } from "@/lib/storage";
import { AnchoredIconPicker, PICKER_WIDTH, type IconPickerAnchor } from "../page/AnchoredEmojiPicker";

type IconType = NonNullable<GraphDataSource["iconType"]>;

// The block's handle: 18 wide, its start 42 before the title's, and 24 high on the title row's middle.
const HANDLE_MIDDLE = 42 - 9, HANDLE_HALF = 12;

/** Where a database's "아이콘 편집" opens its picker, its middle and the place it goes 4 under (or over), and by which menu. */
export type DatabaseIconPlace = IconPickerAnchor & { by: "block" | "title" };

/**
 * A database's icon picker by the menu that asked: its block's, under the
 * block's handle, over the table rather than in it, whose head would cover it;
 * its title's "⋯", under the line pressed (`row`), or over it where the window
 * ends. The handle is found from the title row (`header`), which it stands
 * beside as the page moves.
 */
export function databaseIconPlace(header: Element, row: IconRequestRow | undefined): DatabaseIconPlace {
  const half = Math.min(PICKER_WIDTH, window.innerWidth - 2 * POPOVER_MARGIN) / 2;
  if (row) return { by: "title", top: row.top, bottom: row.bottom, left: (row.left + row.right) / 2 - half };
  const middle = () => { const box = header.getBoundingClientRect(); return (box.top + box.bottom) / 2; };
  return {
    by: "block", contextElement: header,
    get top() { return middle() - HANDLE_HALF; },
    get bottom() { return middle() + HANDLE_HALF; },
    get left() { return inlineStartX(header.getBoundingClientRect(), -HANDLE_MIDDLE, header) - half; },
  };
}

/**
 * A database's icon picker, opened by "아이콘 편집" (databaseIconPlace). The
 * block menu's has two tabs, no "업로드", 356px high, and "제거" only while the
 * database has an icon, as a sub-page's; the title's menu's keeps all three.
 */
export function InlineDatabaseIconPicker({ place, current, uploadTarget, onIconChange, onClose }: {
  place: DatabaseIconPlace;
  current: Pick<GraphDataSource, "icon" | "iconType">;
  uploadTarget: WorkspaceFileTarget;
  onIconChange(icon: string, iconType: IconType): void;
  onClose(): void;
}) {
  const block = place.by === "block";
  return <AnchoredIconPicker anchor={place} marker="inline-database-icon-picker" onClose={onClose} picker={{
    current, uploadTarget, short: block,
    onPick: (emoji) => onIconChange(emoji, "emoji"),
    onPickImage: block ? undefined : (url) => onIconChange(url, "image"),
    onPickCustomEmoji: (emoji) => onIconChange(emoji.id, "custom_emoji"),
    onPickBuiltInIcon: (value) => onIconChange(value, "icon"),
    onRemove: block && !current.icon ? undefined : () => onIconChange("", "none"),
  }} />;
}
