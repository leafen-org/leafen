// What the workspace is, for every member of it: since when it is there, who
// looks after it, and how long what is said here is kept and who may read it.
import { useEffect, useState } from "react";

import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { whyWords } from "../FailedLine";
import { SelectField } from "../SelectField";
import { Avatar, WorkspaceIcon } from "../ui";
import type { Word } from "../words";
import { callMethod } from "./adminCalls";
import { AdminHead, type AdminShared } from "./AdminPage";
import "./thisWorkspace.css";

type Admin = { id: string; name: string; email?: string; role: string };
type Kept = { days: number; gone: boolean };
type About = { name: string; url: string; created: number; admins: Admin[]; kept: Record<string, Kept>; override: string };

const TABS = [["overview", "twOverview"], ["admins", "twAdmins"], ["kept", "twKept"]] as const;
const ROLES: Record<string, Word> = { primary_owner: "rolePrimaryOwner", owner: "roleOwner", admin: "roleAdmin" };
const RANK = ["primary_owner", "owner", "admin"];
// What is kept, each: its name, that it is kept for good or for some days, and what becomes of what was changed or deleted.
const KEPT: [string, Word, Word, Word, Word, Word][] = [
  ["public", "setRetentionPublic", "twKeptMessages", "twKeptMessagesDays", "twKeptEdits", "twKeptNoEdits"],
  ["private", "setRetentionPrivate", "twKeptMessages", "twKeptMessagesDays", "twKeptEdits", "twKeptNoEdits"],
  ["dms", "setRetentionDms", "twKeptMessages", "twKeptMessagesDays", "twKeptEdits", "twKeptNoEdits"],
  ["files", "twFiles", "twKeptFiles", "twKeptFilesDays", "twKeptDeleted", "twKeptNoDeleted"],
  ["canvases", "twCanvases", "twKeptFiles", "twKeptFilesDays", "twKeptDeleted", "twKeptNoDeleted"],
];

export default function ThisWorkspace({ t, language, place }: AdminShared) {
  const [tab, setTab] = useState<(typeof TABS)[number][0]>("overview");
  const [about, setAbout] = useState<About | null>(null);
  const [why, setWhy] = useState("");
  const [find, setFind] = useState("");
  const [by, setBy] = useState("role");
  useEffect(() => {
    void callMethod("workspaces.about").then((answer) => (answer.ok ? setAbout(answer as unknown as About) : setWhy(whyWords(t, answer.error))));
  }, [place, t]);
  const wanted = find.trim().toLowerCase();
  const admins = (about?.admins ?? []).filter((one) => [one.name, one.email].some((words) => words?.toLowerCase().includes(wanted)))
    .sort((a, b) => (by === "role" ? RANK.indexOf(a.role) - RANK.indexOf(b.role) : 0) || a.name.localeCompare(b.name, language, { sensitivity: "base" }));
  return (
    <>
      <AdminHead title={t("twTitle")} />
      <div className="m-tabs" role="tablist">
        {TABS.map(([id, word]) => <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>)}
      </div>
      {why && <p className="m-kit-wrong" role="alert">{why}</p>}
      {about && tab === "overview" && (
        <section className="m-this-workspace">
          <div className="m-this-head">
            <span className="m-workspace-icon"><WorkspaceIcon workspace={about.name} /></span>
            <span className="m-this-who"><strong>{about.name}</strong><bdi>{about.url}</bdi></span>
          </div>
          <dl>
            <dt>{t("twCreated")}</dt><dd>{new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(new Date(about.created * 1000))}</dd>
          </dl>
        </section>
      )}
      {about && tab === "admins" && (
        <section className="m-this-workspace">
          <div className="m-admin-bar">
            <SelectField small label={t("twSort")} value={by} onChange={setBy} options={[{ value: "role", label: t("adminRole") }, { value: "name", label: t("adminName") }]} />
            <input value={find} placeholder={t("twFind")} aria-label={t("twFind")} onChange={(event) => setFind(event.target.value)} />
          </div>
          <ul className="m-this-admins">
            {admins.map((one) => (
              <li key={one.id}>
                <Avatar name={one.name} size={36} id={one.id} />
                <span className="m-this-who"><strong>{one.name}</strong>{one.email && <small className="m-dim">{one.email}</small>}</span>
                <span className="m-this-role">{t(ROLES[one.role] ?? "roleAdmin")}</span>
              </li>
            ))}
          </ul>
          {admins.length === 0 && <p className="m-empty">{t("kitNone")}</p>}
        </section>
      )}
      {about && tab === "kept" && (
        <section className="m-this-workspace">
          <h2>{t("twKeptAsk")}</h2>
          <p>{t("twKeptHelp")}</p>
          <dl className="m-this-kept">
            {KEPT.map(([id, name, good, days, gone, notGone]) => {
              const one = about.kept[id] ?? { days: 0, gone: false };
              return <div key={id}><dt>{t(name)}</dt><dd>{joinSentences([one.days > 0 ? t(days, { count: one.days }) : t(good), t(one.gone ? gone : notGone)])}</dd></div>;
            })}
          </dl>
          {about.override !== "none" && <p>{t(about.override === "admin" ? "twOverrideAdmin" : "twOverrideMember")}</p>}
          <h2>{t("twReadAsk")}</h2>
          <dl className="m-this-kept">
            <div><dt>{t("twReadPublic")}</dt><dd>{t("twReadPublicHelp")}</dd></div>
            <div><dt>{t("twReadPrivate")}</dt><dd>{t("twReadPrivateHelp")}</dd></div>
          </dl>
        </section>
      )}
    </>
  );
}
