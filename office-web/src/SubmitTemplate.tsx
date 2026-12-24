// The Submit a template window: the file, whether a copy of it goes in its
// place and under what name, and the category — its picker the home's own
// Open a file.
import { useState } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { CaretDownIcon, CloseIcon } from "@leafen/shared-web/icons";
import { t } from "./i18n";
import { kindInfo, type HomeKind } from "./kinds";
import { OpenFile } from "./OpenFile";
import { categoryName } from "./OrganizationTemplates";
import { mayGive, submitTemplate, type OrganizationGallery } from "./organization";
import { saidOf } from "./refusals";

/** Where the guide tells of the gallery. */
const guide = "https://github.com/leafen-org/leafen/blob/main/docs/guide/office.md#templates";

export function SubmitTemplate({ kind, language, gallery, onClose, onDone }: {
  kind: HomeKind; language: string; gallery: OrganizationGallery; onClose: () => void; onDone: () => void;
}) {
  const [file, setFile] = useState<{ id: string; name: string } | null>(null);
  const [picking, setPicking] = useState(false);
  const [copy, setCopy] = useState(false);
  // The copy's name, the file's own till another is written.
  const [title, setTitle] = useState<string | null>(null);
  // A file the person may read and not share goes in as a copy of theirs.
  const [only, setOnly] = useState(false);
  const [category, setCategory] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const choose = async (chosen: { id: string; name: string }) => {
    setPicking(false);
    setFailed("");
    const may = await mayGive(chosen.id).catch(() => ({ canShare: true, canCopy: true }));
    if (!may.canCopy) return setFailed(t("gallery.cantCopy", { name: fileNameInLine(chosen.name) }));
    setFile(chosen);
    setOnly(!may.canShare);
    if (!may.canShare) setCopy(true);
  };
  const submit = async () => {
    if (!file) return;
    setBusy(true);
    try {
      await submitTemplate(file.id, category, copy, title?.trim());
      onDone();
    } catch (error) {
      setFailed(t("home.failed", { message: saidOf(error) }));
      setBusy(false);
    }
  };
  const organization = gallery.organizationName || t("gallery.organization");
  if (picking) {
    return <OpenFile kind={kind} language={language} onOpen={(chosen) => void choose(chosen)} onClose={() => setPicking(false)} />;
  }
  return (
    <div className="scrim" onClick={onClose}>
      <div className="dialog template-window in-kind" data-kind={kind} role="dialog" aria-modal="true" aria-labelledby="submit-title" onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && onClose()}>
        <h2 id="submit-title">{t("gallery.submit")}</h2>
        <p>{t("gallery.submitBody", { organization })} <a href={guide} target="_blank" rel="noreferrer noopener">{t("settings.learnMore")}</a></p>
        {gallery.submission === "MODERATED" && !gallery.canManage && <p className="muted">{t("gallery.submitWaits")}</p>}
        <div className="submit-file">
          {file ? (
            <span className="pill chosen-file">
              <span className={`kind-mark tiny kind-${kind}`} aria-hidden>{kindInfo[kind].mark}</span>
              <span className="row-words">{file.name}</span>
              <button className="round small" aria-label={t("pick.unchoose")} onClick={() => setFile(null)}><CloseIcon /></button>
            </span>
          ) : <button className="pill" autoFocus onClick={() => setPicking(true)}>{t("gallery.chooseFile")}</button>}
        </div>
        <label className="submit-copy">
          <input type="checkbox" role="switch" className="switch" checked={copy} disabled={only} onChange={(event) => setCopy(event.target.checked)} />{t("gallery.submitCopy")}
        </label>
        {only && <p className="muted small">{t("gallery.onlyCopy")}</p>}
        {copy && (
          <label className="submit-title">{t("gallery.copyTitle")}<input value={title ?? file?.name ?? ""} onChange={(event) => setTitle(event.target.value)} /></label>
        )}
        <span className="select submit-category">
          <select aria-label={t("gallery.category")} value={category} onChange={(event) => setCategory(event.target.value)}>
            <option value="" disabled>{t("gallery.category")}</option>
            {gallery.categories.map((one) => <option key={one.id} value={one.id}>{categoryName(one)}</option>)}
          </select>
          <CaretDownIcon size={16} />
        </span>
        {failed && <p role="alert">{failed}</p>}
        <div className="dialog-buttons">
          <button className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button className="pill primary" disabled={busy || !file || (!category && gallery.categories.length > 0)} onClick={() => void submit()}>{t("gallery.submitNow")}</button>
        </div>
      </div>
    </div>
  );
}
