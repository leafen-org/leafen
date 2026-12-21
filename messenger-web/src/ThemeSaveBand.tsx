// "변경 사항을 저장할까요?", as Slack's 환경설정 asks when one leaves 모양 or
// closes the window with a theme looked at and not saved: over the window,
// dimmed, a band at its foot — 변경 취소 draws the theme before again and
// stays, 계속 편집 goes back to looking, 변경사항 저장 keeps it and goes on
// where one was going. 계속 편집 has the focus, as Slack's.
import type { Words } from "./words";

export function ThemeSaveBand({ t, onDiscard, onKeepEditing, onSave }: { t: Words; onDiscard: () => void; onKeepEditing: () => void; onSave: () => void }) {
  return (
    <>
      <div className="m-pref-save-dim" role="presentation" onClick={onKeepEditing} />
      <div className="m-pref-save-band" role="alertdialog" aria-label={t("themeSaveAsk")}>
        <p><strong>{t("themeSaveAsk")}</strong> {t("themeSaveWhy")}</p>
        <div className="m-pref-save-buttons">
          <button type="button" className="m-red" onClick={onDiscard}>{t("appUndoEdits")}</button>
          <span />
          <button type="button" className="m-outline" autoFocus onClick={onKeepEditing}>{t("wfKeepEditing")}</button>
          <button type="button" className="m-green" onClick={onSave}>{t("saveChanges")}</button>
        </div>
      </div>
    </>
  );
}
