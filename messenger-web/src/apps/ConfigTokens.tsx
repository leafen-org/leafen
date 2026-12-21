// "Your App Configuration Tokens" below the apps one looks after, as Slack's
// app settings have them: Generate Token asks for one of the person's
// workspaces and makes the token apps.manifest.* and the Slack CLI's tools
// are called with, and the refresh token it is got anew with — shown here
// as they are made, for the server keeps no copy it could show again.
import { copyText } from "@leafen/shared-web/copyText";
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import { GuideLink } from "../guide";
import * as I from "../icons";
import type { Words } from "../words";

type Place = { id: string; name: string; icon?: { image_132?: string } };
type Made = { team: string; token: string; refresh: string };

function Copyable({ t, label, value }: { t: Words; label: string; value: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="m-config-token">
      <span className="m-dim">{label}</span>
      <code>{value}</code>
      <button type="button" className="m-plain m-small" onClick={() => void copyText(value).then(setCopied)}>{copied ? t("copied") : t("copy")}</button>
    </div>
  );
}

function Generate({ t, onClose, onMade }: { t: Words; onClose: () => void; onMade: (made: Made) => void }) {
  const [places, setPlaces] = useState<Place[] | null>(null);
  const [picked, setPicked] = useState("");
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  useEffect(() => {
    void callMethod("client.teams", { include_icon: "true" }).then((answer) => (answer.ok ? setPlaces((answer.teams as Place[]) ?? []) : setWhy(answer.error)));
  }, []);
  const generate = async () => {
    setGoing(true);
    setWhy("");
    const answer = await callMethod("apps.configTokens.create", { team_id: picked });
    setGoing(false);
    if (!answer.ok) return setWhy(answer.error);
    onMade({ team: places?.find((one) => one.id === picked)?.name ?? picked, token: String(answer.token), refresh: String(answer.refresh_token) });
  };
  return (
    <Over onClose={onClose}>
      <form className="m-modal m-config-generate" role="dialog" aria-label={t("configGenerateTitle")} onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && onClose()} onSubmit={(event) => (event.preventDefault(), void generate())}>
        <div className="m-dialog-head">
          <h2>{t("configGenerateTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-app-field">
          <span>{t("configWorkspace")}</span>
          <select autoFocus value={picked} onChange={(event) => setPicked(event.target.value)}>
            <option value="" disabled>{t("configPickWorkspace")}</option>
            {(places ?? []).map((one) => <option key={one.id} value={one.id}>{one.name}</option>)}
          </select>
        </label>
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("close")}</button>
          <button type="submit" className="m-green" disabled={!picked || going} aria-busy={going || undefined}>{t("configGenerate")}</button>
        </div>
      </form>
    </Over>
  );
}

export function ConfigTokens({ t }: { t: Words }) {
  const [asking, setAsking] = useState(false);
  const [made, setMade] = useState<Made[]>([]);
  return (
    <section className="m-config-tokens">
      <div className="m-config-head">
        <div>
          <h2>{t("configTokens")}</h2>
          <GuideLink to="apps-and-bots">{t("configLearn")}</GuideLink>
        </div>
        <button type="button" className="m-plain" onClick={() => setAsking(true)}>{t("configGenerateToken")}</button>
      </div>
      {made.map((one, at) => (
        <div key={at} className="m-config-made">
          <strong>{one.team}</strong>
          <Copyable t={t} label={t("configAccessToken")} value={one.token} />
          <Copyable t={t} label={t("configRefreshToken")} value={one.refresh} />
        </div>
      ))}
      {asking && <Generate t={t} onClose={() => setAsking(false)} onMade={(one) => (setAsking(false), setMade((now) => [one, ...now.filter((old) => old.team !== one.team)]))} />}
    </section>
  );
}
