import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import { useLayoutEffect, useRef } from "react";
import { FocusScope } from "react-aria";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { FileAttachment } from "@/lib/types";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneSheetMenu } from "@/components/shell/PhoneSheet";
import styles from "./PropertyFilesGallery.module.css";

/**
 * A file's "이름 바꾸기": its whole name chosen in a field of its own — on a
 * desktop hanging from the "⋯"'s foot, a tile's at its start and 180 wide, a
 * list line's (`wide`) under its middle and 380, as a page's and a file
 * block's; on a touch screen a white strip at the screen's foot, over the
 * keyboard — Enter, Escape or a press outside keeping what is written (Escape
 * too, seen at 1440 and on the A90). What is kept keeps the file's extension
 * (renamedFileName).
 */
export function PropertyFileRenamePopover({ file, anchor, wide, draft, onDraft, onCommit }: {
  file: FileAttachment;
  anchor: HTMLElement | null;
  wide?: boolean;
  draft: string;
  onDraft(next: string): void;
  onCommit(): void;
}) {
  const { t } = useTranslation(["propertyCell"]);
  const { touch } = useSidebarLayout(true);
  const ref = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const placed = popoverPlacementStyle(usePopoverPlacement(ref, anchor && !touch ? (size, viewport) =>
    placeAround(popoverRectOf(anchor) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport,
      wide ? { gap: 4, align: "center" } : { gap: 0 }) : null, [anchor, touch, wide],
    undefined, { kind: "picker", onEscape: onCommit, onOutsidePress: onCommit, inside: () => [anchor], initialFocus: field }));
  // A touch screen's strip takes the keys at once, its keyboard rising under it.
  useLayoutEffect(() => { if (touch) field.current?.focus({ preventScroll: true }); }, [touch]);
  const input = (
    <input ref={field} className={styles.renameField} data-keeps-tab="" aria-label={t("propertyCell:renameFile", { name: fileNameInLine(file.name) })} value={draft}
      onFocus={(event) => event.currentTarget.select()}
      onChange={(event) => onDraft(event.target.value)}
      onKeyDown={(event) => {
        if (imeComposing(event)) return;
        // The window's one control: Tab has nowhere to go in it, and keeps the name as leaving the field did.
        if (event.key === "Tab") event.preventDefault();
        if (event.key === "Tab" || fieldEnter(event)) onCommit();
      }} />
  );
  if (touch) return (
    <PhoneSheetMenu label={t("propertyCell:renameFile", { name: fileNameInLine(file.name) })} onClose={onCommit}>
      <div className={styles.renameStripField}>{input}</div>
    </PhoneSheetMenu>
  );
  // Drawn on the page but the files list's own: a row's page keeps the focus in that list, which would take it back from here.
  return createPortal(
    <FocusScope><div ref={ref} className={styles.rename} data-wide={wide || undefined} style={placed} role="dialog" aria-label={t("propertyCell:renameFile", { name: fileNameInLine(file.name) })}>
      {input}
    </div></FocusScope>,
    document.body,
  );
}

/**
 * The name a file's rename keeps: the file's own extension goes on after what
 * was written, unless it already ends so. A link still named by its address
 * has none: "이력서" written over "https://example.com/share/abc123" is "이력서".
 */
export function renamedFileName(written: string, file: FileAttachment) {
  const named = file.name.trim();
  if (file.source === "external" && (named === file.url.trim() || /^[a-z][a-z\d+.-]*:\/\//iu.test(named))) return written;
  const extension = /\.[^.\s/]+$/u.exec(named)?.[0];
  return extension && !written.toLowerCase().endsWith(extension.toLowerCase()) ? `${written}${extension}` : written;
}
