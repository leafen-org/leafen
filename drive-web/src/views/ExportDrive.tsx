// Exporting one's drive: what it holds — all of My Drive, or the folders at its
// top picked in "Drive content options" — and one press that downloads it: one
// zip where it holds 2 GB or less, else parts of at most 2 GB, each downloaded
// on its own. The server gives each part's address for ten minutes, which the
// browser opens, so the archive goes straight to disk.
import { useEffect, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { api, FOLDER, quoted, saveFrom, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { formatSize } from "../format";
import { t } from "../i18n";
import { Icon } from "../icons";
import { refusalOf } from "../refusals";
import { useDrive } from "../state";

type Made = { export: string; part: number; downloadUrl: string; parts: { size: number; files: number }[] };

async function askExport(body: { folders?: string[]; export?: string; part?: number }): Promise<Made> {
  const response = await fetchSignedIn("/drive/takeout/v1/archive", {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body),
  });
  if (!response.ok) throw await refusalOf(response);
  return (await response.json()) as Made;
}

export function ExportDrive() {
  const { fail, openDialog } = useDrive();
  // The folders picked, or null for all of My Drive.
  const [folders, setFolders] = useState<DriveFile[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [made, setMade] = useState<Made | null>(null);
  const [taking, setTaking] = useState<number | null>(null);
  const start = () => {
    setBusy(true);
    setMade(null);
    askExport(folders ? { folders: folders.map((folder) => folder.id) } : {})
      .then((answer) => (answer.parts.length > 1 ? setMade(answer) : saveFrom(answer.downloadUrl)))
      .catch(fail)
      .finally(() => setBusy(false));
  };
  const takePart = (part: number) => {
    if (!made) return;
    setTaking(part);
    askExport({ export: made.export, part })
      .then((answer) => saveFrom(answer.downloadUrl))
      .catch(fail)
      .finally(() => setTaking(null));
  };
  return (
    <>
      <p className="settings-said">{t("settings.exportBody")}</p>
      <button className="outline-button settings-button export-what" onClick={() => openDialog(<DriveContent picked={folders} onPick={(next) => (setFolders(next), setMade(null))} />)}>
        <Icon name="list" size={18} />
        {folders ? t("settings.exportFolders", { count: folders.length }) : t("settings.exportAll")}
      </button>
      <div>
        <button className="outline-button settings-button" disabled={busy} onClick={start}>
          {t("settings.exportRun")}
        </button>
      </div>
      {made && (
        <div className="export-parts" role="group" aria-label={t("settings.exportParts", { count: made.parts.length })}>
          <p className="settings-said">{t("settings.exportParts", { count: made.parts.length })}</p>
          <ul>
            {made.parts.map((part, at) => (
              <li key={at}>
                <span>{t("settings.exportPart", { part: at + 1, count: made.parts.length })}</span>
                <span className="muted">{formatSize(part.size)}</span>
                <button className="text-button" disabled={taking !== null} onClick={() => takePart(at + 1)}>
                  {t("preview.download")}
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </>
  );
}

/**
 * "Drive content options": all of the drive, or, that turned off, only the files in the folders at
 * My Drive's top checked — all of them checked at first.
 */
function DriveContent({ picked, onPick }: { picked: DriveFile[] | null; onPick: (folders: DriveFile[] | null) => void }) {
  const { about, closeDialog, fail } = useDrive();
  const [folders, setFolders] = useState<DriveFile[] | null>(null);
  const [all, setAll] = useState(picked === null);
  const [checked, setChecked] = useState<Set<string>>(new Set(picked?.map((folder) => folder.id)));
  useEffect(() => {
    let live = true;
    void (async () => {
      const found: DriveFile[] = [];
      const q = `${quoted(about.rootFolderId)} in parents and mimeType = ${quoted(FOLDER)} and trashed = false and 'me' in owners`;
      for (let page: string | undefined, first = true; first || page; first = false) {
        const listed = await api.list(q, "name", page);
        found.push(...listed.files);
        page = listed.nextPageToken;
      }
      if (!live) return;
      setFolders(found);
      if (picked === null) setChecked(new Set(found.map((folder) => folder.id)));
    })().catch(fail);
    return () => void (live = false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const every = folders !== null && folders.every((folder) => checked.has(folder.id));
  const flip = (id: string) => setChecked((now) => {
    const next = new Set(now);
    if (!next.delete(id)) next.add(id);
    return next;
  });
  const done = () => {
    closeDialog();
    onPick(all ? null : (folders ?? []).filter((folder) => checked.has(folder.id)));
  };
  return (
    <Dialog
      title={t("settings.exportContent")}
      actions={
        <>
          <button className="text-button prompt-go" onClick={closeDialog}>{t("dialog.cancel")}</button>
          <button className="text-button prompt-go" disabled={!all && checked.size === 0} onClick={done}>{t("dialog.ok")}</button>
        </>
      }
    >
      <div className="export-content">
        <p className="settings-said">{t("settings.exportContentAbout")}</p>
        <label className="choice">
          <input type="checkbox" checked={all} onChange={(event) => setAll(event.target.checked)} />
          {t("settings.exportContentAll")}
        </label>
        {!all && <p className="settings-said muted">{t("settings.exportContentOnly")}</p>}
        <button className="text-button" disabled={all} onClick={() => setChecked(every ? new Set() : new Set(folders?.map((folder) => folder.id)))}>
          {t(every || all ? "settings.exportNone" : "settings.exportEvery")}
        </button>
        {(folders ?? []).map((folder) => (
          <label key={folder.id} className="choice">
            <input type="checkbox" disabled={all} checked={all || checked.has(folder.id)} onChange={() => flip(folder.id)} />
            {folder.name}
          </label>
        ))}
      </div>
    </Dialog>
  );
}
