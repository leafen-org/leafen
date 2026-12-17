// The console's shared drives, as the original's table: each with its unit,
// state, when and by whom it was made, what it uses and its limit; and for
// each what is done with it — its members and settings, moved to another unit, what was deleted in it
// brought back, deleted itself with what it holds, or brought back within
// 25 days.
import { useState } from "react";
import { api } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { Members } from "../drives/Members";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import { useDrive } from "../state";
import { adminApi, type AdminDrive } from "./adminApi";
import { Filters, type Filtered } from "./Filters";
import { MoveDialog } from "./MoveDialog";
import { Crumbs, UnitChooser } from "./parts";
import { RestoreDialog } from "./RestoreDialog";
import { Limit } from "./StorageUsed";
import { bareId, failed as saying, shownBytes, unitAt, unitName, type ScreenProps } from "./useAdmin";

export function SharedDrivesAdmin({ data, reload, notify }: ScreenProps) {
  const failed = saying(notify);
  const [unitId, setUnitId] = useState("");
  const [on, setOn] = useState<Filtered>({});
  const [menu, setMenu] = useState<{ drive: AdminDrive; x: number; y: number } | null>(null);
  const [doing, setDoing] = useState<{ drive: AdminDrive; what: "move" | "restore" | "delete" } | null>(null);
  const { openDialog, fail } = useDrive();
  // Their members' window, as the drive's own managers have it.
  const manage = (drive: AdminDrive, page: "main" | "settings") =>
    void api.drive(drive.id, { useDomainAdminAccess: true }).then((shared) => openDialog(<Members administrator drive={shared} start={page} />), fail);
  const unit = data.units.find((each) => bareId(each) === unitId);
  const done = (word: string) => () => {
    setDoing(null);
    notify(word);
    reload("drives");
  };
  const text = (on.name?.value ?? "").toLowerCase();
  const within = (drive: AdminDrive) => !unit || unit.orgUnitPath === "/" || `${drive.orgUnitPath}/`.startsWith(`${unit.orgUnitPath}/`);
  const drives = data.drives.filter((drive) => drive.name.toLowerCase().includes(text) && (!on.status || drive.status === on.status.value) && within(drive));
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.apps") }, { path: "managedsettings", name: t("admin.nav.driveDocs") }, { name: t("admin.sharedDrives") }]} />
      <div className="ac-columns">
        <UnitChooser data={data} current={unitId} choose={setUnitId} all={t("admin.units.all")} one={t("admin.units.one")} />
        <section className="ac-box ac-list">
          <header className="ac-list-head"><h2>{t("drives.title")}</h2><span>{unit ? t("admin.drive.showingUnit", { unit: unitName(data, unit) }) : t("admin.drive.showingAll")}</span></header>
          <Filters on={on} change={setOn} notify={notify} filters={[
            { id: "name", label: "admin.drive.name", kind: "text" },
            { id: "status", label: "admin.drive.status", kind: "choice", options: [{ value: "ACTIVE", label: t("admin.drive.active") }, { value: "DELETED", label: t("admin.drive.deleted") }] },
          ]} />
          <div className="ac-wide">
            <table className="ac-table">
              <thead>
                <tr>
                  <th>{t("admin.drive.name")}</th><th>{t("admin.drive.unit")}</th><th>{t("admin.drive.status")}</th><th>{t("admin.drive.created")}</th>
                  <th>{t("admin.drive.creator")}</th><th className="number">{t("admin.drive.usage")}</th><th className="number">{t("admin.drive.limit")}</th><th className="number">{t("admin.drive.items")}</th><th />
                </tr>
              </thead>
              <tbody>
                {drives.length === 0 && <tr><td colSpan={9} className="muted">{t("admin.drive.none")}</td></tr>}
                {drives.map((drive) => (
                  <tr key={drive.id} className={drive.status === "DELETED" ? "muted" : ""}>
                    <td>{drive.name}</td>
                    <td>{unitName(data, unitAt(data, drive.orgUnitPath))}</td>
                    <td>{drive.status === "ACTIVE" ? t("admin.drive.active") : t("admin.drive.deleted")}</td>
                    <td>{new Date(drive.createdTime).toLocaleDateString()}</td>
                    <td>{drive.createdBy}</td>
                    <td className="number">{shownBytes(drive.usageBytes)}</td>
                    <td className="number"><Limit usage={drive.usageBytes} limit={drive.limitBytes} /></td>
                    <td className="number">{drive.itemCount.toLocaleString()}</td>
                    <td className="ac-row-acts">
                      <button className="icon-button small" aria-haspopup="menu" aria-label={t("admin.moreFor", { name: drive.name })} onClick={(event) => {
                        const at = event.currentTarget.getBoundingClientRect();
                        setMenu({ drive, x: at.right - 200, y: at.bottom });
                      }}><Icon name="more" size={18} /></button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      </div>
      {menu && <Menu x={menu.x} y={menu.y} onClose={() => setMenu(null)} label={t("admin.moreFor", { name: menu.drive.name })} items={menu.drive.status === "DELETED" ? [
        { label: t("admin.restore"), icon: "restore", onSelect: () => void adminApi.restoreDrive(menu.drive.id).then(done(t("admin.drive.restored")), failed) },
        // One deleted still holds its unit, where it comes back to, until its days are up.
        { label: t("admin.drive.move"), icon: "move", onSelect: () => setDoing({ drive: menu.drive, what: "move" }) },
      ] : [
        { label: t("drives.manageMembers"), icon: "people", onSelect: () => manage(menu.drive, "main") },
        { label: t("drives.settingsTitle"), icon: "settings", onSelect: () => manage(menu.drive, "settings") },
        { label: t("admin.drive.move"), icon: "move", onSelect: () => setDoing({ drive: menu.drive, what: "move" }) },
        { label: t("admin.restoreData.title"), icon: "restore", onSelect: () => setDoing({ drive: menu.drive, what: "restore" }) },
        { label: t("admin.delete"), icon: "trash", onSelect: () => setDoing({ drive: menu.drive, what: "delete" }) },
      ]} />}
      {doing?.what === "move" && <MoveDialog data={data} name={doing.drive.name} from={doing.drive.orgUnitId} close={() => setDoing(null)}
        move={(to) => void adminApi.moveDrive(doing.drive.id, doing.drive.orgUnitId, to).then(done(t("admin.drive.moved")), failed)} />}
      {doing?.what === "restore" && <RestoreDialog name={doing.drive.name} restore={(from, to) => adminApi.restoreDriveData(doing.drive.id, from, to)} close={() => setDoing(null)} done={reload} notify={notify} />}
      {doing?.what === "delete" && (
        <Dialog title={t("admin.drive.remove")} onClose={() => setDoing(null)} actions={
          <>
            <button className="text-button" onClick={() => setDoing(null)}>{t("admin.cancel")}</button>
            <button className="text-button danger" onClick={() => void adminApi.deleteDrive(doing.drive.id).then(done(t("admin.drive.deletedNote")), failed)}>{t("admin.delete")}</button>
          </>
        }>
          <p>{t("admin.drive.confirm", { name: doing.drive.name, count: doing.drive.itemCount })}</p>
        </Dialog>
      )}
    </>
  );
}
