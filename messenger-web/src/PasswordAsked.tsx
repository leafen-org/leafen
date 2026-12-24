// The password of a document kept shut by one, asked for in place of its
// pages, as the drive's preview asks for it.
import { useState } from "react";
import type { Words } from "./words";

export function PasswordAsked({ t, wrong, onGive }: { t: Words; wrong: boolean; onGive: (text: string) => void }) {
  const [text, setText] = useState("");
  return (
    <form className="m-document-shut" onSubmit={(event) => (event.preventDefault(), text && onGive(text))}>
      <h2>{t("fileShutTitle")}</h2>
      <p role={wrong ? "alert" : undefined}>{t(wrong ? "fileShutWrong" : "fileShutBody")}</p>
      <input type="password" autoComplete="off" autoFocus aria-label={t("fileShutPassword")} placeholder={t("fileShutPassword")} value={text}
        onChange={(event) => setText(event.target.value)} />
      <button type="submit" className="m-green" disabled={!text}>{t("fileShutOpen")}</button>
    </form>
  );
}
