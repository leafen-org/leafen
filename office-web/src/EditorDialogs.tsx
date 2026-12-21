// The windows an editor's own work opens over it: what a save would lose, a
// file left untouched with changes not yet in the drive, one let go of after
// that, and what the editors are, told once; and what its stage says in place
// of the file.
import { useEffect, useState } from "react";
import { closeFirstTimeWindow, firstTimeWindowClosed } from "@leafen/shared-web/earlyAccess";
import { idleRelease } from "./presence";
import { t, type MessageKey } from "./i18n";
import type { LostCell } from "./engine";

export type Keeping = "copy" | "original" | "cancel";

const minutes = Math.round(idleRelease / 60_000);

/** The cells a save would lose formatting in, named as Excel names them, a few of them. */
function cellNames(lost: LostCell[]): string {
  const named = lost.slice(0, 5).map(({ sheet, ref }) => `${/^[\p{L}\p{N}_]+$/u.test(sheet) ? sheet : `'${sheet.replaceAll("'", "''")}'`}!${ref}`);
  return lost.length > named.length ? `${named.join(", ")} …` : named.join(", ");
}

/** Asks how to save what the engine can't write back whole. */
export function AskKeeping({ lost, answer }: { lost: LostCell[]; answer: (how: Keeping) => void }) {
  return (
    <div className="scrim">
      <div className="dialog keep" role="dialog" aria-modal="true" aria-labelledby="keep-title" onKeyDown={(event) => event.key === "Escape" && (event.preventDefault(), answer("cancel"))}>
        <h2 id="keep-title">{t(lost.length ? "keep.title" : "keep.titleUnjudged")}</h2>
        <p>{lost.length ? t("keep.body", { cells: cellNames(lost) }) : t("keep.bodyUnjudged")}</p>
        <div className="keep-choices">
          <button className="keep-choice" autoFocus onClick={() => answer("copy")}>
            <strong>{t("keep.copy")}</strong>
            <span className="muted">{t("keep.copyHint")}</span>
          </button>
          <button className="keep-choice" onClick={() => answer("original")}>
            <strong>{t("keep.original")}</strong>
            <span className="muted">{t("keep.originalHint")}</span>
          </button>
        </div>
        <div className="dialog-buttons">
          <button className="pill" onClick={() => answer("cancel")}>{t("keep.cancel")}</button>
        </div>
      </div>
    </div>
  );
}

export function UnsavedAtIdle({ onKeep, onSave }: { onKeep: () => void; onSave: () => void }) {
  return (
    <div className="scrim">
      <div className="dialog" role="dialog" aria-modal="true" aria-labelledby="unsaved-title" onKeyDown={(event) => event.key === "Escape" && onKeep()}>
        <h2 id="unsaved-title">{t("presence.notSavedTitle")}</h2>
        <p>{t("presence.notSaved", { minutes })}</p>
        <div className="dialog-buttons">
          <button className="pill" onClick={onKeep}>{t("presence.keepEditing")}</button>
          <button className="pill primary" autoFocus onClick={onSave}>{t("presence.saveAgain")}</button>
        </div>
      </div>
    </div>
  );
}

export function Released() {
  return (
    <div className="scrim">
      <div className="dialog" role="dialog" aria-modal="true" aria-label={t("presence.resume")}>
        <p>{t("presence.released", { minutes })}</p>
        <div className="dialog-buttons">
          <button className="pill primary" autoFocus onClick={() => window.location.reload()}>{t("presence.resume")}</button>
        </div>
      </div>
    </div>
  );
}

// The introduction shows once an account, on whichever of its devices the person first opens an Office file: the account
// keeps that it was read, and this browser by the account (shared-web earlyAccess.tsx), so that another person here has it too.

/** Whether to introduce the editors, once the account has said, and the way to say they were introduced. */
export function useIntroduction(): [boolean, (shown: boolean) => void] {
  const [shown, setShown] = useState(false);
  useEffect(() => {
    const asked = new AbortController();
    void firstTimeWindowClosed("officeIntro", asked.signal)
      .then((closed) => !closed && !asked.signal.aborted && setShown(true), () => undefined);
    return () => asked.abort();
  }, []);
  return [shown, setShown];
}

export function Introduction({ onClose }: { onClose: () => void }) {
  const read = () => (closeFirstTimeWindow("officeIntro"), onClose());
  return (
    <div className="scrim">
      <div className="dialog" role="dialog" aria-modal="true" aria-label={t("intro.title")} onKeyDown={(event) => event.key === "Escape" && read()}>
        <h2>{t("intro.title")}</h2>
        <p>{t("intro.body")}</p>
        <div className="dialog-buttons">
          <button className="pill primary" autoFocus onClick={read}>{t("intro.ok")}</button>
        </div>
      </div>
    </div>
  );
}

/** Why the file isn't opened, with the way to it in the drive where there is one; or, before anything of it is drawn, that it comes. */
export function StageSaid({ fileId, said, loading }: { fileId: string; said: { key: MessageKey; values?: Record<string, string> } | null; loading: boolean }) {
  if (said) {
    return (
      <div className="office-message">
        <p>{t(said.key, said.values)}</p>
        {said.key !== "home.off" && <a className="pill" href={`/drive/file/d/${encodeURIComponent(fileId)}/view`}>{t("editor.openInDrive")}</a>}
      </div>
    );
  }
  return loading ? <div className="office-message">{t("app.loading")}</div> : null;
}
