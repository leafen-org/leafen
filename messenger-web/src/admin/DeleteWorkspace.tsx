// Deleting the workspace, as Slack's own page: what it means, ticked one by
// one, and then the person proves again that it is them, in the window every
// service shares (shared-web/reauthWindow) where Slack asks its password.
import { useEffect, useState } from "react";
import { askReauth } from "@leafen/shared-web/reauthWindow";
import { REAUTH_REQUIRED } from "@leafen/shared-web/reauth";

import { callMethod, callProven } from "./adminCalls";
import { whyWords } from "../FailedLine";
import { AdminHead, type AdminShared } from "./AdminPage";

export default function DeleteWorkspace({ t, language, workspace, onPart }: AdminShared) {
  const [apps, setApps] = useState<number | null>(null);
  const [action, setAction] = useState("");
  const [known, setKnown] = useState([false, false]);
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  useEffect(() => {
    void callMethod("admin.workspace.deletion").then((answer) => {
      if (!answer.ok) return setWhy(whyWords(t, answer.error));
      if (!answer.can_delete) return setWhy(t("wsDeleteOwner"));
      setApps(Number(answer.apps ?? 0));
      setAction(String(answer.action));
    });
  }, [t]);
  const ready = apps !== null && known[0] && (apps === 0 || known[1]);
  const remove = async () => {
    const proof = await askReauth({ action, title: t("wsDeleteAsk", { name: workspace }), words: t("wsDeleteForGood"), confirm: t("wsDeleteConfirm"), danger: true, language });
    if (proof === null) return;
    setGoing(true);
    setWhy("");
    const answer = await callProven("admin.workspace.delete", {}, proof);
    setGoing(false);
    if (answer.ok) window.location.assign(import.meta.env.BASE_URL);
    else setWhy(answer.error === REAUTH_REQUIRED ? t("wsDeleteAgain") : whyWords(t, answer.error));
  };
  const tick = (at: number, words: string) => (
    <label className="m-preferences-choice">
      <input type="checkbox" checked={known[at]} onChange={() => setKnown(known.map((one, i) => (i === at ? !one : one)))} />
      <span>{words}</span>
    </label>
  );
  return (
    <>
      <AdminHead title={t("wsDeleteTitle", { name: workspace })} />
      <div className="m-delete-warning">
        <strong>{t("wsDeleteNote")}</strong>
        <p>
          {t("wsDeleteRename")} <button type="button" className="m-link-button" onClick={() => onPart("about")}>{t("wsDeleteRenameLink")}</button>
        </p>
        <p>
          {t("wsDeleteExport")} <button type="button" className="m-link-button" onClick={() => onPart("export")}>{t("wsDeleteExportLink")}</button>
        </p>
      </div>
      <section className="m-delete-card">
        <h2>{t("wsDeleteCheck")}</h2>
        {apps !== null && (
          <>
            {tick(0, t("wsDeleteKnowAll"))}
            {apps > 0 && tick(1, t("wsDeleteKnowApps", { count: apps }))}
          </>
        )}
        {why && <p className="m-kit-wrong" role="alert">{why}</p>}
        <div className="m-delete-buttons">
          <button type="button" className="m-red" disabled={!ready || going} onClick={() => void remove()}>{t("wsDeleteYes")}</button>
          <button type="button" className="m-outline" onClick={() => onPart("rules")}>{t("cancel")}</button>
        </div>
      </section>
    </>
  );
}
