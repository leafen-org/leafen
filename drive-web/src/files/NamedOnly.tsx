// A folder the person sees the name of and no more: one whose access is
// limited, in a folder they see. Its row is greyed, and says how to get in.
import { FOLDER, type DriveFile } from "../api";
import { t } from "../i18n";
import "./details.css";

export const isNamedOnly = (file: DriveFile) => file.mimeType === FOLDER && file.inheritedPermissionsDisabled === true && file.capabilities?.canListChildren === false;

/** Its row: asking, at one press, is for an editor's access, which whoever may share the folder answers. */
export function NamedOnly({ onAsk }: { onAsk: () => void }) {
  return (
    <span className="named-only">
      <span>{t("access.namedOnly")}</span>
      <button className="text-button" onClick={(event) => (event.stopPropagation(), onAsk())} onDoubleClick={(event) => event.stopPropagation()}>
        {t("access.request")}
      </button>
    </span>
  );
}
