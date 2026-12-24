// A presentation's File › Make a copy › Selected slides, asked in a window: the
// copy's name, whether it is shared with the same people and whether its
// speaker notes are left out. The copy is a new presentation of the slides
// chosen alone, as the engine has them now (deckSlides.ts), in the file's
// folder, opened in a tab of its own.
import { useState } from "react";
import { createFile, folderOf, shareLikeFile } from "./api";
import { nameParts } from "./copyName";
import { t } from "./i18n";
import { editorAddress } from "./kinds";
import { openOwnPlaceLater } from "@leafen/shared-web/ownPlaces";
import { asName } from "@leafen/shared-web/countedWords";
import { slidesOnly } from "./deckSlides";
import "./copy.css";

const pptx = "application/vnd.openxmlformats-officedocument.presentationml.presentation";

export function CopySlides({ fileId, name, mayShare, parent, make, onClose, onFailed }: {
  fileId: string;
  name: string;
  mayShare: boolean;
  parent?: string;
  /** The presentation as the engine has it now, and the slides chosen in it. */
  make: () => Promise<{ bytes: Uint8Array; keep: number[] }>;
  onClose: () => void;
  onFailed: (error: unknown) => void;
}) {
  const { ending } = nameParts(name);
  const [named, setNamed] = useState(() => asName(t("keep.copyName", { name })));
  const [same, setSame] = useState(false);
  const [notesOut, setNotesOut] = useState(false);
  const [busy, setBusy] = useState(false);
  const copy = async () => {
    if (!named.trim() || busy) return;
    setBusy(true);
    const tab = openOwnPlaceLater();
    try {
      const { bytes: whole, keep } = await make();
      const bytes = await slidesOnly(whole, keep, !notesOut);
      const full = ending && !named.trim().toLowerCase().endsWith(ending.toLowerCase()) ? `${named.trim()}${ending}` : named.trim();
      const file = await createFile(bytes, full, pptx, (await folderOf(parent)).id);
      if (same && mayShare) await shareLikeFile(fileId, file.id);
      tab.to(editorAddress("presentation", file.id));
      onClose();
    } catch (error) {
      tab.no();
      onClose();
      onFailed(error);
    }
  };
  return (
    <div className="scrim">
      <form className="dialog copy-window" role="dialog" aria-modal="true" aria-labelledby="copy-slides-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}
        onSubmit={(event) => (event.preventDefault(), void copy())}>
        <h2 id="copy-slides-title">{t("copy.slidesTitle")}</h2>
        <label className="field outlined">
          <span>{t("home.name")}*</span>
          <input autoFocus required value={named} onChange={(event) => setNamed(event.target.value)} onFocus={(event) => event.target.select()} />
        </label>
        {mayShare && (
          <label className="check-line">
            <input type="checkbox" checked={same} onChange={(event) => setSame(event.target.checked)} />
            {t("versions.samePeople")}
          </label>
        )}
        <label className="check-line">
          <input type="checkbox" checked={notesOut} onChange={(event) => setNotesOut(event.target.checked)} />
          {t("copy.dropNotes")}
        </label>
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={busy || !named.trim()}>{t("versions.makeCopy")}</button>
        </div>
      </form>
    </div>
  );
}
