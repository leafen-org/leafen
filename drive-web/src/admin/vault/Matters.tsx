// The console's legal matters, as Google Vault's: the matters by their
// state, and one matter's page with its holds, its search and its exports.
import { useCallback, useEffect, useState } from "react";
import { Dialog } from "../../dialogs/Dialog";
import { formatWhen } from "../../format";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { ConsoleLink, Crumbs } from "../parts";
import { failed, type Notify, type ScreenProps } from "../useAdmin";
import { Exports } from "./Exports";
import { Holds } from "./Holds";
import { MatterSearch } from "./MatterSearch";
import { vaultApi, type Matter, type MatterState } from "./vaultApi";
import "./vault.css";

const states: Record<MatterState, MessageKey> = { OPEN: "vault.state.open", CLOSED: "vault.state.closed", DELETED: "vault.state.deleted" };
/** Why a matter can't be closed, or added to. */
export const refused = { matterHolds: "vault.closeHolds", matterNotOpen: "vault.notOpen" } as const;

export function Matters({ notify, open }: ScreenProps) {
  const [state, setState] = useState<MatterState>("OPEN");
  const [list, setList] = useState<Matter[] | null>(null);
  const [making, setMaking] = useState(false);
  useEffect(() => {
    let live = true;
    vaultApi.matters(state).then((matters) => live && setList(matters), (error) => live && failed(notify)(error));
    return () => {
      live = false;
    };
  }, [state]);
  const path = (matter: Matter) => `matters/${encodeURIComponent(matter.matterId)}`;
  return (
    <>
      <Crumbs steps={[{ name: t("vault.title") }, { name: t("vault.matters") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("vault.matters")}</h2>
            <select value={state} aria-label={t("dlp.alert.status")} onChange={(event) => setState(event.target.value as MatterState)}>
              {Object.entries(states).map(([value, name]) => <option key={value} value={value}>{t(name)}</option>)}
            </select>
            <button className="ac-link" onClick={() => setMaking(true)}>{t("admin.unit.make")}</button>
          </header>
          <p className="ac-hint"><Icon name="info" size={18} />{t("vault.mattersAbout")}</p>
          <table className="ac-table">
            <thead><tr><th>{t("admin.users.name")}</th><th>{t("admin.unit.description")}</th><th className="number">{t("vault.holds")}</th><th>{t("admin.drive.creator")}</th><th>{t("admin.drive.created")}</th></tr></thead>
            <tbody>
              {list?.length === 0 && <tr><td colSpan={5} className="muted">{t("vault.noMatters")}</td></tr>}
              {list?.map((matter) => (
                <tr key={matter.matterId} className="ac-opens" onClick={() => open(path(matter))}>
                  <td><ConsoleLink path={path(matter)}>{matter.name}</ConsoleLink></td><td>{matter.description}</td>
                  <td className="number">{matter.holdCount}</td><td>{matter.createdBy}</td><td>{formatWhen(matter.createTime)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      </div>
      {making && <MatterDialog close={() => setMaking(false)} done={(matter) => open(path(matter))} notify={notify} />}
    </>
  );
}

function MatterDialog({ matter, close, done, notify }: { matter?: Matter; close: () => void; done: (matter: Matter) => void; notify: Notify }) {
  const [name, setName] = useState(matter?.name ?? "");
  const [description, setDescription] = useState(matter?.description ?? "");
  return (
    <Dialog title={t(matter ? "vault.editMatter" : "vault.newMatter")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!name.trim()} onClick={() => void vaultApi.saveMatter(matter?.matterId ?? "", name, description).then(done, failed(notify, refused))}>{t(matter ? "admin.save" : "admin.unit.make")}</button>
      </>
    }>
      <div className="ac-form">
        <label>{t("admin.users.name")}<input autoFocus value={name} maxLength={100} onChange={(event) => setName(event.target.value)} /></label>
        <label>{t("admin.unit.description")}<textarea rows={3} value={description} maxLength={1000} onChange={(event) => setDescription(event.target.value)} /></label>
      </div>
    </Dialog>
  );
}

const tabs = { holds: "vault.holds", search: "vault.search", exports: "vault.exports" } satisfies Record<string, MessageKey>;

export function MatterDetail({ id, ...props }: ScreenProps & { id: string }) {
  const { notify, open } = props;
  const [matter, setMatter] = useState<Matter | null>(null);
  const [tab, setTab] = useState<keyof typeof tabs>("holds");
  const [editing, setEditing] = useState(false);
  const load = useCallback(() => void vaultApi.matter(id).then(setMatter, (error) => (failed(notify)(error), open("matters"))), [id]);
  useEffect(load, [load]);
  if (!matter) return <Crumbs steps={[{ name: t("vault.title") }, { path: "matters", name: t("vault.matters") }]} />;
  const turn = (work: Promise<Matter>) => void work.then((next) => (setMatter(next), notify(t("admin.saved"))), failed(notify, refused));
  return (
    <>
      <Crumbs steps={[{ name: t("vault.title") }, { path: "matters", name: t("vault.matters") }, { name: matter.name }]} />
      <div className="ac-columns">
        <aside className="ac-side">
          <div className="ac-side-head"><span className="ac-side-mark"><Icon name="shield" size={24} /></span><h2>{matter.name}</h2></div>
          <p className="ac-side-state">
            {matter.description && <>{matter.description}<br /></>}
            <span className="muted">{t("dlp.alert.status")}</span> {t(states[matter.state])}<br /><span className="muted">{t("admin.drive.creator")}</span> {matter.createdBy}<br />
            <span className="muted">{t("admin.drive.created")}</span> {formatWhen(matter.createTime)}
          </p>
          {matter.state === "OPEN" && <button className="ac-act" onClick={() => setEditing(true)}>{t("vault.editMatter")}</button>}
          {matter.state === "OPEN" && <button className="ac-act" onClick={() => turn(vaultApi.turnMatter(id, "close"))}>{t("vault.close")}</button>}
          {matter.state === "CLOSED" && <button className="ac-act" onClick={() => turn(vaultApi.turnMatter(id, "reopen"))}>{t("vault.reopen")}</button>}
          {matter.state === "CLOSED" && <button className="ac-act" onClick={() => turn(vaultApi.deleteMatter(id))}>{t("admin.delete")}</button>}
          {matter.state === "DELETED" && <button className="ac-act" onClick={() => turn(vaultApi.turnMatter(id, "undelete"))}>{t("admin.restore")}</button>}
        </aside>
        <section className="ac-box ac-list">
          <div className="ac-tabs" role="tablist">
            {(Object.keys(tabs) as (keyof typeof tabs)[]).map((each) => <button key={each} role="tab" aria-selected={tab === each} onClick={() => setTab(each)}>{t(tabs[each])}</button>)}
          </div>
          {matter.state !== "OPEN" && tab !== "exports" && <p className="ac-hint"><Icon name="info" size={18} />{t("vault.notOpen")}</p>}
          {tab === "holds" && <Holds {...props} matter={matter} changed={load} />}
          {tab === "search" && matter.state === "OPEN" && <MatterSearch {...props} matter={matter} exported={() => setTab("exports")} />}
          {tab === "exports" && <Exports matter={matter} notify={notify} />}
        </section>
      </div>
      {editing && <MatterDialog matter={matter} close={() => setEditing(false)} done={(next) => (setMatter(next), setEditing(false))} notify={notify} />}
    </>
  );
}
