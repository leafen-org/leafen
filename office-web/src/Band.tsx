// The line under an editor's head: why the file is read and not edited, that
// the one who held it is done, or what happened to it — with what the person
// can do about it. One for every editor.
import { useState } from "react";
import { CloseIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import type { SaveFailure } from "./saveFailure";
import { outsideAddress } from "./kinds";
import { holderNote, type Holder } from "./presence";
import { closable } from "./reopen";

export function Band({ fileId, failing, free, banner, said = "", holder, keptApart, failure, onHere, onClose }: {
  fileId: string;
  /** Why what was changed isn't saved: said over anything else, till it is. */
  failing?: SaveFailure | null;
  /** Whoever held the file let it go, and no one has taken it since. */
  free: boolean;
  banner: MessageKey | null;
  /** What is said where there is no banner: what the file's maker holds back of it. */
  said?: string;
  /** Who holds the file while it is read; undefined before it is known. */
  holder: Holder | null | undefined;
  /** What the person had changed before the file was taken is in a copy. */
  keptApart: boolean;
  /** Why the editor gave way, kept on the page for whoever looks into it. */
  failure?: string;
  /** Takes the file from the person's own other window or device — not from an outside editor, which would lose what it hasn't saved. */
  onHere: () => Promise<boolean>;
  onClose: () => void;
}) {
  const [busy, setBusy] = useState(false);
  if (free) {
    return (
      <div className="office-banner" role="alert">
        {t("presence.free")}{" "}
        <button className="pill primary" onClick={() => window.location.reload()}>{t("presence.editNow")}</button>
      </div>
    );
  }
  if (failing) {
    return (
      <div className="office-banner" role="alert">
        {t(failing.why)}{" "}
        {failing.go && <a className="pill" href={failing.go.at} target="_blank" rel="noopener">{t(failing.go.label)}</a>}
      </div>
    );
  }
  if (!banner) return said ? <div className="office-banner" role="note">{said}</div> : <div />;
  const here = async () => {
    setBusy(true);
    if (await onHere().catch(() => false)) return window.location.reload();
    setBusy(false);
  };
  const held = banner === "editor.lockedElsewhere" && holder !== undefined;
  return (
    <div className="office-banner" role="alert" data-error={failure || undefined}>
      {held ? holderNote(holder) : t(banner)}
      {held && keptApart && ` ${t("editor.keptApart")}`}
      {held && holder?.me && !holder.outsideEditor && <button className="pill" disabled={busy} onClick={() => void here()}>{t("presence.editHere")}</button>}
      {held && holder?.outsideEditor && (
        <a className="pill" href={outsideAddress(holder.outsideEditor.id, fileId)}>{t("presence.joinIn", { editor: holder.outsideEditor.name })}</a>
      )}
      {closable.has(banner) && (
        <button className="round small" aria-label={t("comments.close")} onClick={onClose}>
          <CloseIcon />
        </button>
      )}
    </div>
  );
}
