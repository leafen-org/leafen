// A matter's holds: whose files nothing lets go of for good while the hold
// stands — some people's, or all of a unit's —, with those of the shared
// drives they are members of where it says so.
import { useCallback, useEffect, useState } from "react";
import { Dialog } from "../../dialogs/Dialog";
import { t } from "../../i18n";
import { Icon } from "../../icons";
import { called, PersonField, UnitPicker } from "../parts";
import { bareId, failed, unitName, type AdminData, type Notify, type ScreenProps } from "../useAdmin";
import { refused } from "./Matters";
import { vaultApi, type Hold, type Matter } from "./vaultApi";
import { labelled, listed } from "../../i18n/joined";

const fresh: Hold = { holdId: "", name: "", accounts: [], query: { driveQuery: { includeSharedDriveFiles: true } } };

export function Holds({ data, matter, changed, notify }: ScreenProps & { matter: Matter; changed: () => void }) {
  const [list, setList] = useState<Hold[] | null>(null);
  const [editing, setEditing] = useState<Hold | null>(null);
  const load = useCallback(() => void vaultApi.holds(matter.matterId).then(setList, failed(notify)), [matter.matterId]);
  useEffect(load, [load]);
  const open = matter.state === "OPEN";
  const whom = (hold: Hold) => {
    const unit = hold.orgUnit && data.units.find((each) => bareId(each) === hold.orgUnit!.orgUnitId);
    return hold.orgUnit ? labelled(t("vault.scope.unit"), unit ? unitName(data, unit) : t("dlp.unitGone")) : listed((hold.accounts ?? []).map((account) => account.displayName || account.email));
  };
  const done = () => {
    setEditing(null);
    load();
    changed();
  };
  return (
    <>
      {open && <p className="ac-results"><button className="ac-link" onClick={() => setEditing(fresh)}>{t("vault.newHold")}</button></p>}
      <table className="ac-table">
        <thead><tr><th>{t("admin.thingName")}</th><th>{t("dlp.scope")}</th><th>{t("drives.title")}</th><th /></tr></thead>
        <tbody>
          {list?.length === 0 && <tr><td colSpan={4} className="muted">{t("vault.noHolds")}</td></tr>}
          {list?.map((hold) => (
            <tr key={hold.holdId} className={open ? "ac-opens" : ""} onClick={() => open && setEditing(hold)}>
              <td>{open ? <button className="ac-link">{hold.name}</button> : hold.name}</td><td>{whom(hold)}</td><td>{t(hold.query.driveQuery.includeSharedDriveFiles ? "vault.included" : "vault.notIncluded")}</td>
              <td className="ac-row-acts" onClick={(event) => event.stopPropagation()}>
                {open && <button className="text-button" onClick={() => void vaultApi.removeHold(matter.matterId, hold.holdId).then(() => (notify(t("vault.holdRemoved")), done()), failed(notify, refused))}>{t("admin.delete")}</button>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {editing && <HoldDialog key={editing.holdId} data={data} matter={matter} hold={editing} close={() => setEditing(null)} done={() => (notify(t("admin.saved")), done())} notify={notify} />}
    </>
  );
}

function HoldDialog({ data, matter, hold: given, close, done, notify }: { data: AdminData; matter: Matter; hold: Hold; close: () => void; done: () => void; notify: Notify }) {
  const [hold, setHold] = useState(given);
  const accounts = hold.accounts ?? [];
  const whole = hold.name.trim() && (hold.orgUnit || accounts.length > 0);
  return (
    <Dialog title={t(given.holdId ? "vault.editHold" : "vault.newHold")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!whole} onClick={() => void vaultApi.saveHold(matter.matterId, hold).then(done, failed(notify, refused))}>{t(given.holdId ? "admin.save" : "admin.unit.make")}</button>
      </>
    }>
      <div className="ac-form vault-form">
        <label>{t("admin.thingName")}<input autoFocus value={hold.name} maxLength={100} onChange={(event) => setHold({ ...hold, name: event.target.value })} /></label>
        <fieldset className="ac-field">
          <legend>{t("dlp.scope")}</legend>
          <label className="ac-choice"><input type="radio" name="whom" checked={!hold.orgUnit} onChange={() => setHold({ ...hold, orgUnit: undefined, accounts: [] })} />{t("vault.accounts")}</label>
          <label className="ac-choice"><input type="radio" name="whom" checked={Boolean(hold.orgUnit)} onChange={() => setHold({ ...hold, accounts: undefined, orgUnit: { orgUnitId: bareId(data.root) } })} />{t("vault.scope.unit")}</label>
        </fieldset>
        {hold.orgUnit ? (
          <UnitPicker data={data} value={hold.orgUnit.orgUnitId} onChange={(orgUnitId) => setHold({ ...hold, orgUnit: { orgUnitId } })} label={t("vault.scope.unit")} />
        ) : (
          <>
            <PersonField value={null} label={t("admin.users.pick")} notify={notify} onChange={(person) =>
              person && !accounts.some((each) => each.accountId === person.id) && setHold({ ...hold, accounts: [...accounts, { accountId: person.id, email: person.primaryEmail, displayName: called(person) }] })} />
            <div className="ac-chosen">
              {accounts.map((account) => (
                <span key={account.accountId} className="ac-filter">{account.displayName || account.email}
                  <button className="ac-filter-off" aria-label={t("admin.audiences.takeOff", { name: account.displayName || account.email })}
                    onClick={() => setHold({ ...hold, accounts: accounts.filter((each) => each !== account) })}><Icon name="close" size={14} /></button>
                </span>
              ))}
            </div>
          </>
        )}
        <label className="ac-choice">
          <input type="checkbox" checked={hold.query.driveQuery.includeSharedDriveFiles} onChange={(event) => setHold({ ...hold, query: { driveQuery: { includeSharedDriveFiles: event.target.checked } } })} />{t("vault.withDrives")}
        </label>
        <p className="ac-note"><Icon name="info" size={18} />{t("vault.holdAbout")}</p>
      </div>
    </Dialog>
  );
}
