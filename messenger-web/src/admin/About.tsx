// What the workspace is called, its picture, what it says of itself, and its
// address (Slack's workspace URL, /messenger/<domain>).
import { useEffect, useState } from "react";

import { callMethod } from "./adminCalls";
import { whyWords } from "../FailedLine";
import { AdminHead, type AdminShared } from "./AdminPage";
import { WorkspaceIconPart } from "./WorkspaceIconPart";

export default function About({ t, say, place }: AdminShared) {
  const [was, setWas] = useState<{ name: string; description: string; domain: string; url: string } | null>(null);
  const [name, setName] = useState("");
  const [about, setAbout] = useState("");
  const [domain, setDomain] = useState("");
  const [why, setWhy] = useState("");
  useEffect(() => {
    void callMethod("admin.teams.settings.info", { team_id: place }).then((answer) => {
      if (!answer.ok) return setWhy(answer.error);
      const team = answer.team as { name: string; description: string; domain: string; url: string };
      setWas(team);
      setName(team.name);
      setAbout(team.description);
      setDomain(team.domain);
    });
  }, [place]);
  const save = async () => {
    setWhy("");
    const changes: [string, Record<string, string>][] = [];
    if (name.trim() !== was?.name) changes.push(["admin.teams.settings.setName", { team_id: place, name: name.trim() }]);
    if (about.trim() !== was?.description) changes.push(["admin.teams.settings.setDescription", { team_id: place, description: about.trim() }]);
    if (domain.trim() !== was?.domain) changes.push(["admin.settings.setDomain", { team_id: place, domain: domain.trim() }]);
    for (const [method, args] of changes) {
      const answer = await callMethod(method, args);
      if (!answer.ok) return setWhy(answer.error);
    }
    setWas((now) => now && { ...now, name: name.trim(), description: about.trim(), domain: domain.trim(), url: now.url.slice(0, now.url.length - now.domain.length) + domain.trim() });
    say(t("adminSaved"));
  };
  return (
    <>
      <AdminHead title={t("adminAbout")} />
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      {was && (
        <form className="m-admin-about" onSubmit={(event) => (event.preventDefault(), void save())}>
          <div className="m-app-field">
            <span>{t("adminWorkspaceIcon")}</span>
            <WorkspaceIconPart t={t} place={place} workspace={was.name} upload={t("uploadPhoto")} />
          </div>
          <label className="m-app-field"><span>{t("adminWorkspaceName")}</span><input maxLength={80} value={name} onChange={(event) => setName(event.target.value)} /></label>
          <label className="m-app-field"><span>{t("adminWorkspaceAbout")}</span><input maxLength={250} value={about} onChange={(event) => setAbout(event.target.value)} /></label>
          <label className="m-app-field">
            <span>{t("adminWorkspaceUrl")}</span>
            <span className="m-admin-url">
              <span className="m-dim">{was.url.slice(0, was.url.length - was.domain.length)}</span>
              <input maxLength={21} value={domain} onChange={(event) => setDomain(event.target.value.toLowerCase())} />
            </span>
            <small className="m-dim">{t("adminWorkspaceUrlRule")}</small>
            <small className="m-dim">{t("adminWorkspaceUrlHelp")}</small>
          </label>
          <button type="submit" className="m-green"
            disabled={!name.trim() || !domain.trim() || (name.trim() === was.name && about.trim() === was.description && domain.trim() === was.domain)}>{t("save")}</button>
        </form>
      )}
    </>
  );
}
