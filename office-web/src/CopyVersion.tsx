// The original's window for a copy, of the file or of one of its versions:
// the copy's name, the folder it goes in, and whether it is shared with the
// same people. The copy is made on the server of the bytes it holds and
// opens in a tab of its own. A copy of the file, as the original's Copy
// document, is offered the name the drive gives a copy (the whole name,
// "plan.docx의 사본") and keeps the file's ending after it ("plan.docx의
// 사본.docx", as the original's), takes the file's comments with it, which the window says, and offers
// sharing only to whom may share the file. A copy of a version takes the
// comments too, as the original's Copy version window says.
import { useCallback, useEffect, useState } from "react";
import { FolderIcon } from "@leafen/shared-web/icons";
import { copyVersion, folderOf } from "./api";
import { DriveDialog, type Folder } from "./DriveDialog";
import { nameParts } from "./copyName";
import { t } from "./i18n";
import { editorAddress, homeOf, type HomeKind } from "./kinds";
import { openOwnPlaceLater } from "@leafen/shared-web/ownPlaces";
import { whenOf, type Version } from "./versions";
import "./copy.css";
import { Said } from "./refusals";

/** The copy's name with the file's ending, unless the name chosen ends with it already. */
const withEnding = (name: string, ending: string) => (ending && !name.toLowerCase().endsWith(ending.toLowerCase()) ? `${name}${ending}` : name);

export function CopyVersion({ fileId, name, kind, mayShare = true, parent, version, language, settle, onClose, onFailed }: {
  fileId: string;
  name: string;
  /** The file's kind, which words the line on what a copy of it takes along. */
  kind?: HomeKind | null;
  /** Whether the person may share the file: the window then offers its people to the copy. */
  mayShare?: boolean;
  /** The folder the file is in, where the copy goes unless another is picked. */
  parent?: string;
  /** The version copied, or null for the file as it is now. */
  version: Version | null;
  language: string;
  /** Saves what an editor still has of the file before it is copied. */
  settle?: () => Promise<boolean>;
  onClose: () => void;
  onFailed: (error: unknown) => void;
}) {
  // The name is offered and changed without its ending, which the copy keeps.
  const { stem, ending } = nameParts(name);
  const [named, setNamed] = useState(() =>
    version ? t("versions.copyName", { name: stem, when: whenOf(version.modifiedTime, language) }) : t("keep.copyName", { name }));
  const [folder, setFolder] = useState<Folder | null>(null);
  const [picking, setPicking] = useState(false);
  const picked = useCallback(() => setPicking(false), []);
  useEffect(() => {
    let live = true;
    folderOf(parent).then((found) => live && setFolder((chosen) => chosen ?? found), () => undefined);
    return () => {
      live = false;
    };
  }, [parent]);
  const [same, setSame] = useState(false);
  const [busy, setBusy] = useState(false);
  const make = async () => {
    if (!named.trim() || !folder || busy) return;
    setBusy(true);
    const tab = openOwnPlaceLater();
    try {
      if (settle && !(await settle())) throw new Said(t("versions.unsaved"));
      const made = await copyVersion(fileId, version?.id ?? null, withEnding(named.trim(), ending), folder.id, same && mayShare, true);
      const kind = homeOf(made.mimeType);
      tab.to(kind ? editorAddress(kind, made.id) : `/drive/file/d/${encodeURIComponent(made.id)}/view`);
      onClose();
    } catch (error) {
      tab.no();
      onClose();
      onFailed(error);
    }
  };
  return (
    <div className="scrim">
      <form className="dialog copy-window" role="dialog" aria-modal="true" aria-labelledby="copy-title"
        onKeyDown={(event) => event.key === "Escape" && !picking && (event.stopPropagation(), onClose())}
        onSubmit={(event) => (event.preventDefault(), void make())}>
        <h2 id="copy-title">{t(version ? "versions.copyTitle" : "copy.title")}</h2>
        <label className="field outlined">
          <span>{t("home.name")}*</span>
          <input autoFocus required value={named} onChange={(event) => setNamed(event.target.value)} onFocus={(event) => event.target.select()} />
        </label>
        <p className="field-note">{t(kind === "document" ? "copy.commentsAndSuggestions" : "copy.comments")}</p>
        <div className="field">
          <span>{t("versions.folder")}</span>
          <button type="button" className="pill folder-chip" onClick={() => setPicking(true)}>
            <FolderIcon size={18} />
            {folder?.name ?? t("app.loading")}
          </button>
        </div>
        {mayShare && (
          <label className="check-line">
            <input type="checkbox" checked={same} onChange={(event) => setSame(event.target.checked)} />
            {t("versions.samePeople")}
          </label>
        )}
        <div className="dialog-buttons">
          <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
          <button type="submit" className="pill primary" disabled={busy || !folder || !named.trim()}>{t("versions.makeCopy")}</button>
        </div>
      </form>
      {picking && <DriveDialog fileId={fileId} which="folder" onClose={picked} onFolder={setFolder} />}
    </div>
  );
}
