// The left side of the console's pages for a service: a card with its mark
// and name, and under them whom its settings are shown for — a person, one
// of the company's groups or a unit, one of the three open at a time — or,
// where there is no one to choose, how it stands.
import { useState, type ReactNode } from "react";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import type { AdminGroup, AdminUser } from "./adminApi";
import { PersonField, UnitTree } from "./parts";
import { bareId, policiesOnGroups, policyOn, type AdminData, type Notify } from "./useAdmin";

/** Whom a section's settings are shown and set for; a person's are only shown, and everyone is a service's status's alone. */
export type Target = { kind: "everyone" } | { kind: "unit"; id: string } | { kind: "group"; group: AdminGroup } | { kind: "user"; user: AdminUser };

/** What a page of settings is of. */
export type Subject = { name: string; icon: IconName };

export function SideCard({ subject, children }: { subject: Subject; children?: ReactNode }) {
  return (
    <aside className="ac-side">
      <div className="ac-side-head"><span className="ac-side-mark"><Icon name={subject.icon} size={28} /></span><h2>{subject.name}</h2></div>
      {children}
    </aside>
  );
}

type Part = "users" | "groups" | "units";

export function Targets({ data, target, choose, types, parts, everyone, notify }: {
  data: AdminData; target: Target; choose: (target: Target) => void; types: string[]; parts: Part[]; everyone: boolean; notify: Notify;
}) {
  const [open, setOpen] = useState<Part | null>("units");
  const titles = { users: t("admin.users"), groups: t("admin.groups"), units: t("admin.units") };
  return (
    <>
      {everyone && (
        <button className={`ac-everyone${target.kind === "everyone" ? " current" : ""}`} aria-current={target.kind === "everyone"} onClick={() => choose({ kind: "everyone" })}>{t("admin.everyone")}</button>
      )}
      {/* The original's well under the name, each part's way in turned beside its name. */}
      <div className="ac-parts">
        {parts.map((part) => (
          <section key={part} className="ac-part">
            <button className="ac-part-head" aria-expanded={open === part} disabled={parts.length === 1} onClick={() => setOpen(open === part ? null : part)}>
              {parts.length > 1 && <Icon name={open === part ? "down" : "right"} size={18} />}
              <span className="grow">{titles[part]}</span>
            </button>
            {open === part && (
              <div className="ac-part-body">
                {part === "users" && (
                  <PersonField value={target.kind === "user" ? target.user : null} label={t("admin.users.pick")} notify={notify}
                    onChange={(user) => choose(user ? { kind: "user", user } : { kind: "unit", id: bareId(data.root) })} />
                )}
                {part === "groups" && <GroupChoice data={data} target={target} choose={choose} types={types} />}
                {part === "units" && (
                  <UnitTree data={data} current={target.kind === "unit" ? target.id : null} choose={(id) => choose({ kind: "unit", id })}
                    marked={(id) => id !== bareId(data.root) && types.some((type) => policyOn(data, id, type))} />
                )}
              </div>
            )}
          </section>
        ))}
      </div>
    </>
  );
}

/** The groups something of the section is set on, and the rest by name. */
function GroupChoice({ data, target, choose, types }: { data: AdminData; target: Target; choose: (target: Target) => void; types: string[] }) {
  const [text, setText] = useState("");
  if (!data.groups.length) return <p className="muted small">{t("admin.groups.none")}<br />{t("admin.groups.why")}</p>;
  const wanted = text.trim().toLowerCase();
  const chosen = target.kind === "group" ? target.group.id : "";
  const marked = new Set(types.flatMap((type) => policiesOnGroups(data, type).map(({ group }) => group.id)));
  const shown = wanted ? data.groups.filter((group) => group.name.toLowerCase().includes(wanted)).slice(0, 20) : data.groups.filter((group) => marked.has(group.id) || group.id === chosen);
  return (
    <div className="ac-tree">
      <label className="ac-pill-search">
        <Icon name="search" size={20} />
        <input type="search" value={text} onChange={(event) => setText(event.target.value)} placeholder={t("admin.groups.search")} aria-label={t("admin.groups.search")} />
      </label>
      {wanted && shown.length === 0 && <p className="muted small">{t("admin.groups.noneFound")}</p>}
      {shown.map((group) => (
        <span key={group.id} className={`ac-unit-row${group.id === chosen ? " current" : ""}`}>
          <button className="ac-unit" aria-current={group.id === chosen} onClick={() => (setText(""), choose({ kind: "group", group }))}>{group.name}</button>
          {marked.has(group.id) && <span className="ac-dot" role="img" title={t("admin.groups.overrides")} aria-label={t("admin.groups.overrides")} />}
        </span>
      ))}
    </div>
  );
}
