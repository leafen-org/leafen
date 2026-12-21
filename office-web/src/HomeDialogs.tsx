// The small windows a home's file menu opens: a new name for the file, and whether it goes to the trash.
import { useEffect, useRef, useState } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import type { OfficeFile } from "./api";
import { t } from "./i18n";
import { TRASH_GUIDE } from "./trashGuide";

export function RenameDialog({ file, onClose, onDone }: { file: OfficeFile; onClose: () => void; onDone: (name: string) => void }) {
  const [name, setName] = useState(file.name);
  return (
    <div className="scrim" onClick={onClose}>
      <form
        className="dialog rename"
        role="dialog"
        aria-modal="true"
        aria-labelledby="rename-title"
        onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && onClose()}
        onSubmit={(event) => {
          event.preventDefault();
          if (name.trim()) onDone(name.trim());
        }}
      >
        <h2 id="rename-title">{t("home.rename")}</h2>
        <p className="dialog-said">{t("home.renameSaid")}</p>
        <input autoFocus aria-label={t("home.name")} value={name} onChange={(event) => setName(event.target.value)} onFocus={(event) => event.target.select()} />
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary">{t("home.ok")}</button>
        </div>
      </form>
    </div>
  );
}

/** Asks before a file goes to the trash, as the original's home does: the window itself takes the keys, neither of its buttons. */
export function TrashDialog({ file, onClose, onDone }: { file: OfficeFile; onClose: () => void; onDone: () => void }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => box.current?.focus(), []);
  return (
    <div className="scrim" onClick={onClose}>
      <div ref={box} className="dialog trash" role="dialog" aria-modal="true" aria-labelledby="trash-title" tabIndex={-1}
        onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && onClose()}>
        <h2 id="trash-title">{t("home.trashTitle")}</h2>
        <p>{t("home.trashBody", { name: fileNameInLine(file.name) })}</p>
        <p>{t("home.trashShared")} <a href={TRASH_GUIDE} target="_blank" rel="noreferrer noopener">{t("fate.learnMore")}</a></p>
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="button" className="pill primary" onClick={onDone}>{t("home.trashYes")}</button>
        </div>
      </div>
    </div>
  );
}
