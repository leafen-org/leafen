import { useLayoutEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { FileAttachment } from "@/lib/types";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneSheetMenu } from "@/components/shell/PhoneSheet";
import styles from "./PropertyFilesGallery.module.css";

/**
 * A file tile's "이름 바꾸기", as Notion's card (seen 2026-12-06 in Chrome at
 * 1440 and on the A90's Chrome at 411, a letter typed after it opened
 * replacing the whole name both times): its whole name chosen in a field of
 * its own — on a desktop hanging from the "⋯"'s foot at its start, on a
 * touch screen a white strip at the screen's foot, over the keyboard — Enter,
 * Escape or a press outside keeping what is written (Escape too, seen at
 * 1440 and on the A90). What is kept keeps the file's extension (tileFileName).
 */
export function PropertyFileRenamePopover({ file, anchor, draft, onDraft, onCommit }: {
  file: FileAttachment;
  anchor: HTMLElement | null;
  draft: string;
  onDraft(next: string): void;
  onCommit(): void;
}) {
  const { t } = useTranslation(["propertyCell"]);
  const { touch } = useSidebarLayout(true);
  const ref = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const placed = popoverPlacementStyle(usePopoverPlacement(ref, anchor && !touch ? (size, viewport) =>
    placeAround(popoverRectOf(anchor) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { gap: 0 }) : null, [anchor, touch],
    undefined, { kind: "picker", onEscape: onCommit, onOutsidePress: onCommit, inside: () => [anchor], initialFocus: field }));
  // A touch screen's strip takes the keys at once, its keyboard rising under it.
  useLayoutEffect(() => { if (touch) field.current?.focus({ preventScroll: true }); }, [touch]);
  const input = (
    <input ref={field} className={styles.renameField} aria-label={t("propertyCell:renameFile", { name: file.name })} value={draft}
      onFocus={(event) => event.currentTarget.select()}
      onChange={(event) => onDraft(event.target.value)}
      onKeyDown={(event) => { if (!imeComposing(event) && fieldEnter(event)) onCommit(); }} />
  );
  if (touch) return (
    <PhoneSheetMenu label={t("propertyCell:renameFile", { name: file.name })} onClose={onCommit}>
      <div className={styles.renameStripField}>{input}</div>
    </PhoneSheetMenu>
  );
  return createPortal(
    <div ref={ref} className={styles.rename} style={placed} role="dialog" aria-label={t("propertyCell:renameFile", { name: file.name })}>
      {input}
    </div>,
    document.body,
  );
}

/**
 * The name a tile's rename keeps, as Notion's (seen 2026-12-06 at 1440 and on
 * the A90: "g" kept as "g.png", "h.txt" as "h.txt.png", "gradient.png" as it
 * was): the file's own extension goes on after what was written, unless it
 * already ends so.
 */
export function tileFileName(written: string, before: string) {
  const extension = /\.[^.\s]+$/.exec(before)?.[0];
  return extension && !written.toLowerCase().endsWith(extension.toLowerCase()) ? `${written}${extension}` : written;
}
