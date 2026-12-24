// Files that could harm the computer they are downloaded to: a program or an
// installer, a script, an office file with macros, or one whose name hides
// what it is. The drive doesn't scan files, so it judges by the name a
// computer opens a file by, and says why; the person downloads it all the
// same where they choose to. Of one downloaded alone that runs as it is
// opened the drive asks whoever put it there; of the rest, which are a
// person's everyday files too, only where someone else did.
import { useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { FOLDER, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDriveIfAny } from "../state";

export type Risk = "disguised" | "program" | "macros";

/** Programs, installers and what starts one. */
const program =
  /\.(exe|msi|bat|cmd|com|scr|pif|cpl|msc|ps1|vbs|vbe|jse|wsf|wsh|lnk|reg|inf|apk|app|command|workflow|dmg|pkg|img|deb|rpm|run)$/i;
/** Those a person asks nothing about in their own files. */
const packed = /\.(msix|msixbundle|appx|appxbundle|psm1|hta|jar|jnlp|url|scf|iso|vhd|vhdx|appimage)$/i;
/** What a program on the computer runs, or opens with the scripts in it: asked about as it is downloaded, with nothing said of it before. */
const script = /\.(py|pyc|pyw|pl|rb|js|sh|bash|csh|ksh|vb|bas|sct|xml|xsl|mht|chm|hlp|msp|mst|action|application|desktop)$/i;
const macros = /\.(docm|dotm|xlsm|xltm|xlam|xll|pptm|potm|ppam|ppsm|sldm)$/i;
/** An ending people know for a document, before the one that counts. */
const twice = /\.(pdf|docx?|xlsx?|pptx?|hwpx?|rtf|odt|ods|txt|csv|jpe?g|png|gif|webp|mp3|mp4|mov|zip|html?)[\s._]*\.[a-z0-9]+$/i;
/** Letters that turn the rest of a name around, or push its ending out of sight. */
const hidden = /[‪-‮⁦-⁩‎‏]|\s{8,}/;

/** Why a file someone else put here may harm, or null. */
export function riskOf(file: DriveFile): Risk | null {
  if (file.ownedByMe || (file.driveId && file.lastModifyingUser?.me) || file.mimeType.startsWith("application/vnd.google-apps.")) return null;
  const name = file.name.trim();
  const runs = program.test(name) || packed.test(name) || macros.test(name) || /x-msdownload|x-msdos-program|x-dosexec|x-ms-installer|vnd\.android\.package-archive/.test(file.mimeType);
  if (runs && (hidden.test(name) || twice.test(name))) return "disguised";
  if (hidden.test(name)) return "disguised";
  if (macros.test(name)) return "macros";
  return runs ? "program" : null;
}

/** Those to ask about before they are downloaded: each that riskOf warns of, and one alone whose name says it runs, whoever's it is. */
export function askedBefore(files: DriveFile[]): DriveFile[] {
  const [one, ...more] = files;
  const alone = one && more.length === 0 && one.mimeType !== FOLDER && one.shortcutDetails?.targetMimeType !== FOLDER;
  return alone && (program.test(one.name.trim()) || script.test(one.name.trim())) ? files : files.filter(riskOf);
}

export const riskWords = (risk: Risk): string => t(risk === "disguised" ? "risk.disguised" : risk === "macros" ? "risk.macros" : "risk.program");

/** What is said of one asked about: why someone else's may harm, or that files named so run as they are opened. */
const askedWords = (file: DriveFile): string => {
  const risk = riskOf(file);
  return risk ? riskWords(risk) : t("risk.runs");
};

/** Asks before files that may harm are downloaded. `onClose`: where it isn't the drive's own dialog, what closes it. */
export function RiskDialog({ files, onDownload, onClose }: { files: DriveFile[]; onDownload: () => void; onClose?: () => void }) {
  const drive = useDriveIfAny();
  const close = onClose ?? drive?.closeDialog ?? (() => undefined);
  return (
    <Dialog
      wide="risk"
      onItself
      onClose={close}
      title={
        <>
          <span data-dialog-name>{t("risk.title")}</span>
          <button className="icon-button small risk-close" aria-label={t("dialog.close")} onClick={close}>
            <Icon name="close" size={20} />
          </button>
        </>
      }
      actions={
        <>
          <button className="text-button" onClick={close}>
            {t("dialog.cancel")}
          </button>
          <button
            className="text-button primary"
            onClick={() => {
              close();
              onDownload();
            }}
          >
            {t("risk.downloadAnyway")}
          </button>
        </>
      }
    >
      <ul className="risk-list">
        {files.slice(0, 6).map((file) => (
          <li key={file.id}>
            <b>{file.name}</b>
            <span>{askedWords(file)}</span>
          </li>
        ))}
      </ul>
      {files.length > 6 && <p>{t("risk.more", { count: files.length - 6 })}</p>}
    </Dialog>
  );
}

/** Asking where the drive's own dialog can't: over another window, or where no one is signed in. Answers the window, while it asks, and the way to begin a download. */
export function useAskedFirst(): [ReactNode, (files: DriveFile[], download: () => void) => void] {
  const [asking, setAsking] = useState<{ files: DriveFile[]; download: () => void } | null>(null);
  const begin = (files: DriveFile[], download: () => void) => {
    const risky = askedBefore(files);
    if (risky.length) setAsking({ files: risky, download });
    else download();
  };
  const close = () => setAsking(null);
  const over = asking && createPortal(
    // Escape stops here, so the window under it stays open.
    <div onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), close())}>
      <RiskDialog files={asking.files} onDownload={asking.download} onClose={close} />
    </div>,
    document.body,
  );
  return [over, begin];
}
