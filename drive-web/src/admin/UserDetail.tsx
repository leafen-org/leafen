// One person's page in the console: who they are and what is done for them
// on the left; on the right, in a tab, what their files take and their
// limit, their place in the company as its directory sends it, whether the
// service is on for them and the shared drives they are in, and in another
// their groups. The account itself is the server's own administration's.
import { useEffect, useState } from "react";
import { readAll } from "../api";
import { formatDate } from "../format";
import { t } from "../i18n";
import { adminApi, type AdminDrive, type AdminGroup, type AdminUser, type Effective, type UserStorage } from "./adminApi";
import { MoveDialog } from "./MoveDialog";
import { called, ConsoleLink, Crumbs, Photo } from "./parts";
import { RestoreDialog } from "./RestoreDialog";
import { serviceStatus } from "./schema";
import { StorageUsed } from "./StorageUsed";
import { bareId, failed, unitAt, unitName, type AdminData, type ScreenProps } from "./useAdmin";
import { Address } from "./Users";
import { listed } from "../i18n/joined";

type Read = { user: AdminUser; groups: AdminGroup[]; goes: Effective[]; storage?: UserStorage; drives: AdminDrive[] };

export function UserDetail({ data, reload, notify, open, id }: ScreenProps & { id: string }) {
  const [read, setRead] = useState<Read | null>(null);
  const [gone, setGone] = useState(false);
  const [tab, setTab] = useState<"details" | "groups">("details");
  const [doing, setDoing] = useState<"restore" | "unit" | null>(null);
  useEffect(() => {
    let live = true;
    // Every group they are in, page after page, as the Groups tab shows them all.
    const groups = readAll((pageToken) => adminApi.groups({ userKey: id, pageToken, most: 200 }).then((page) => ({ items: page.groups, next: page.nextPageToken })));
    Promise.all([adminApi.user(id), groups, adminApi.effective(id), adminApi.storageOf([id]), adminApi.drivesOf(id)])
      .then(([user, groups, goes, storage, drives]) => live && setRead({ user, groups, goes, storage: storage[0], drives }), () => live && setGone(true));
    return () => {
      live = false;
    };
    // What they go by changes with the settings, which are read again after each change.
  }, [id, data]);
  const crumbs = <Crumbs steps={[{ path: "users", name: t("admin.users") }, { name: read ? called(read.user) : "" }]} />;
  if (gone) return <>{crumbs}<p className="ac-page">{t("admin.users.gone")}</p></>;
  if (!read) return crumbs;
  const { user, groups } = read;
  const unit = unitAt(data, user.orgUnitPath);
  const move = (unitId: string) => {
    const path = data.units.find((each) => bareId(each) === unitId)?.orgUnitPath ?? "/";
    adminApi.moveUser(user.id, path).then(() => (notify(t("admin.users.moved")), setDoing(null), reload("overview")), failed(notify));
  };
  return (
    <>
      {crumbs}
      <div className="ac-columns">
        <aside className="ac-side ac-who">
          <div className="ac-who-head">
            <Photo name={called(user)} photo={user.thumbnailPhotoUrl} size={50} />
            <div>
              <h2>{called(user)}</h2>
              <p><Address user={user} /></p>
              <p className={user.suspended ? "error-text" : "ac-good"}>{t(user.suspended ? "admin.users.suspended" : "admin.users.active")}</p>
              {user.isAdmin && <p>{t("admin.user.administrator")}</p>}
              <p className="muted small">{t("admin.user.created", { date: formatDate(user.creationTime) })}</p>
            </div>
          </div>
          <p className="ac-who-unit"><span className="muted small">{t("admin.users.unit")}</span><br />{unitName(data, unit)}</p>
          <button className="ac-act" onClick={() => setDoing("unit")}>{t("admin.drive.move")}</button>
          <button className="ac-act" onClick={() => setDoing("restore")}>{t("admin.restoreData.title")}</button>
          <button className="ac-act" onClick={() => open(`drive/transferownership?from=${user.id}`)}>{t("admin.transfer.title")}</button>
          <a className="ac-act" href="/server/users">{t("admin.user.account")}</a>
        </aside>
        <div className="ac-stack">
          <div className="ac-tabs" role="tablist">
            {(["details", "groups"] as const).map((each) => (
              <button key={each} role="tab" aria-selected={tab === each} onClick={() => setTab(each)}>{t(each === "details" ? "admin.user.details" : "admin.groups")}</button>
            ))}
          </div>
          {tab === "details" ? <Details {...read} data={data} changed={(user) => (setRead({ ...read, user }), notify(t("admin.saved")))} notify={notify} /> : (
            <section className="ac-box ac-card">
              <h3>{t("admin.groups")}</h3>
              {groups.length === 0 && <p className="muted">{t("admin.user.noGroups")}</p>}
              {groups.map((group) => <p key={group.id}><ConsoleLink path={`groups/${encodeURIComponent(group.id)}`}>{group.name}</ConsoleLink></p>)}
            </section>
          )}
        </div>
      </div>
      {doing === "restore" && <RestoreDialog name={called(user)} restore={(from, to) => adminApi.restoreUser(user.id, from, to)} close={() => setDoing(null)} done={reload} notify={notify} />}
      {doing === "unit" && <MoveDialog data={data} name={called(user)} from={bareId(unit)} move={move} close={() => setDoing(null)} />}
    </>
  );
}

