// The console's people: the server's accounts by their unit in Drive and
// Office, a page at a time, narrowed by what is known of them. Making,
// suspending and deleting an account and its sign-in are the server's own
// administration's.
import { useEffect, useState } from "react";
import { eachItem } from "../files/each";
import { t } from "../i18n";
import { Icon } from "../icons";
import { adminApi, type AdminUser, type UserStorage } from "./adminApi";
import { downloadCsv } from "./csv";
import { Filters, type Filter, type Filtered } from "./Filters";
import { MoveDialog } from "./MoveDialog";
import { called, ConsoleLink, Crumbs, PageFoot, Photo, UnitChooser } from "./parts";
import { bareId, failed, shownBytes, unitAt, unitName, usePages, type ScreenProps } from "./useAdmin";

/** What narrows the list, each by the field Google's search of people calls it. */
const filters = (): Filter[] => [
  { id: "name", label: "admin.users.name", kind: "text" },
  { id: "email", label: "admin.users.email", kind: "text" },
  { id: "isSuspended", label: "admin.users.status", kind: "choice", options: [{ value: "false", label: t("admin.users.active") }, { value: "true", label: t("admin.users.suspended") }] },
  { id: "isAdmin", label: "admin.users.role", kind: "choice", options: [{ value: "true", label: t("admin.user.administrator") }, { value: "false", label: t("admin.user.notAdministrator") }] },
  { id: "orgTitle", label: "admin.user.title", kind: "text" },
  { id: "orgDepartment", label: "admin.user.department", kind: "text" },
  { id: "orgCostCenter", label: "admin.user.costCenter", kind: "text" },
];

