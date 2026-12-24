// The console's groups: the company's groups, which the server keeps — its
// directory sends them, or its administrators make them — shown here with
// who is in each, what is set on it, and whether people find it in Drive
// and Office.
import { useEffect, useState } from "react";
import { t } from "../i18n";
import { adminApi, type AdminGroup, type AdminMember } from "./adminApi";
import { Filters, type Filtered } from "./Filters";
import { ConsoleLink, Crumbs, PageFoot, Photo } from "./parts";
import { everySection } from "./schema";
import { failed, usePages, type AdminData, type ScreenProps } from "./useAdmin";

export function Groups({ notify, open }: ScreenProps) {
  const [on, setOn] = useState<Filtered>({});
  const [size, setSize] = useState(20);
  const text = on.name?.value ?? "";
  const pages = usePages<AdminGroup>(JSON.stringify([text, size]), (pageToken) =>
    adminApi.groups({ text, pageToken, most: size }).then((answer) => ({ rows: answer.groups, nextPageToken: answer.nextPageToken })), notify);
  return (
    <>
      <Crumbs steps={[{ name: t("admin.groups") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("admin.groups")}</h2>
            <span>{t("admin.groups.showingAll")}</span>
            <a className="ac-link" href="/server/sso">{t("admin.groups.server")}</a>
          </header>
          <Filters filters={[{ id: "name", label: "admin.groups.name", kind: "text" }]} on={on} change={setOn} notify={notify} />
          <table className="ac-table">
            <thead><tr><th>{t("admin.groups.name")}</th><th className="number">{t("admin.groups.members")}</th><th>{t("admin.groups.found")}</th></tr></thead>
            <tbody>
              {pages.rows?.length === 0 && <tr><td colSpan={3} className="muted">{t(text ? "admin.groups.noneFound" : "admin.groups.none")}</td></tr>}
              {pages.rows?.map((group) => {
                const path = `groups/${encodeURIComponent(group.id)}`;
                return (
                  <tr key={group.id} className="ac-opens" onClick={() => open(path)}>
                    <td><ConsoleLink path={path}>{group.name}</ConsoleLink></td>
                    <td className="number">{group.directMembersCount}</td>
                    <td>{t(group.includeInGlobalAddressList ? "admin.groups.shown" : "admin.groups.hidden")}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <PageFoot pages={pages} size={size} setSize={setSize} />
        </section>
      </div>
    </>
  );
}

/** What is set on a group: the settings' names, each opening its section. */
function SetHere({ data, id }: { data: AdminData; id: string }) {
  const types = new Set(data.policies.filter((policy) => policy.policyQuery.group === `groups/${id}`).map((policy) => policy.setting.type.replace(/^settings\//, "")));
  const named = everySection.flatMap(({ section, path }) => section.groups.filter((group) => types.has(group.type)).map((group) => ({ path, name: t(group.title), type: group.type })));
  if (!named.length) return <p className="muted">{t("admin.groups.nothingSet")}</p>;
  return <>{named.map((each) => <p key={each.type}><ConsoleLink path={each.path}>{each.name}</ConsoleLink></p>)}</>;
}

export function GroupDetail({ data, notify, open, id }: ScreenProps & { id: string }) {
  const [group, setGroup] = useState<AdminGroup | null>(null);
  const [gone, setGone] = useState(false);
  const [size, setSize] = useState(20);
  useEffect(() => {
    let live = true;
    adminApi.group(id).then((read) => live && setGroup(read), () => live && setGone(true));
    return () => {
      live = false;
    };
  }, [id]);
  const pages = usePages<AdminMember>(`${id} ${size}`, (pageToken) =>
    adminApi.members(id, pageToken, size).then((answer) => ({ rows: answer.members, nextPageToken: answer.nextPageToken })), notify);
  const crumbs = <Crumbs steps={[{ path: "groups", name: t("admin.groups") }, { name: group?.name ?? "" }]} />;
  if (gone) return <>{crumbs}<p className="ac-page">{t("admin.groups.gone")}</p></>;
  if (!group) return crumbs;
  return (
    <>
      {crumbs}
      <div className="ac-columns">
        <aside className="ac-side ac-who">
          <div className="ac-who-head">
            <Photo name={group.name} size={50} />
            <div><h2>{group.name}</h2><p className="muted">{t("admin.groups.memberCount", { count: Number(group.directMembersCount) })}</p></div>
          </div>
          <label className="ac-choice ac-who-unit">
            <input type="checkbox" checked={group.includeInGlobalAddressList}
              onChange={(event) => adminApi.showGroup(group.id, event.target.checked).then((changed) => (setGroup(changed), notify(t("admin.saved"))), failed(notify))} />
            {t("admin.groups.find")}
          </label>
          <a className="ac-act" href="/server/sso">{t("admin.groups.server")}</a>
        </aside>
        <div className="ac-stack">
          <section className="ac-box ac-card"><h3>{t("admin.groups.set")}</h3><SetHere data={data} id={group.id} /></section>
          <section className="ac-box ac-list">
            <header className="ac-list-head"><h2>{t("admin.groups.members")}</h2></header>
            <table className="ac-table">
              <thead><tr><th>{t("admin.users.name")}</th><th>{t("admin.users.email")}</th><th>{t("admin.users.status")}</th></tr></thead>
              <tbody>
                {pages.rows?.length === 0 && <tr><td colSpan={3} className="muted">{t("admin.groups.noMembers")}</td></tr>}
                {pages.rows?.map((member) => (
                  <tr key={member.id} className={`ac-opens${member.status === "SUSPENDED" ? " muted" : ""}`} onClick={() => open(`users/${member.id}`)}>
                    <td><ConsoleLink path={`users/${member.id}`}>{member.name || member.email}</ConsoleLink></td>
                    <td>{member.email}</td>
                    <td>{t(member.status === "SUSPENDED" ? "admin.users.suspended" : "admin.users.active")}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <PageFoot pages={pages} size={size} setSize={setSize} />
          </section>
        </div>
      </div>
    </>
  );
}