function Details({ data, user, goes, storage, drives, changed, notify }: Read & { data: AdminData; changed: (user: AdminUser) => void; notify: ScreenProps["notify"] }) {
  const work = user.organizations?.[0];
  const others = user.emails?.filter((email) => !email.primary).map((email) => email.address) ?? [];
  const facts = ([
    [t("admin.user.title"), work?.title], [t("admin.user.department"), work?.department],
    [t("admin.user.manager"), user.relations?.find((relation) => relation.type === "manager")?.value],
    [t("admin.user.company"), work?.name], [t("admin.user.costCenter"), work?.costCenter],
    [t("admin.user.employeeNumber"), user.externalIds?.find((each) => each.type === "organization")?.value],
    [t("admin.user.otherAddresses"), listed(others)],
  ] as const).filter(([, value]) => value);
  const limited = goes.find((each) => each.type === "settings/drive_and_docs.user_storage_limit");
  const unitOf = (name: string) => unitName(data, data.units.find((each) => `orgUnits/${bareId(each)}` === name) ?? data.root);
  const from = limited?.group ? data.groups.find((group) => `groups/${group.id}` === limited.group)?.name : limited?.orgUnit ? unitOf(limited.orgUnit) : undefined;
  const off = goes.find((each) => each.type === `settings/${serviceStatus}`)?.value.serviceState === "DISABLED";
  return (
    <>
      <section className="ac-box ac-card">
        <h3>{t("admin.user.storage", { name: called(user) })}</h3>
        {storage && <StorageUsed usage={storage} from={from} />}
      </section>
      <section className="ac-box ac-card">
        <h3>{t("admin.user.info")}</h3>
        {facts.length === 0 && <p className="muted">{t("admin.user.noInfo")}</p>}
        <dl className="ac-facts">{facts.map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>
      </section>
      <section className="ac-box ac-card">
        <h3>{t("admin.nav.apps")}</h3>
        <p><ConsoleLink path="managedsettings/service">{t("admin.nav.driveDocs")}</ConsoleLink> · {t(off ? "admin.off" : "admin.on")}</p>
      </section>
      <section className="ac-box ac-card">
        <h3>{t("drives.title")}</h3>
        <p>{t("admin.user.drives", { count: drives.length })}</p>
        {drives.map((drive) => <p key={drive.id} className="muted">{drive.name}</p>)}
      </section>
      <section className="ac-box ac-card">
        <h3>{t("admin.user.sharing")}</h3>
        <label className="ac-choice">
          <input type="checkbox" checked={user.includeInGlobalAddressList} onChange={(event) => adminApi.showUser(user.id, event.target.checked).then(changed, failed(notify))} />
          {t("admin.user.found")}
        </label>
      </section>
    </>
  );
}
