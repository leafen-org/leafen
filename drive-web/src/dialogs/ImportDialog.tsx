// Importing from another drive, as the original's New › Import ▸: the
// person exports their files from the other drive as ZIPs — Google
// Takeout, Dropbox's or OneDrive's download — and gives them here; the drive
// unpacks them into a folder of its own where they are, keeping folders,
// names and times. Where an earlier import of the source made a folder, it
// goes on there, bringing only what changed, or into a new one — another
// account's files go in a folder of their own. The dialog only starts it:
// the panel at the page's foot (shell/Imports.tsx) follows it.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useEffect, useState } from "react";
import { api } from "../api";
import { saidOf } from "../refusals";
import { formatSize } from "../format";
import { earlierFolders, startImport, type ImportSource } from "../files/imports";
import { t, type MessageKey } from "../i18n";
import { useDrive } from "../state";
import { Dialog } from "./Dialog";

export const importSources: { source: ImportSource; label: MessageKey }[] = [
  { source: "googleDrive", label: "import.fromGoogleDrive" },
  { source: "dropbox", label: "import.fromDropbox" },
  { source: "oneDrive", label: "import.fromOneDrive" },
  { source: "sharePoint", label: "import.fromSharePoint" },
];

const steps: Record<ImportSource, { how: MessageKey; link: string }> = {
  googleDrive: { how: "import.howGoogleDrive", link: "https://takeout.google.com/settings/takeout/custom/drive" },
  dropbox: { how: "import.howDropbox", link: "https://www.dropbox.com/home" },
  oneDrive: { how: "import.howOneDrive", link: "https://onedrive.live.com/" },
  sharePoint: { how: "import.howSharePoint", link: "https://www.office.com/" },
};

export function ImportDialog({ source, folder }: { source: ImportSource; folder: string }) {
  const { closeDialog, about } = useDrive();
  const [folderName, setFolderName] = useState(folder === about.rootFolderId ? t("nav.myDrive") : "");
  useEffect(() => {
    if (folder !== about.rootFolderId) void api.get(folder).then((found) => setFolderName(found.name), () => undefined);
  }, [folder, about.rootFolderId]);
  const [earlier, setEarlier] = useState<{ id: string; name: string }[]>([]);
  /** The earlier import's folder it goes on in; null is a folder of its own. */
  const [into, setInto] = useState<string | null>(null);
  useEffect(() => {
    void earlierFolders(source, folder).then((found) => (setEarlier(found), setInto(found[0]?.id ?? null)), () => undefined);
  }, [source, folder]);
  const [archives, setArchives] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  const label = importSources.find((entry) => entry.source === source)?.label ?? "import.fromGoogleDrive";
  const start = async () => {
    setBusy(true);
    setFailed("");
    try {
      await startImport(source, folder, into, archives);
      closeDialog();
    } catch (error) {
      setFailed(saidOf(error));
      setBusy(false);
    }
  };
  return (
    <Dialog
      title={t(label)}
      actions={
        <>
          <button className="pill-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
          <button className="pill-button primary" disabled={!archives.length || busy} onClick={() => void start()}>{t("import.start")}</button>
        </>
      }
    >
      <ol className="import-steps">
        <li>
          {t(steps[source].how)}{" "}
          <a href={steps[source].link} target="_blank" rel="noreferrer noopener" className="link">{t("import.openSource")}</a>
        </li>
        <li>
          {t("import.pick")}
          <input type="file" accept=".zip,application/zip" multiple aria-label={t("import.pick")}
            onChange={(event) => setArchives(Array.from(event.target.files ?? []))} />
          {archives.length > 1 && (
            <div className="muted">{t("import.picked", { count: archives.length, size: formatSize(archives.reduce((sum, file) => sum + file.size, 0)) })}</div>
          )}
        </li>
        <li>
          {t("import.where", { folder: fileNameInLine(folderName) })}
          {earlier.length > 0 && (
            <div className="import-into" role="radiogroup" aria-label={t("import.where", { folder: folderName })}>
              {earlier.map((one) => (
                <label key={one.id}>
                  <input type="radio" name="import-into" checked={into === one.id} onChange={() => setInto(one.id)} />
                  <span>{t("import.intoEarlier", { name: fileNameInLine(one.name) })}</span>
                </label>
              ))}
              <label>
                <input type="radio" name="import-into" checked={into === null} onChange={() => setInto(null)} />
                <span>{t("import.intoNew")}</span>
              </label>
            </div>
          )}
        </li>
      </ol>
      <p className="dialog-text">{t("import.goesOn")}</p>
      {failed && <p role="alert">{t("toast.failed", { message: failed })}</p>}
    </Dialog>
  );
}
