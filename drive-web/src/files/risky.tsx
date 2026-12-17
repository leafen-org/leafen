// Files that could harm the computer they are downloaded to, when someone
// else put them in the drive: a program or an installer, an office file with
// macros, or one whose name hides what it is. The drive doesn't scan files,
// so it judges by the name a computer opens a file by, and says why; the
// person downloads it all the same where they choose to.
import type { DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { useDrive } from "../state";

export type Risk = "disguised" | "program" | "macros";

const program =
  /\.(exe|msi|msix|msixbundle|appx|appxbundle|bat|cmd|com|scr|pif|cpl|msc|ps1|psm1|vbs|vbe|jse|wsf|wsh|hta|jar|jnlp|lnk|url|scf|reg|inf|apk|app|command|workflow|dmg|pkg|iso|img|vhd|vhdx|deb|rpm|appimage|run)$/i;
const macros = /\.(docm|dotm|xlsm|xltm|xlam|xll|pptm|potm|ppam|ppsm|sldm)$/i;
/** An ending people know for a document, before the one that counts. */
const twice = /\.(pdf|docx?|xlsx?|pptx?|hwpx?|rtf|odt|ods|txt|csv|jpe?g|png|gif|webp|mp3|mp4|mov|zip|html?)[\s._]*\.[a-z0-9]+$/i;
/** Letters that turn the rest of a name around, or push its ending out of sight. */
const hidden = /[‪-‮⁦-⁩‎‏]|\s{8,}/;

/** Why a file someone else put here may harm, or null. */
export function riskOf(file: DriveFile): Risk | null {
  if (file.ownedByMe || (file.driveId && file.lastModifyingUser?.me) || file.mimeType.startsWith("application/vnd.google-apps.")) return null;
  const name = file.name.trim();
  const runs = program.test(name) || macros.test(name) || /x-msdownload|x-msdos-program|x-dosexec|x-ms-installer|vnd\.android\.package-archive/.test(file.mimeType);
  if (runs && (hidden.test(name) || twice.test(name))) return "disguised";
  if (hidden.test(name)) return "disguised";
  if (macros.test(name)) return "macros";
  return runs ? "program" : null;
}

export const riskWords = (risk: Risk): string => t(risk === "disguised" ? "risk.disguised" : risk === "macros" ? "risk.macros" : "risk.program");

/** Asks before files that may harm are downloaded. */
export function RiskDialog({ files, onDownload }: { files: DriveFile[]; onDownload: () => void }) {
  const { closeDialog } = useDrive();
  return (
    <Dialog
      title={t("risk.title")}
      actions={
        <>
          <button className="text-button" autoFocus onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button
            className="text-button primary"
            onClick={() => {
              closeDialog();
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
            <span>{riskWords(riskOf(file) ?? "program")}</span>
          </li>
        ))}
      </ul>
      {files.length > 6 && <p>{t("risk.more", { count: files.length - 6 })}</p>}
    </Dialog>
  );
}
