// Which custom directory a unit's people find: one of those there are, and
// the window that makes another, or changes or deletes the chosen one. A
// custom directory is the people of some of the company's groups.
import { useState } from "react";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { adminApi, type CustomDirectory } from "./adminApi";
import { failed, type AdminData, type Notify, type Reload } from "./useAdmin";

export function CustomDirectoryField({ data, value, off, change, reload, notify }: {
  data: AdminData; value: string; off?: boolean; change: (id: string) => void; reload: Reload; notify: Notify;
}) {
  const [editing, setEditing] = useState<Partial<CustomDirectory> | null>(null);
  const chosen = data.custom.find((custom) => custom.id === value);
  return (
    <div className="ac-field">
      {data.custom.length > 0 && (
        <select value={value} disabled={off} onChange={(event) => change(event.target.value)} aria-label={t("admin.custom.title")}>
          <option value="">{t("admin.pickPerson")}</option>
          {data.custom.map((custom) => <option key={custom.id} value={custom.id}>{custom.name}</option>)}
        </select>
      )}
      {!off && !chosen && <p className="error-text">{t("admin.custom.missing")}</p>}
      <span>
        <button className="text-button" disabled={off} onClick={() => setEditing({})}>{t("admin.custom.create")}</button>
        {chosen && <button className="text-button" disabled={off} onClick={() => setEditing(chosen)}>{t("admin.edit")}</button>}
      </span>
      {editing && <CustomDirectoryDialog data={data} custom={editing} close={() => setEditing(null)} notify={notify} done={(id) => {
        setEditing(null);
        change(id);
        reload("custom");
      }} />}
    </div>
  );
}

function CustomDirectoryDialog({ data, custom, close, done, notify }: { data: AdminData; custom: Partial<CustomDirectory>; close: () => void; done: (id: string) => void; notify: Notify }) {
  const [name, setName] = useState(custom.name ?? "");
  const [groupIds, setGroupIds] = useState(custom.groupIds ?? []);
  const save = () => adminApi.putCustomDirectory({ id: custom.id, name: name.trim(), groupIds }).then((kept) => done(kept.id), failed(notify));
  return (
    <Dialog title={t(custom.id ? "admin.custom.edit" : "admin.custom.create")} onClose={close} actions={
      <>
        {custom.id && <button className="text-button danger" onClick={() => void adminApi.deleteCustomDirectory(custom.id!).then(() => done(""), failed(notify))}>{t("admin.delete")}</button>}
        <span className="grow" />
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!name.trim()} onClick={() => void save()}>{t("admin.save")}</button>
      </>
    }>
      <p className="muted">{t("admin.custom.note")}</p>
      <div className="ac-form">
        <label>{t("admin.unit.name")}<input value={name} onChange={(event) => setName(event.target.value)} /></label>
        <fieldset className="ac-field">
          <legend>{t("admin.custom.groups")}</legend>
          {data.groups.length === 0 && <span className="muted">{t("admin.groups.none")}</span>}
          <div className="ac-checks">
            {data.groups.map((group) => (
              <label key={group.id} className="ac-choice">
                <input type="checkbox" checked={groupIds.includes(group.id)} onChange={(event) => setGroupIds(event.target.checked ? [...groupIds, group.id] : groupIds.filter((id) => id !== group.id))} />
                {group.name}
              </label>
            ))}
          </div>
        </fieldset>
      </div>
    </Dialog>
  );
}
