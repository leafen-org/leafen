import { type ComponentType, type ReactNode, useRef } from "react";
import type { LeafenIconProps } from "@/icons/leafen";
import { ownWords } from "@/lib/textDirection";
import styles from "./editorStyles.generated.module.css";

/**
 * A file's row — its mark, its name and what follows it (a size) — pressed as
 * one control that opens the file, wherever the row is drawn: an uploaded
 * file's, a linked file's and a phone's PDF row. Notion's whole row opens the
 * file, its mark and the room after its name too (seen 2026-12-05: an
 * uploaded PDF's row, a linked PDF's and a linked text file's, the PDFs in
 * its preview and the text file in a new tab). The row's button takes the
 * focus when its mark is pressed, as from a press on the name, so what opens
 * gives the focus back there; the keys reach the row through that button. A
 * row with nothing to open (`open` left out: a link kept that opens nothing)
 * is its mark and name alone.
 */
export function FileRow({ kind, Icon, name, meta, label, open, disabled = false }: {
  kind: string | null; Icon: ComponentType<LeafenIconProps>;
  name: string; meta?: ReactNode; label: string; open?: () => void; disabled?: boolean;
}) {
  const row = useRef<HTMLButtonElement>(null);
  const pressable = Boolean(open) && !disabled;
  return <>
    <span className={styles.fileIcon} data-kind={kind ?? undefined} data-file-open-mark={pressable ? "" : undefined}
      style={pressable ? { cursor: "pointer" } : undefined}
      onClick={pressable ? () => { row.current?.focus({ preventScroll: true }); open?.(); } : undefined}>
      <Icon size="wide" aria-hidden="true" />
    </span>
    {open ? <button ref={row} type="button" className={styles.fileInfo} disabled={disabled} onClick={open} aria-label={label} data-file-open>
      <span className={styles.fileName} {...ownWords()}>{name}</span>
      {meta}
    </button> : <span className={styles.fileInfo}><span className={styles.fileName} {...ownWords()}>{name}</span></span>}
  </>;
}
