// The password of a file kept shut by one, asked for in place of its pages: a
// PDF's, a Hangul file's or an Office one's.
import { useState } from "react";
import { t } from "../i18n";

export function PasswordAsked({ wrong, onGive }: { wrong: boolean; onGive: (text: string) => void }) {
  const [text, setText] = useState("");
  return (
    <form className="pv-card" onSubmit={(event) => (event.preventDefault(), text && onGive(text))}>
      <h2>{t("preview.passwordTitle")}</h2>
      <p>{t(wrong ? "preview.passwordWrong" : "preview.passwordBody")}</p>
      <input className="text-field" type="password" autoComplete="off" autoFocus aria-label={t("preview.password")} placeholder={t("preview.password")} value={text} onChange={(event) => setText(event.target.value)} />
      <button className="pill-button primary" disabled={!text}>
        {t("dialog.ok")}
      </button>
    </form>
  );
}
