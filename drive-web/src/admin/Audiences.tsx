// The console's target audiences: people and company groups a file is
// shared with all at once, beside the whole organization, which is the one
// there always is; and one audience's page, with its members.
import { useEffect, useState } from "react";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { adminApi, type AudienceMember, type TargetAudience } from "./adminApi";
import { called, ConsoleLink, Crumbs, PersonField, Photo } from "./parts";
import { failed, type AdminData, type Notify, type ScreenProps } from "./useAdmin";

type Whole = TargetAudience & { members: AudienceMember[] };

const about = (audience: TargetAudience) => (audience.everyone ? t("admin.audiences.everyone") : audience.description);

export function Audiences({ data, reload, notify, open }: ScreenProps) {
  const [making, setMaking] = useState(false);
  return (
    <>
      <Crumbs steps={[{ name: t("admin.audiences.title") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("admin.audiences.title")}</h2>
            <span>{t("admin.audiences.showingAll")}</span>
            <button className="ac-link" onClick={() => setMaking(true)}>{t("admin.audiences.create")}</button>
          </header>
          <p className="ac-hint"><Icon name="info" size={18} /><span>{t("admin.audiences.about")} <ConsoleLink path="managedsettings/sharing">{t("admin.audiences.apply")}</ConsoleLink></span></p>
          <table className="ac-table">
            <thead><tr><th>{t("admin.users.name")}</th><th className="number">{t("admin.audiences.members")}</th><th>{t("admin.unit.description")}</th></tr></thead>
            <tbody>
              {data.audiences.map((audience) => {
                const path = `targetaudiences/${encodeURIComponent(audience.id)}`;
                return (
                  <tr key={audience.id} className="ac-opens" onClick={() => open(path)}>
                    <td><ConsoleLink path={path}>{audience.name}</ConsoleLink></td>
                    <td className="number">{audience.directMembersCount.toLocaleString()}</td>
                    <td>{about(audience)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
      </div>
      {making && <AudienceDialog close={() => setMaking(false)} notify={notify} done={(audience) => (reload("audiences"), open(`targetaudiences/${encodeURIComponent(audience.id)}`))} />}
    </>
  );
}

export function AudienceDetail({ data, reload, notify, open, id }: ScreenProps & { id: string }) {
  const [audience, setAudience] = useState<Whole | null>(null);
  const [gone, setGone] = useState(false);
  const [doing, setDoing] = useState<"edit" | "add" | "delete" | null>(null);
  useEffect(() => {
    let live = true;
    adminApi.audience(id).then((read) => live && setAudience(read), () => live && setGone(true));
    return () => {
      live = false;
    };
  }, [id]);
  const crumbs = <Crumbs steps={[{ path: "targetaudiences", name: t("admin.audiences.title") }, { name: audience?.name ?? "" }]} />;
  if (gone) return <>{crumbs}<p className="ac-page">{t("admin.audiences.gone")}</p></>;
  if (!audience) return crumbs;
  const keep = (kept: Whole) => {
    setAudience(kept);
    setDoing(null);
    notify(t("admin.saved"));
    reload("audiences");
  };
  const put = (members: AudienceMember[]) => void adminApi.putAudience({ ...audience, members }).then(keep, failed(notify));
  return (
    <>
      {crumbs}
      <div className="ac-columns">
        <aside className="ac-side ac-who">
          <div className="ac-who-head">
            <Photo name={audience.name} size={50} />
            <div><h2>{audience.name}</h2><p className="muted">{about(audience)}</p></div>
          </div>
          <p className="ac-who-unit"><span className="muted small">{t("admin.audiences.id")}</span><br />{audience.domain}</p>
          {!audience.everyone && <button className="ac-act" onClick={() => setDoing("edit")}>{t("admin.audiences.edit")}</button>}
          {!audience.everyone && <button className="ac-act" onClick={() => setDoing("delete")}>{t("admin.audiences.remove")}</button>}
          <ConsoleLink path="managedsettings/sharing" className="ac-act">{t("admin.audiences.apply")}</ConsoleLink>
        </aside>
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("admin.audiences.members")}</h2>
            {!audience.everyone && <button className="ac-link" onClick={() => setDoing("add")}>{t("admin.audiences.addMembers")}</button>}
          </header>
          <table className="ac-table">
            <tbody>
              {audience.everyone && <tr><td className="muted">{t("admin.audiences.everyoneIn", { count: audience.directMembersCount.toLocaleString() })}</td></tr>}
              {!audience.everyone && audience.members.length === 0 && <tr><td className="muted">{t("admin.audiences.empty")}</td></tr>}
              {audience.members.map((member) => (
                <tr key={`${member.type}${member.id}`}>
                  <td>
                    <span className="ac-person">
                      <Photo name={member.name || member.email || ""} />
                      <ConsoleLink path={`${member.type === "GROUP" ? "groups" : "users"}/${encodeURIComponent(member.id)}`}>{member.name || member.email}</ConsoleLink>
                    </span>
                  </td>
                  <td>{member.type === "GROUP" ? t("admin.groups") : member.email}</td>
                  <td className="ac-row-acts">
                    <button className="text-button" onClick={() => put(audience.members.filter((each) => each !== member))}>{t("admin.audiences.takeOut")}</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </div>
      {doing === "edit" && <AudienceDialog audience={audience} close={() => setDoing(null)} notify={notify} done={keep} />}
      {doing === "add" && <MembersDialog data={data} audience={audience} close={() => setDoing(null)} add={(members) => put([...audience.members, ...members])} notify={notify} />}
      {doing === "delete" && (
        <Dialog title={t("admin.audiences.remove")} onClose={() => setDoing(null)} actions={
          <>
            <button className="text-button" onClick={() => setDoing(null)}>{t("admin.cancel")}</button>
            <button className="text-button danger" onClick={() => void adminApi.deleteAudience(audience.id).then(() => (notify(t("admin.audiences.removed")), reload("audiences"), open("targetaudiences")), failed(notify, { failedPrecondition: "admin.audiences.inUse" }))}>{t("admin.delete")}</button>
          </>
        }>
          <p>{t("admin.audiences.confirm", { name: audience.name })}</p>
        </Dialog>
      )}
    </>
  );
}

/** The name and description of an audience, a new one's or one there is. */
function AudienceDialog({ audience, close, done, notify }: { audience?: Whole; close: () => void; done: (audience: Whole) => void; notify: Notify }) {
  const [name, setName] = useState(audience?.name ?? "");
  const [description, setDescription] = useState(audience?.description ?? "");
  const save = () => adminApi.putAudience({ id: audience?.id, name, description, members: audience?.members ?? [] }).then(done, failed(notify));
  return (
    <Dialog title={t(audience ? "admin.audiences.edit" : "admin.audiences.create")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!name.trim()} onClick={() => void save()}>{t(audience ? "admin.save" : "admin.unit.make")}</button>
      </>
    }>
      <div className="ac-form">
        <label>{t("admin.users.name")}<input value={name} maxLength={40} onChange={(event) => setName(event.target.value)} /></label>
        <label>{t("admin.unit.description")}<input value={description} maxLength={150} onChange={(event) => setDescription(event.target.value)} /></label>
        <p className="ac-choice-body">{t("admin.audiences.seen")}</p>
      </div>
    </Dialog>
  );
}

/** People, one found after another, and groups to put in an audience. */
function MembersDialog({ data, audience, close, add, notify }: { data: AdminData; audience: Whole; close: () => void; add: (members: AudienceMember[]) => void; notify: Notify }) {
  const [chosen, setChosen] = useState<AudienceMember[]>([]);
  const isIn = (type: AudienceMember["type"], id: string) => [...audience.members, ...chosen].some((member) => member.type === type && member.id === id);
  const without = (member: AudienceMember) => setChosen(chosen.filter((each) => each !== member));
  const groups = data.groups.filter((group) => !audience.members.some((member) => member.type === "GROUP" && member.id === group.id));
  return (
    <Dialog title={t("admin.audiences.addMembers")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!chosen.length} onClick={() => add(chosen)}>{t("admin.audiences.put")}</button>
      </>
    }>
      <div className="ac-form">
        <PersonField value={null} label={t("admin.users.pick")} notify={notify}
          onChange={(person) => person && !isIn("USER", person.id) && setChosen([...chosen, { type: "USER", id: person.id, name: called(person), email: person.primaryEmail }])} />
        <div className="ac-chosen">
          {chosen.filter((member) => member.type === "USER").map((member) => (
            <span key={member.id} className="ac-filter">{member.name}
              <button className="ac-filter-off" aria-label={t("admin.audiences.takeOff", { name: member.name })} onClick={() => without(member)}><Icon name="close" size={14} /></button>
            </span>
          ))}
        </div>
        {groups.length > 0 && (
          <fieldset className="ac-field">
            <legend>{t("admin.groups")}</legend>
            <div className="ac-checks">
              {groups.map((group) => (
                <label key={group.id} className="ac-choice">
                  <input type="checkbox" checked={isIn("GROUP", group.id)} onChange={(event) =>
                    setChosen(event.target.checked ? [...chosen, { type: "GROUP", id: group.id, name: group.name }] : chosen.filter((member) => member.type !== "GROUP" || member.id !== group.id))} />
                  {group.name}
                </label>
              ))}
            </div>
          </fieldset>
        )}
      </div>
    </Dialog>
  );
}
