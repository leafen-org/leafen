import { useEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { arrangeMenu, type MenuLine } from "@/lib/menuOrder";
import { Separator } from "react-aria-components";
import { RowMenuEditedFoot } from "@/components/RowMenuEditedFoot";
import styles from "@/components/RowMenu.module.css";
import { BlockMoveToDialog } from "@/components/editor/BlockMoveToDialog";
import { ACTION_ICONS } from "@/components/editor/blockActionMenuIcons";
import { blockMenuKeyRow } from "@/components/editor/blockMenuKeys";
import { requestEditorBlockCommand } from "@/components/editor/editorCommands";
import { type MovePopoverAnchor, movePopoverAnchorOf } from "@/components/movePopoverPlacement";
import { useProductPages } from "@/components/product/productPagesContext";
import { SidePeekIcon } from "@/icons/leafen";
import { upsertBootstrapPage } from "@/lib/bootstrapPageProjection";
import { blockAnchor } from "@/lib/blockAddress";
import { copyText } from "@/lib/copyText";
import { menuKeyHint, shortcutMenuHint } from "@/lib/menuKeyHint";
import { NativeActionMenu, NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { absolutePageUrl } from "@/lib/navigation";
import { accessHeldStyle, useAccessHold, usePageActionAccess } from "@/lib/pageActionAccessContext";
import { readPageBlockLastEdit } from "@/lib/pageHistoryService";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import { pageMenuForPointer } from "@/lib/pageReaderChrome";
import { touchScreen } from "@/lib/screenKind";
import { placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { useOptionalProductToast } from "@/lib/productToast";
import type { Session } from "@/types";
import type { PageTreeRowLink } from "./pageTreeRowStore";
import { duplicateHeldBlock } from "./sidebarBlockDuplicate";
import { useHolderGraph } from "./sidebarHolderGraph";
import { Backdrop } from "@/lib/overlayLayer";

/**
 * A sidebar link row's "⋯", the link block's own menu headed "페이지 링크":
 * "블록 링크 복사", then what it links to "새 탭에서 열기" and "사이드 보기에서
 * 열기", then "복제" and "옮기기" — of the link, in the page holding it, for one
 * who may edit it —, over who edited the block last. Where that page is open, its
 * own block menu's commands act, a step of its history. The opens and the
 * keys beside the rows are a pointer's screen's alone
 * (pageMenuForPointer); an attached keyboard's keys act on a touch
 * screen too.
 */
export function SidebarPageLinkMenu({ session, link, anchor, title, onClose, onOpenInNewTab, onOpenInSidePeek }: {
  session: Session;
  link: PageTreeRowLink;
  anchor: { x: number; y: number };
  title: string;
  onClose(): void;
  onOpenInNewTab(): void;
  onOpenInSidePeek(): void;
}) {
  const { t } = useTranslation(["blockHandle", "blockItem", "rowMenu"]);
  const toast = useOptionalProductToast();
  const productPages = useProductPages();
  const access = usePageActionAccess(link.pageId, true);
  // The link's block is all it reads of its page.
  const holder = useHolderGraph(session, link.pageId, true, 0, false);
  const graph = holder.status === "ready" ? holder.graph : null;
  const block = graph?.blocks.find((candidate) => candidate.id === link.blockId);
  const locked = lockedForMeHere(productPages?.pages.find((page) => page.id === link.pageId));
  const editable = access.canEdit && !locked && Boolean(block);
  const [moving, setMoving] = useState<{ anchor: MovePopoverAnchor | null } | null>(null);
  const [edited, setEdited] = useState<{ name: string; editorId?: string; at?: string } | null | undefined>(undefined);
  const held = useAccessHold(moving ? null : link.pageId, holder.status === "loading" || edited === undefined);
  useEffect(() => {
    const controller = new AbortController();
    readPageBlockLastEdit(session, link.pageId, [link.blockId], controller.signal).then((edit) => setEdited({
      name: edit.editorName ?? "", editorId: edit.editorId, at: edit.editedAt ? new Date(edit.editedAt).toISOString() : undefined,
    }), () => { if (!controller.signal.aborted) setEdited(null); });
    return () => controller.abort();
  }, [session, link.pageId, link.blockId]);
  const menuRef = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(menuRef, (size, viewport) => placeAtPoint(anchor, size, viewport), [anchor], undefined,
    { kind: "menu", searchKeys: "none", onEscape: onClose, onOutsidePress: onClose });

  const failed = () => toast?.notify(t("blockItem:database.duplicateFailed"), "error");
  function copyLink() {
    onClose();
    const url = new URL(absolutePageUrl(link.pageId));
    url.hash = blockAnchor(link.pageId, link.blockId);
    void copyText(url.toString()).then((ok) => toast?.notify(ok ? t("blockHandle:menu.copiedBlockLink")
      : t("blockHandle:notifications.couldNotCopyLink"), ok ? "success" : "error"));
  }
  function duplicate() {
    onClose();
    if (requestEditorBlockCommand(link.blockId, "duplicate") || !graph) return;
    void duplicateHeldBlock(session, link.pageId, graph, link.blockId).catch(failed);
  }
  function move() {
    const rect = movePopoverAnchorOf(menuRef.current);
    if (requestEditorBlockCommand(link.blockId, "move")) {
      onClose();
      return;
    }
    setMoving({ anchor: rect ? { ...rect, top: rect.top - 4, bottom: rect.top - 4 } : null });
  }

  type Row = { id: MenuLine; label: string; icon: ReactNode; hint?: string; run(): void };
  const rows: Row[] = [
    { id: "copy-link", label: t("blockHandle:menu.copyLinkToBlock"), icon: ACTION_ICONS["copy-link"], hint: shortcutMenuHint("copyBlockLink"), run: copyLink },
    ...(editable ? [
      { id: "duplicate", label: t("blockHandle:menu.duplicate"), icon: ACTION_ICONS.duplicate, hint: shortcutMenuHint("duplicateBlock"), run: duplicate },
      { id: "move", label: t("blockHandle:menu.moveTo"), icon: ACTION_ICONS.move, hint: shortcutMenuHint("moveBlock"), run: move },
    ] satisfies Row[] : []),
    // A touch screen's menu has neither open nor keys (pageMenuForPointer).
    { id: "open-tab", label: t("rowMenu:actions.openInNewTab"), icon: ACTION_ICONS["open-tab"], hint: menuKeyHint("⌘⇧↵"),
      run: () => { onClose(); onOpenInNewTab(); } },
    { id: "open-side", label: t("rowMenu:actions.openInSidePeek"), icon: <SidePeekIcon size="regular" />, hint: menuKeyHint("⌥Click"),
      run: () => { onClose(); onOpenInSidePeek(); } },
  ];
  const pointer = pageMenuForPointer(touchScreen());
  const shown = arrangeMenu("row", pointer ? rows : rows.filter(({ id }) => id !== "open-tab" && id !== "open-side").map((row) => ({ ...row, hint: undefined })), (row) => row.id);
  function onKeys(event: KeyboardEvent<HTMLDivElement>) {
    const row = blockMenuKeyRow(event, rows, false);
    if (!row) return;
    event.preventDefault();
    event.stopPropagation();
    row.run();
  }

  if (moving) {
    return productPages ? (
      <BlockMoveToDialog blockId={link.blockId} sourcePageId={link.pageId} workspaceId={link.workspaceId}
        pages={productPages.pages} session={session} anchor={moving.anchor} onClose={onClose}
        onMoved={() => void productPages.refreshPages?.()}
        onPageChange={(page) => productPages.setData((current) => upsertBootstrapPage(current, page))}
        onStatus={productPages.onStatus} />
    ) : null;
  }
  return createPortal(
    <>
      <Backdrop under="menu" className={styles.backdrop} style={popoverBackdropStyle(place)} onClick={onClose} />
      <div ref={menuRef} className={`${styles.menu} ${styles.contextMenu}`} data-row-menu-variant="sidebar" data-sidebar-link-menu
        style={{ "--menu-x": `${anchor.x}px`, "--menu-y": `${anchor.y}px`, ...(place ? popoverPlacementStyle(place) : {}), ...(held ? accessHeldStyle : {}) } as CSSProperties}
        onClick={(event) => event.stopPropagation()}>
        <div className={styles.sectionLabel}>{t("blockItem:pageLink.linkToPage")}</div>
        <NativeActionMenu aria-label={t("rowMenu:aria.pageActionsFor", { title })} autoFocus onKeyDownCapture={onKeys}>
          {shown.flatMap(({ rows: group }, at) => [
            ...(at ? [<Separator key={`divider-${at}`} className={styles.divider} />] : []),
            ...group.map((row) => (
              <NativeActionMenuItem key={row.id} textValue={row.label} className={styles.item} data-menu-item data-sidebar-link-action={row.id}
                role="menuitem" onClick={row.run}>
                {row.icon}<span>{row.label}</span>{row.hint ? <span className={styles.itemHint}>{row.hint}</span> : null}
              </NativeActionMenuItem>
            )),
          ])}
        </NativeActionMenu>
        {edited?.name ? <RowMenuEditedFoot name={edited.name} editorId={edited.editorId} at={edited.at} marker="sidebar-link-edited" /> : null}
      </div>
    </>,
    document.body,
  );
}