export function Users({ data, reload, notify, open }: ScreenProps) {
  const [unitId, setUnitId] = useState("");
  const [on, setOn] = useState<Filtered>({});
  const [size, setSize] = useState(20);
  const [busy, setBusy] = useState(false);
  // Those chosen on this page, to move at once.
  const [chosen, setChosen] = useState<string[]>([]);
  const [moving, setMoving] = useState(false);
  const [used, setUsed] = useState<Record<string, UserStorage>>({});
  const unit = data.units.find((candidate) => bareId(candidate) === unitId);
  const wanted = { fields: Object.fromEntries(Object.entries(on).map(([field, { value }]) => [field, value])), orgUnitPath: unit?.orgUnitPath };
  const pages = usePages<AdminUser>(JSON.stringify([wanted, size]), (pageToken) =>
    adminApi.users({ ...wanted, pageToken, most: size }).then((answer) => ({ rows: answer.users, nextPageToken: answer.nextPageToken })), notify);
  const rows = pages.rows;
  const picked = rows?.filter((user) => chosen.includes(user.id)) ?? [];
  const move = async (to: string) => {
    const path = data.units.find((each) => bareId(each) === to)?.orgUnitPath ?? "/";
    setMoving(false);
    const { failed: left } = await eachItem(picked, (user) => adminApi.moveUser(user.id, path));
    if (left.length) failed(notify)(left[0].error);
    else notify(t("admin.users.movedMany", { count: picked.length }));
    setChosen(left.map(({ item }) => item.id));
    pages.again();
    reload("overview");
  };
  useEffect(() => {
    if (!rows?.length) return;
    let live = true;
    adminApi.storageOf(rows.map((user) => user.id)).then((each) => live && setUsed(Object.fromEntries(each.map((one) => [one.userId, one]))), () => undefined);
    return () => {
      live = false;
    };
  }, [rows]);
  const download = async () => {
    setBusy(true);
    try {
      const lines = [[t("admin.users.name"), t("admin.users.email"), t("admin.users.status"), t("admin.users.unit"), t("admin.user.title"), t("admin.user.department"), t("admin.user.costCenter")]];
      for (let pageToken: string | undefined = ""; pageToken !== undefined;) {
        const page: { users: AdminUser[]; nextPageToken?: string } = await adminApi.users({ ...wanted, pageToken, most: 500 });
        for (const user of page.users) {
          const work = user.organizations?.[0];
          lines.push([called(user), user.primaryEmail, t(user.suspended ? "admin.users.suspended" : "admin.users.active"), user.orgUnitPath, work?.title ?? "", work?.department ?? "", work?.costCenter ?? ""]);
        }
        pageToken = page.nextPageToken;
      }
      downloadCsv("users", lines);
    } catch (error) {
      failed(notify)(error);
    }
    setBusy(false);
  };
  return (
    <>
      <Crumbs steps={[{ name: t("admin.users") }]} />
      <div className="ac-columns">
        <UnitChooser data={data} current={unitId} choose={setUnitId} all={t("admin.users.all")} one={t("admin.users.one")} />
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("admin.users")}</h2>
            <span>{unit ? t("admin.users.showingUnit", { unit: unitName(data, unit) }) : t("admin.users.showingAll")}</span>
            <a className="ac-link" href="/server/users">{t("admin.users.add")}</a>
            <button className="ac-link" disabled={busy} onClick={() => void download()}>{t("admin.users.download")}</button>
          </header>
          {picked.length ? (
            <div className="ac-picked">
              <button className="icon-button small" aria-label={t("admin.clearChoice")} onClick={() => setChosen([])}><Icon name="close" size={18} /></button>
              <span>{t("admin.users.chosen", { count: picked.length })}</span>
              <button className="text-button" onClick={() => setMoving(true)}>{t("admin.drive.move")}</button>
            </div>
          ) : <Filters filters={filters()} on={on} change={setOn} notify={notify} />}
          <table className="ac-table">
            <thead>
              <tr>
                <th className="ac-pick">
                  <input type="checkbox" aria-label={t("admin.chooseAll")} checked={Boolean(rows?.length) && picked.length === rows?.length}
                    onChange={(event) => setChosen(event.target.checked ? rows?.map((user) => user.id) ?? [] : [])} />
                </th>
                <th>{t("admin.users.name")}</th><th>{t("admin.users.email")}</th><th>{t("admin.users.status")}</th><th>{t("admin.users.unit")}</th>
                <th className="number">{t("admin.drive.usage")}</th>
              </tr>
            </thead>
            <tbody>
              {rows?.length === 0 && <tr><td colSpan={6} className="muted">{t("admin.users.none")}</td></tr>}
              {rows?.map((user) => (
                <tr key={user.id} className={`ac-opens${user.suspended ? " muted" : ""}`} onClick={() => open(`users/${user.id}`)}>
                  <td className="ac-pick" onClick={(event) => event.stopPropagation()}>
                    <input type="checkbox" aria-label={t("admin.choose", { name: called(user) })} checked={chosen.includes(user.id)}
                      onChange={(event) => setChosen(event.target.checked ? [...chosen, user.id] : chosen.filter((id) => id !== user.id))} />
                  </td>
                  <td><span className="ac-person"><Photo name={called(user)} photo={user.thumbnailPhotoUrl} /><ConsoleLink path={`users/${user.id}`}>{called(user)}</ConsoleLink></span></td>
                  <td><Address user={user} /></td>
                  <td>{t(user.suspended ? "admin.users.suspended" : "admin.users.active")}</td>
                  <td>{unitName(data, unitAt(data, user.orgUnitPath))}</td>
                  <td className="number">{used[user.id] ? shownBytes(used[user.id].usageBytes) : ""}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <PageFoot pages={pages} size={size} setSize={setSize} />
        </section>
      </div>
      {moving && <MoveDialog data={data} name={picked.length === 1 ? called(picked[0]) : t("admin.users.chosen", { count: picked.length })} from="" move={(to) => void move(to)} close={() => setMoving(false)} />}
    </>
  );
}

/** A person's address, with a word beside one the server hasn't confirmed as theirs. */
export function Address({ user }: { user: AdminUser }) {
  const claimed = user.emails?.some((email) => email.primary && !email.verified);
  return <>{user.primaryEmail}{claimed && <span className="muted small"> {t("admin.users.unverified")}</span>}</>;
}
