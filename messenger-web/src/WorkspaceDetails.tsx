// The workspace's name and address, edited from the card at the head of its
// menu; its picture has a window of its own, a link away (SetupLogo.tsx). What
// it says of itself is on its admin page beside them (admin/About.tsx).
import { useEffect, useState } from "react";

import { teamHere } from "./address";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { SetupLogo } from "./SetupLogo";
import type { Words } from "./words";
import "./workspaceDetails.css";

// The most a name holds, and an address's own part.
const NAME_MOST = 80;
const DOMAIN_MOST = 21;

export function WorkspaceDetails({ t, workspace, onClose }: { t: Words; workspace: string; onClose: () => void }) {
  const [was, setWas] = useState<{ name: string; domain: string; url: string } | null>(null);
  const [name, setName] = useState(workspace);
  const [domain, setDomain] = useState("");
  const [why, setWhy] = useState("");
  const [saving, setSaving] = useState(false);
  const [picturing, setPicturing] = useState(false);
  useEffect(() => {
    void callMethod("admin.teams.settings.info", { team_id: teamHere() }).then((answer) => {
      if (!answer.ok) return setWhy(answer.error);
      setWas(answer.team as { name: string; domain: string; url: string });
      setDomain(String((answer.team as { domain: string }).domain));
    });
  }, []);
  const named = name.trim(), at = domain.trim();
  const other = Boolean(was && named && at && (named !== was.name || at !== was.domain));
  const save = async () => {
    if (!was || !other) return;
    setSaving(true);
    setWhy("");
    const team = { team_id: teamHere() };
    const renamed = named === was.name || (await callMethod("admin.teams.settings.setName", { ...team, name: named }));
    const moved = renamed === true || renamed.ok ? at === was.domain || (await callMethod("admin.settings.setDomain", { ...team, domain: at })) : renamed;
    setSaving(false);
    if (moved === true || moved.ok) onClose();
    else setWhy(moved.error);
  };
  if (picturing) return <SetupLogo t={t} workspace={workspace} onClose={onClose} />;
  return (
    <Over onClose={onClose}>
      <form className="m-modal m-workspace-details" role="dialog" aria-label={t("adminAbout")} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-dialog-head">
          <h2>{t("adminAbout")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("workspaceDetailsHelp")}</p>
        <label className="m-field-label" htmlFor="m-workspace-name">{t("adminWorkspaceName")}</label>
        <div className="m-name-field">
          <input id="m-workspace-name" autoFocus maxLength={NAME_MOST} value={name} onChange={(event) => setName(event.target.value)} />
          <span className="m-name-left">{NAME_MOST - name.length}</span>
        </div>
        <label className="m-field-label" htmlFor="m-workspace-url">{t("adminWorkspaceUrl")}</label>
        <div className="m-name-field m-workspace-url" dir="ltr">
          <span>{was?.url.slice(0, was.url.length - was.domain.length)}</span>
          <input id="m-workspace-url" maxLength={DOMAIN_MOST} disabled={!was} value={domain} onChange={(event) => setDomain(event.target.value.toLowerCase())} />
        </div>
        <p className="m-field-help">{t("adminWorkspaceUrlRule")}</p>
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-link-button m-workspace-logo-way" onClick={() => setPicturing(true)}>{t("setupLogoTitle")}</button>
          <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!other || saving} aria-busy={saving}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
