import { arrangeMenu } from "@/lib/menuOrder";
import { MenuPartRows } from "../menuRowsInOrder";
import { useRef, useState, type MouseEvent, type RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { DownloadCircleIcon, OpenInNew, Trash } from "@/icons/leafen";
import { triggerBrowserLinkDownload } from "@/lib/browserFileDownload";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { placeAtPoint, popoverBackdropStyle, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { inlineStartX } from "@/lib/readingDirection";
import { RowMenuEditedFoot } from "../RowMenuEditedFoot";
import styles from "./CommentAttachments.module.css";
import { Backdrop } from "@/lib/overlayLayer";

/** Who wrote a comment's file in; `bot` for a connection, named alone on its face, as an integration's edit is. */
export type CommentFileEditor = { id: string; name: string; at?: string | null; bot?: boolean };

export function openCommentFile(url: string) {
  if (url) window.open(url, "_blank", "noopener,noreferrer");
}

export function downloadCommentFile(url: string, name: string) {
  if (url) void triggerBrowserLinkDownload(url, name);
}

/**
 * The "⋯" menu of one of a comment's files, a chip's or a picture's: its
 * kind's name ("파일",
 * "이미지"), then 삭제 in the menu's own color with "Del" for the comment's
 * writer, 원본 보기 and 다운로드 with their marks, and under a line who put it
 * there and when. It opens where it was pressed; from the keyboard, under
 * its "⋯".
 */
export function useCommentFileMenu({ head, url, name, canRemove, editor, onRemove, host }: {
  head: string;
  url: string;
  name: string;
  canRemove: boolean;
  editor?: CommentFileEditor;
  onRemove: () => void;
  /** What holds the "⋯": a press there is no press outside the menu. */
  host: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation("commentsPanel");
  const [menuAt, setMenuAt] = useState<{ x: number; y: number } | null>(null);
  const menuOpen = menuAt !== null;
  const menuRef = useRef<HTMLDivElement>(null);
  const close = () => setMenuAt(null);
  const place = usePopoverPlacement(menuRef, menuAt ? (size, viewport) => placeAtPoint(menuAt, size, viewport) : null,
    [menuAt], undefined, { kind: "menu", onEscape: close, onOutsidePress: close, inside: () => [host.current] });
  const parts = arrangeMenu("row", [
    ...(canRemove ? [{ id: "delete", line: "delete" as const, label: t("attachments.delete"), icon: <Trash size="regular" aria-hidden="true" />, hint: "Del", choose: onRemove }] : []),
    { id: "view", line: "view-original" as const, label: t("attachments.viewOriginal"), icon: <OpenInNew size="regular" aria-hidden="true" />, hint: "", choose: () => openCommentFile(url) },
    { id: "download", line: "download" as const, label: t("attachments.downloadItem"), icon: <DownloadCircleIcon size="regular" aria-hidden="true" />, hint: "", choose: () => downloadCommentFile(url, name) },
  ], (action) => action.line);
  const picker = useNativeMenu({ items: parts.flatMap((part) => part.rows), open: menuOpen, menuRef, label: head, quietOnPointer: true,
    keyOf: item => item.id, textOf: item => item.label, onAction: item => { close(); item.choose(); } });

  /** The "⋯" pressed: the menu opens at the press, or under it from the keyboard; pressed again, it closes. */
  const toggle = (event: MouseEvent<HTMLElement>) => {
    event.stopPropagation();
    if (menuOpen) { close(); return; }
    const box = event.currentTarget.getBoundingClientRect();
    setMenuAt(event.detail === 0 ? { x: inlineStartX(box, 0, event.currentTarget), y: box.bottom + 4 } : { x: event.clientX, y: event.clientY + 1 });
  };

  const menu = menuOpen && typeof document !== "undefined" ? createPortal(
    <>
      <Backdrop under="menu" className={styles.menuBackdrop} style={popoverBackdropStyle(place)} onClick={close} />
      <div {...picker.menuProps} ref={menuRef} className={styles.menu} style={popoverPlacementStyle(place)}
        onKeyDown={(event) => {
          // "Del" deletes it from the comment, as the menu says.
          if (canRemove && (event.key === "Delete" || event.key === "Backspace")) {
            event.preventDefault(); close(); onRemove(); return;
          }
          picker.menuProps.onKeyDown?.(event);
        }}>
        <div className={styles.menuLabel}>{head}</div>
        <MenuPartRows parts={parts} divider={<div className={styles.menuRule} role="separator" />}>{item => <NativeMenuItem key={item.id} state={picker.state} itemKey={item.id} className={styles.menuItem}>
          {({ labelProps }) => <>{item.icon}<span {...labelProps}>{item.label}</span>{item.hint ? <span className={styles.menuHint}>{item.hint}</span> : null}</>}
        </NativeMenuItem>}</MenuPartRows>
        {editor ? <RowMenuEditedFoot name={editor.name} editorId={editor.id} at={editor.at} marker="comment-file-foot"
          via={editor.bot ? { name: editor.name, integration: true } : undefined} /> : null}
      </div>
    </>,
    document.body,
  ) : null;

  return { menuOpen, toggle, menu };
}
