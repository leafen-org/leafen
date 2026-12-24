// The console's page of shared drives: on the left the units whose drives are
// shown — all, or one or several picked in the tree —, on the right its title,
// the filters and the table (SharedDrivesTable.tsx); and for each drive what is
// done with it — its members and settings, moved to another unit, deleted with
// what it holds, what was deleted in it brought back —, or, deleted, brought
// back within 25 days. Several picked are moved or deleted at once.
import { useState } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import { api } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { Members } from "../drives/Members";
import { eachItem } from "../files/each";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { useDrive } from "../state";
import { adminApi, type AdminDrive } from "./adminApi";
import { Filters, type Filtered } from "./Filters";
import { MoveDialog } from "./MoveDialog";
import { ConsoleLink, Crumbs, UnitTree } from "./parts";
import { RestoreDialog } from "./RestoreDialog";
import { SharedDrivesTable } from "./SharedDrivesTable";
import { bareId, failed as saying, saidEach, unitName, type ScreenProps } from "./useAdmin";
import { listed } from "../i18n/joined";

type Doing = { drives: AdminDrive[]; what: "move" | "restore" | "delete" };

export function SharedDrivesAdmin({ data, reload, notify }: ScreenProps) {
  const failed = saying(notify);
  // The units whose drives are shown while `chosen`, the top one's at first.
  const [units, setUnits] = useState<string[]>([]);
  const [chosen, setChosen] = useState(false);
  const [many, setMany] = useState(false);
  const [on, setOn] = useState<Filtered>({});
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [menu, setMenu] = useState<{ drive: AdminDrive; end: number; y: number } | null>(null);
  const [doing, setDoing] = useState<Doing | null>(null);
  const { openDialog, fail } = useDrive();
  // Their members' window, as the drive's own managers have it.
  const manage = (drive: AdminDrive, page: "main" | "settings") =>
    void api.drive(drive.id, { useDomainAdminAccess: true }).then((shared) => openDialog(<Members administrator drive={shared} start={page} />), fail);
  const done = (word: string) => () => {
    setDoing(null);
    setPicked(new Set());
    notify(word);
    reload("drives");
  };
  // Several at once, each tried (eachItem): one refused doesn't stop the rest, the table is read again and those
  // not done stay picked, and the line says both what was done and what wasn't. The window goes as it is pressed.
  const each = (drives: AdminDrive[], act: (drive: AdminDrive) => Promise<unknown>, line: (count: number) => string) => {
    setDoing(null);
    void eachItem(drives, act).then((outcome) => {
      setPicked(new Set(outcome.failed.map(({ item }) => item.id)));
      reload("drives");
      saidEach(notify, line, outcome);
    });
  };
  const shownUnits = chosen ? data.units.filter((unit) => units.includes(bareId(unit))) : [];
  const within = (drive: AdminDrive) => !chosen || shownUnits.some((unit) => unit.orgUnitPath === "/" || `${drive.orgUnitPath}/`.startsWith(`${unit.orgUnitPath}/`));
  const text = (on.name?.value ?? "").toLowerCase();
  const drives = data.drives.filter((drive) => drive.name.toLowerCase().includes(text) && (!on.status || drive.status === on.status.value) && within(drive));
  // A unit picked in the tree shows its drives, as choosing "Selected organizational unit" first would.
  const pickUnit = (id: string) => {
    setUnits(many && chosen ? (units.includes(id) ? units.filter((each) => each !== id) : [...units, id]) : [id]);
    setChosen(true);
  };
  const chosenDrives = drives.filter((drive) => picked.has(drive.id));
  const items = (drive: AdminDrive): MenuItem[] => drive.status === "DELETED" ? [
    { label: t("drives.manageMembers"), disabled: true },
    { label: t("admin.drive.settings"), disabled: true },
    "separator",
    // One deleted still holds its unit, where it comes back to, until its days are up.
    { label: t("admin.drive.move"), onSelect: () => setDoing({ drives: [drive], what: "move" }) },
    { label: t("admin.restore"), onSelect: () => void adminApi.restoreDrive(drive.id).then(done(t("admin.drive.restored")), failed) },
    { label: t("admin.delete"), disabled: true },
  ] : [
    { label: t("drives.manageMembers"), onSelect: () => manage(drive, "main") },
    { label: t("admin.drive.settings"), onSelect: () => manage(drive, "settings") },
    "separator",
    { label: t("admin.drive.move"), onSelect: () => setDoing({ drives: [drive], what: "move" }) },
    // What was deleted in it, brought back from a span of days.
    { label: t("admin.restore"), onSelect: () => setDoing({ drives: [drive], what: "restore" }) },
    { label: t("admin.delete"), onSelect: () => setDoing({ drives: [drive], what: "delete" }) },
  ];
  const one = doing?.drives.length === 1 ? doing.drives[0] : null;
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.apps") }, { path: "managedsettings", name: t("admin.nav.driveDocs") }, { name: t("admin.sharedDrives") }]} />
      <div className="ac-columns">
        <aside className="ac-side ac-sd-side">
          <div className="ac-sd-subject"><Icon name="drive" size={28} />{t("admin.nav.driveDocs")}</div>
          <h3>{t("admin.units")}</h3>
          <label className="ac-choice"><input type="radio" name="units" checked={!chosen} onChange={() => setChosen(false)} />{t("admin.units.all")}</label>
          <label className="ac-choice">
            <input type="radio" name="units" checked={chosen} onChange={() => (setChosen(true), units.length || setUnits([bareId(data.root)]))} />{t("admin.units.one")}
          </label>
          <UnitTree data={data} current={chosen ? units[0] ?? null : null} many={many ? units : undefined} choose={pickUnit} under={
            <span className="ac-split" role="group" aria-label={t("admin.units.one")}>
              {([false, true] as const).map((several) => (
                <button key={String(several)} aria-pressed={many === several} onClick={() => (setMany(several), several || setUnits(units.slice(0, 1)))}>
                  {many === several && <Icon name="check" size={18} />}{t(several ? "admin.units.several" : "admin.units.single")}
                </button>
              ))}
            </span>
          } />
          <ConsoleLink path="orgunits" className="ac-link ac-sd-manage">{t("admin.units.manage")}</ConsoleLink>
        </aside>
        <section className="ac-sd">
          <h1>{t("admin.sharedDrives")}</h1>
          <p className="ac-sd-showing">
            {shownUnits.length ? t("admin.drive.showingUnit", { unit: listed(shownUnits.map((unit) => unitName(data, unit))) }) : t("admin.drive.showingAll")}
          </p>
          <Filters menu on={on} change={setOn} notify={notify} filters={[
            { id: "name", label: "admin.drive.name", kind: "text" },
            { id: "status", label: "admin.drive.status", kind: "choice", options: [{ value: "ACTIVE", label: t("admin.drive.active") }, { value: "DELETED", label: t("admin.drive.deleted") }] },
          ]} />
          <SharedDrivesTable data={data} drives={drives} picked={picked} pick={setPicked} notify={notify}
            act={(drive, at) => setMenu({ drive, end: endOf(at), y: at.bottom })} bar={chosenDrives.length > 0 && (
              // Over the column names while drives are picked, so nothing under the pointer moves.
              <div className="ac-picked">
                <span>{t("admin.drive.picked", { count: chosenDrives.length })}</span>
                <button className="text-button" onClick={() => setDoing({ drives: chosenDrives, what: "move" })}>{t("admin.drive.move")}</button>
                <button className="text-button" disabled={chosenDrives.some((drive) => drive.status === "DELETED")}
                  onClick={() => setDoing({ drives: chosenDrives, what: "delete" })}>{t("admin.delete")}</button>
              </div>
            )} />
        </section>
      </div>
      {menu && <Menu end={menu.end} y={menu.y} onClose={() => setMenu(null)} label={t("admin.moreFor", { name: menu.drive.name })} items={items(menu.drive)} />}
      {doing?.what === "move" && (
        <MoveDialog data={data} name={one?.name ?? t("admin.drive.picked", { count: doing.drives.length })} from={one?.orgUnitId ?? ""} close={() => setDoing(null)}
          move={(to) => each(doing.drives, (drive) => moveTo(drive, to), () => t("admin.drive.moved"))} />
      )}
      {doing?.what === "restore" && one && (
        <RestoreDialog name={one.name} restore={(from, to) => adminApi.restoreDriveData(one.id, from, to)} close={() => setDoing(null)} done={reload} notify={notify} />
      )}
      {doing?.what === "delete" && (
        <DeleteDrives drives={doing.drives} close={() => setDoing(null)} remove={() => each(doing.drives, (drive) => adminApi.deleteDrive(drive.id), () => t("admin.drive.deletedNote"))} />
      )}
    </>
  );
}

/** A drive into a unit, unless it is there already. */
const moveTo = (drive: AdminDrive, to: string) => (drive.orgUnitId === to ? Promise.resolve() : adminApi.moveDrive(drive.id, drive.orgUnitId, to));

/** Asks before shared drives are deleted with all they hold; they come back within 25 days. */
function DeleteDrives({ drives, close, remove }: { drives: AdminDrive[]; close: () => void; remove: () => void }) {
  const items = drives.reduce((sum, drive) => sum + drive.itemCount, 0);
  return (
    <Dialog title={t("admin.drive.remove")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button danger" onClick={remove}>{t("admin.delete")}</button>
      </>
    }>
      <p>{drives.length === 1 ? t("admin.drive.confirm", { name: drives[0].name, count: items }) : t("admin.drive.confirmThese", { drives: t("admin.drive.drives", { count: drives.length }), items: t("admin.drive.itemsHeld", { count: items }) })}</p>
    </Dialog>
  );
}
