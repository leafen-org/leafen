// What an app's workflow asks before someone starts it: to be signed in to
// the services outside it works with, each on the service's own page.
import { onComingBack } from "@leafen/shared-web/comingBack";
import { useEffect, useRef, useState } from "react";

import { acted } from "../act";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { Words } from "../words";
import type { WorkflowProvider } from "../workflowsWire.generated";

export function Connect(props: { t: Words; which: Record<string, string>; onClose: () => void; onReady: () => void }) {
  const { t, which } = props;
  const [app, setApp] = useState("");
  const [providers, setProviders] = useState<WorkflowProvider[] | null>(null);
  const [why, setWhy] = useState("");
  const load = async () => {
    const answer = await callMethod("workflows.triggers.connect", which);
    setWhy(answer.ok ? "" : answer.error);
    if (!answer.ok) return;
    setApp(("app_name" in answer && answer.app_name) || "");
    const known = "providers" in answer ? answer.providers : [];
    setProviders(known);
    if (known.every((one) => one.connected)) signingIn.current = false;
  };
  // Read again as the reader comes back, at once each time while they sign in to a service on its own page.
  const signingIn = useRef(false);
  useEffect(() => {
    void load();
    return onComingBack(() => void load(), { expecting: () => signingIn.current });
  }, []);
  const go = async (key: string) => {
    signingIn.current = true;
    // Opened as it is pressed, so the browser lets it.
    const page = window.open("", "_blank");
    const answer = await acted("workflows.triggers.connect", { ...which, provider_key: key });
    if (page && answer.ok) {
      page.opener = null;
      page.location.href = "authorization_url" in answer ? answer.authorization_url : "";
    } else page?.close();
  };
  const ready = providers?.every((one) => one.connected) ?? false;
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-start" role="dialog" aria-label={t("wfConnectTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfConnectTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("wfConnectHelp", { app })}</p>
        {why && <p className="m-start-error" role="alert">{whyWords(t, why)}</p>}
        {providers?.map((one) => (
          <div key={one.provider_key} className="m-app-secret">
            <span>{one.provider_name}</span>
            {one.connected ? <span className="m-app-good"><I.Check size={14} /> {t("wfConnected")}</span>
              : <button type="button" className="m-plain m-small" onClick={() => void go(one.provider_key)}>{t("wfConnect")}</button>}
          </div>
        ))}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!ready} onClick={props.onReady}>{t("wfStart")}</button>
        </div>
      </div>
    </Over>
  );
}
