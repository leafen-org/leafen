import { FileUploadIcon } from "@/icons/leafen";
import { useFileDrop } from "@/lib/fileDropTarget";
import { touchScreen } from "@/lib/screenKind";
import { useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { sentencePlaces } from "../../../../shared-web/src/sentencePlaces";
import styles from "./BringIn.module.css";

export const SHARE_FILE = ".leafenshare";

/** Where the file a link gives is chosen; the window around it takes one dropped anywhere on it (`over`). */
export function BringInFilePlace({ busy, sending, over, onFile }: {
  busy: boolean;
  /** How much of a file was sent, in percent; null while none is. */
  sending: number | null;
  /** A file is held over the window. */
  over: boolean;
  onFile(file: File): void;
}) {
  const { t } = useTranslation("bringIn");
  const chosen = useRef<HTMLInputElement>(null);
  return (
    <div className={styles.drop} data-over={over || undefined} data-bring-in-drop="">
      <FileUploadIcon size="regular" aria-hidden="true" />
      {sending !== null ? <span role="status">{t("paste.sending", { percent: sending })}</span> : over ? <span>{t("paste.dropHere")}</span> : (
        <span>{sentencePlaces({ choose: <button type="button" className={styles.inline} disabled={busy} onClick={() => chosen.current?.click()} data-bring-in-choose="">{t("paste.choose")}</button> },
          (places) => t(touchScreen() ? "paste.orFileHere" : "paste.orFile", places))}</span>
      )}
      <input ref={chosen} type="file" accept={SHARE_FILE} hidden onChange={(event) => { const [file] = Array.from(event.currentTarget.files ?? []); event.currentTarget.value = ""; if (file) onFile(file); }} />
    </div>
  );
}

/** Why a link can't be read from here (`children`), and the place for the file in its stead. */
export function BringInFileInstead({ busy, onFile, children }: { busy: boolean; onFile(file: File): void; children: ReactNode }) {
  const [over, setOver] = useState(false);
  const drop = useFileDrop((files: FileList | File[]) => { const [file] = Array.from(files); if (file) onFile(file); }, { canDrop: (types) => !busy && types.includes("Files"), onOver: setOver });
  return <div ref={drop} className={styles.paste} data-over={over || undefined}>{children}<BringInFilePlace busy={busy} sending={null} over={over} onFile={onFile} /></div>;
}
