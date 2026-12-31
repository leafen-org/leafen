import { useFileDrop } from "@/lib/fileDropTarget";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { touchScreen } from "@/lib/screenKind";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { BringInFilePlace } from "./BringInFilePlace";
import styles from "./BringIn.module.css";

/**
 * Where a link shared from a Leafen is pasted, or the file it gives is put:
 * one field for whatever was shared. A link it was opened with stands in the
 * field, and is read only as its reader asks. What a link that isn't one of
 * these leads to instead stands under the field (`refused`).
 */
export function BringInPaste({ link, asked, busy, sending, refused, onLink, onLook, onFile, onBrowse }: {
  link: string;
  /** The window was opened with this link by an address, not by its reader's hand. */
  asked: boolean;
  busy: boolean;
  /** How much of a file was sent, in percent; null while none is. */
  sending: number | null;
  refused: ReactNode;
  onLink(link: string): void;
  onLook(): void;
  onFile(file: File): void;
  /** Looks through what Leafen reviewed, with no link at hand. */
  onBrowse(): void;
}) {
  const { t } = useTranslation("bringIn");
  const list = useTranslation("sharedList").t;
  const [over, setOver] = useState(false);
  const take = (files: FileList | File[]) => { const [file] = Array.from(files); if (file) onFile(file); };
  const drop = useFileDrop(take, { canDrop: (types) => !busy && types.includes("Files"), onOver: setOver });
  return (
    <div ref={drop} className={styles.paste} data-over={over || undefined}>
      <p className={styles.lead}>{t("paste.lead")}</p>
      <div className={styles.fieldRow}>
        <input className={styles.field} type="url" inputMode="url" value={link} aria-label={t("paste.field")} placeholder={t("paste.placeholder")}
          autoFocus={!touchScreen()} autoComplete="off" autoCapitalize="off" spellCheck={false} disabled={busy} dir="ltr" data-bring-in-link=""
          onChange={(event) => onLink(event.target.value)}
          onKeyDown={(event) => { if (fieldEnter(event) && link.trim()) { event.preventDefault(); onLook(); } }} />
        <button type="button" className={styles.primary} disabled={busy || !link.trim()} onClick={onLook} data-bring-in-look="">{t("paste.look")}</button>
      </div>
      {asked && !refused ? <p className={styles.note} data-bring-in-asked="">{t("paste.openedWith")}</p> : null}
      {refused ? <div className={styles.refused} role="alert" data-bring-in-refused="">{refused}</div> : null}
      <BringInFilePlace busy={busy} sending={sending} over={over} onFile={onFile} />
      <div className={styles.browseLine}>
        <span>{list("openAbout")}</span>
        <button type="button" className={styles.quiet} disabled={busy} onClick={onBrowse} data-shared-open-list="">{list("open")}</button>
      </div>
    </div>
  );
}
