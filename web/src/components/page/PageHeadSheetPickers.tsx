import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import type { IconType } from "@/lib/modelTypes/page";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { usePopoverAppear } from "@/lib/popoverAppear";
import { PopoverLayer } from "@/lib/popoverLayer";
import type { WorkspaceFileTarget } from "@/lib/storage";
import { useSidebarLayout } from "../shell/AppShell";
import { PageCoverPicker } from "./PageCoverPicker";
import { hasExplicitPageIcon, type PageIconSource } from "./PageIcon";
import { PageIconPicker } from "./PageIconPicker";
import { offerPageHeadSheet, type PageHeadSheetOffer } from "./pageHeadSheetOptions";
import { requestPagePathSheet } from "./pagePathSheetRequest";

type PickedIcon = { icon: string; iconType: Exclude<IconType, "none"> };

/** What a head can change and start, for its options in the sheet; a part it leaves out isn't offered. */
export type PageHeadSheetParts = {
  /** Its icon, offered while it has none. */
  icon?: { current: PageIconSource; uploadTarget?: WorkspaceFileTarget; onChange(icon: PickedIcon): unknown };
  /** Its cover, added or changed. */
  cover?: { current: string; uploadTarget: WorkspaceFileTarget; onChange(change: { cover: string; coverPosition: number }): unknown };
  /** A database's description, by its head control's words. */
  description?: { label: string; toggle(): void };
  /** Starts a comment on the page. */
  comment?: () => void;
};

/**
 * Where a page's head options are, one rule for a page's, a full-page
 * database's and a database page's head: a phone has no row of them over the
 * title, for whoever reads the page — they are rows of the page's "…" sheet. Its "아이콘 추가" and "커버 추가" open
 * their pickers, the page left as it was until one is chosen, and its "댓글
 * 추가" the head's comment under the title, as the app's do. `parts` is null
 * for a head that offers nothing there.
 */
/**
 * Whether a head's options are rows of the page's "…" sheet for this reader:
 * on a phone (usePageHeadSheet). Their cover then takes no press of its own
 * either — a tap on it shows no "변경하기", its change is the sheet's "커버
 * 변경하기".
 */
export function usePageHeadOptionsInSheet() {
  return useSidebarLayout(true).phone;
}

export function usePageHeadSheet(pageId: string | undefined, parts: PageHeadSheetParts | null): {
  /** Whether the head's options are in the sheet, not in its row. */
  inSheet: boolean;
  /** The picker a sheet row opened, to draw beside the head. */
  pickers: ReactNode;
} {
  const inSheet = usePageHeadOptionsInSheet() && Boolean(pageId) && parts !== null;
  const latest = useRef(parts);
  latest.current = parts;
  const [picking, setPicking] = useState<"icon" | "cover" | null>(null);
  const icon = Boolean(parts?.icon && !hasExplicitPageIcon(parts.icon.current)), description = parts?.description?.label;
  const cover = parts?.cover ? (parts.cover.current ? "change" : "add") : undefined, comment = Boolean(parts?.comment);
  useEffect(() => {
    if (!inSheet || !pageId) return;
    const open: PageHeadSheetOffer["open"] = (kind) => {
      if (kind === "icon" || kind === "cover") setPicking(kind);
      else if (kind === "description") latest.current?.description?.toggle();
      else if (kind === "path") requestPagePathSheet(pageId);
      else latest.current?.comment?.();
    };
    return offerPageHeadSheet(pageId, { icon, cover, description, comment, path: true, open });
  }, [inSheet, pageId, icon, cover, description, comment]);
  const close = () => setPicking(null);
  const shown = inSheet ? parts : null;
  const pick = (picked: PickedIcon) => {
    shown?.icon?.onChange(picked);
    close();
  };
  // Over the whole window, as the cover's card draws itself (PopoverLayer): drawn in a database page's head, the
  // page's own layer held it under the phone's search button.
  const pickers = picking === "icon" && shown?.icon ? (
    <PopoverLayer><PageIconPicker pageIcon current={shown.icon.current} uploadTarget={shown.icon.uploadTarget} onClose={close}
      onPick={(emoji) => pick({ icon: emoji, iconType: "emoji" })} onShuffle={(value, iconType) => pick({ icon: value, iconType })}
      onPickImage={(url) => pick({ icon: url, iconType: "image" })} onPickCustomEmoji={(emoji) => pick({ icon: emoji.id, iconType: "custom_emoji" })}
      onPickBuiltInIcon={(value) => pick({ icon: value, iconType: "icon" })} /></PopoverLayer>
  ) : picking === "cover" && shown?.cover ? <SheetCoverCard cover={shown.cover} onClose={close} /> : null;
  return { inSheet, pickers };
}

/** The cover's picker on its own, a phone's whole-screen card (PageCoverPicker), for a page with or without a cover. */
function SheetCoverCard({ cover, onClose }: { cover: NonNullable<PageHeadSheetParts["cover"]>; onClose(): void }) {
  const menuRef = useRef<HTMLDivElement>(null), anchorRef = useRef<HTMLElement>(null), dialogId = useId();
  const [pending, setPending] = useState(false);
  usePopoverAppear(true, menuRef);
  const layer = useOverlayLayer(true, { kind: "menu", ref: menuRef, onEscape: onClose, onOutsidePress: onClose });
  async function change(next: string, keepOpen = false) {
    setPending(true);
    try {
      if (await cover.onChange({ cover: next, coverPosition: 50 }) === false) return false;
      if (!keepOpen) onClose();
      return true;
    } finally {
      setPending(false);
    }
  }
  return (
    <PageCoverPicker currentCover={cover.current} dialogId={dialogId} anchorRef={anchorRef} busy={pending} uploadTarget={cover.uploadTarget}
      onApplyCover={change} onRemoveCover={async () => { await change(""); }} menuRef={menuRef} zIndex={layer.zIndex}
      onKeyDown={layer.onKeyDown} onClose={onClose} />
  );
}
