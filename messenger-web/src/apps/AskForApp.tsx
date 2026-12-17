// Asking the administrators for an app where only they install one: why it
// is wanted, and that it was asked for.
import { useState } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { Words } from "../words";

export function AskForApp({ t, id, requested, onAsked }: { t: Words; id: string; requested?: boolean; onAsked?: () => void }) {
  const [message, setMessage] = useState("");
  const [asked, setAsked] = useState(false);
  const [why, setWhy] = useState("");
  const ask = async () => {
    const answer = await callMethod("apps.requests.add", { app_id: id, message });
    setWhy(answer.ok ? "" : answer.error);
    if (answer.ok) (setAsked(true), onAsked?.());
  };
  if (requested || asked) return <p className="m-app-once" role="status"><I.Check size={14} /> {t("appAskedFor")}</p>;
  return (
    <form className="m-app-ask" onSubmit={(event) => (event.preventDefault(), void ask())}>
      <p>{t("appAskHelp")}</p>
      <textarea value={message} maxLength={1000} rows={2} aria-label={t("appAskWhy")} placeholder={t("appAskWhy")} onChange={(event) => setMessage(event.target.value)} />
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      <button type="submit" className="m-green">{t("appAskFor")}</button>
    </form>
  );
}
