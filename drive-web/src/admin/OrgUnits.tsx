// The console's organizational units: a tree whose rows under the pointer make
// a unit below, move it, or edit and delete it, each asked in a window of its
// own.
import { useState } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import { adminApi, type OrgUnit } from "./adminApi";
import { Crumbs, UnitPicker, UnitTurn, useUnitRows } from "./parts";
import { bareId, failed, unitName, type AdminData, type ScreenProps } from "./useAdmin";
import { labelled } from "../i18n/joined";

type Doing = { unit: OrgUnit; what: "make" | "edit" | "move" | "remove" };

export function OrgUnits({ data, reload, notify }: ScreenProps) {
  const [text, setText] = useState("");
  const [doing, setDoing] = useState<Doing | null>(null);
  const [menu, setMenu] = useState<{ unit: OrgUnit; x: number; y: number } | null>(null);
  const [rows, turn, show] = useUnitRows(data, "", text);
  return (
    <>
      <Crumbs steps={[{ name: t("admin.units") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("admin.units.manage")}</h2>
            <span>{t("admin.units.showing", { count: data.units.length })}</span>
            <button className="ac-link" onClick={() => setDoing({ unit: data.root, what: "make" })}>{t("admin.unit.create")}</button>
          </header>
          <label className="ac-list-search"><Icon name="search" size={20} /><input type="search" value={text} onChange={(event) => setText(event.target.value)} placeholder={t("admin.units.search")} aria-label={t("admin.units.search")} /></label>
          <table className="ac-table ac-units">
            <thead><tr><th>{t("admin.unit.name")}</th><th>{t("admin.unit.description")}</th><th /></tr></thead>
            <tbody>
              {rows.length === 0 && <tr><td colSpan={3} className="muted">{t("admin.units.none")}</td></tr>}
              {rows.map((row) => {
                const top = row.unit.orgUnitPath === "/";
                const name = unitName(data, row.unit);
                const act = (label: string, icon: "plus" | "move", what: Doing["what"]) => (
                  <button className="icon-button small" aria-label={labelled(label, name)} title={label} disabled={what === "move" && top} onClick={() => setDoing({ unit: row.unit, what })}><Icon name={icon} size={18} /></button>
                );
                return (
                  <tr key={row.id}>
                    <td>
                      <span className="ac-person" style={{ gap: 4, paddingInlineStart: row.depth * 24 }}>
                        <UnitTurn data={data} row={row} turn={turn} />
                        <span>{name}{row.path && !top && <span className="muted small"><br />{row.path}</span>}</span>
                      </span>
                    </td>
                    <td>{top ? t("admin.unit.organization") : row.unit.description}</td>
                    <td className="ac-row-acts">
                      {act(t("admin.unit.createUnder"), "plus", "make")}
                      {act(t("admin.unit.move"), "move", "move")}
                      <button className="icon-button small" aria-label={t("admin.moreFor", { name })} aria-haspopup="menu" onClick={(event) => {
                        const at = event.currentTarget.getBoundingClientRect();
                        setMenu({ unit: row.unit, x: startOf(at), y: at.bottom });
                      }}><Icon name="more" size={18} /></button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
        <p className="muted small">{t("admin.unit.note")}</p>
      </div>
      {menu && <Menu x={menu.x} y={menu.y} onClose={() => setMenu(null)} label={t("admin.moreFor", { name: unitName(data, menu.unit) })} items={[
        { label: t("admin.edit"), onSelect: () => setDoing({ unit: menu.unit, what: "edit" }) },
        { label: t("admin.delete"), disabled: menu.unit.orgUnitPath === "/", onSelect: () => setDoing({ unit: menu.unit, what: "remove" }) },
      ]} />}
      {doing && <UnitDialog data={data} doing={doing} close={() => setDoing(null)} failed={failed(notify, { failedPrecondition: "admin.unit.notEmpty" })} done={(word, under) => {
        setDoing(null);
        if (under) show(under);
        notify(word);
        // A drive in a unit is named by where the unit is; the top one's name is the organization's, the server's.
        reload("units", "overview", "policies", "drives", "organization");
      }} />}
    </>
  );
}

function UnitDialog({ data, doing: { unit, what }, close, done, failed }: {
  data: AdminData; doing: Doing; close: () => void; done: (word: string, under?: string) => void; failed: (error: unknown) => void;
}) {
  const top = unit.orgUnitPath === "/";
  const [name, setName] = useState(what === "edit" ? unitName(data, unit) : "");
  const [description, setDescription] = useState(what === "edit" ? unit.description : "");
  const [parent, setParent] = useState(what === "make" ? bareId(unit) : unit.parentOrgUnitId?.replace(/^id:/, "") ?? "");
  const named = what === "make" || what === "edit";
  const id = `id:${bareId(unit)}`;
  const run = () => {
    if (what === "make") return adminApi.createUnit(name.trim(), `id:${parent}`, description).then(() => done(t("admin.unit.made"), parent), failed);
    if (what === "move") return adminApi.updateUnit(id, { parentOrgUnitId: `id:${parent}` }).then(() => done(t("admin.unit.moved"), parent), failed);
    if (what === "remove") return adminApi.deleteUnit(id).then(() => done(t("admin.unit.deleted")), failed);
    return (top ? adminApi.renameOrganization(name.trim()) : adminApi.updateUnit(id, { name: name.trim(), description })).then(() => done(t("admin.saved")), failed);
  };
  const title = { make: "admin.unit.createNew", edit: "admin.unit.edit", move: "admin.drive.move", remove: "admin.unit.remove" } as const;
  const action = { make: "admin.unit.make", edit: "admin.save", move: "admin.unit.move", remove: "admin.delete" } as const;
  return (
    <Dialog title={t(title[what])} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className={`text-button ${what === "remove" ? "danger" : "primary"}`} disabled={(named && !name.trim()) || (what === "move" && `id:${parent}` === unit.parentOrgUnitId)} onClick={() => void run()}>{t(action[what])}</button>
      </>
    }>
      {what === "make" && <p className="muted">{t("admin.unit.createBody")}</p>}
      {what === "remove" && <p>{t("admin.unit.confirm", { unit: unitName(data, unit) })}</p>}
      <div className="ac-form" onKeyDown={(event) => event.key === "Enter" && event.target instanceof HTMLInputElement && name.trim() && void run()}>
        {named && <label>{t("admin.unit.givenName")}<input value={name} onChange={(event) => setName(event.target.value)} /></label>}
        {named && !(what === "edit" && top) && <label>{t("admin.unit.description")}<input value={description} onChange={(event) => setDescription(event.target.value)} /></label>}
        {(what === "make" || what === "move") && (
          <label>{t("admin.unit.parent")}<UnitPicker data={data} value={parent} without={what === "move" ? unit : undefined} label={t("admin.unit.parent")} onChange={setParent} /></label>
        )}
      </div>
    </Dialog>
  );
}
