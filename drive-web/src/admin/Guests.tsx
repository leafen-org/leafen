// The console's guests, as the original's: accounts an invitation to a file
// made, no part of the organization, in the unit guests go in. Moved to
// another unit they are one of its people.
import { useState } from "react";
import { formatWhen } from "../format";
import { t } from "../i18n";
import { Icon } from "../icons";
import { adminApi, type AdminUser } from "./adminApi";
import { Filters, type Filter, type Filtered } from "./Filters";
import { called, ConsoleLink, Crumbs, PageFoot, Photo } from "./parts";
import { bareId, usePages, type ScreenProps } from "./useAdmin";

const filters = (): Filter[] => [
  { id: "isSuspended", label: "admin.users.status", kind: "choice", options: [{ value: "false", label: t("admin.users.active") }, { value: "true", label: t("admin.users.suspended") }] },
  { id: "email", label: "admin.users.email", kind: "text" },
];

export function Guests({ data, notify, open }: ScreenProps) {
  const [on, setOn] = useState<Filtered>({});
  const [size, setSize] = useState(20);
  // The unit set to hold guests, made as the first one comes.
  const holding = data.policies.find((policy) => policy.setting.type === "settings/directory.guests" && policy.setting.value.guests === true)?.policyQuery.orgUnit.replace("orgUnits/", "");
  const unit = data.units.find((each) => bareId(each) === holding);
  const wanted = { fields: Object.fromEntries(Object.entries(on).map(([field, { value }]) => [field, value])), orgUnitPath: unit?.orgUnitPath };
  const pages = usePages<AdminUser>(JSON.stringify([wanted, size]), async (pageToken) => {
    if (!unit) return { rows: [] };
    const answer = await adminApi.users({ ...wanted, pageToken, most: size });
    return { rows: answer.users, nextPageToken: answer.nextPageToken };
  }, notify);
  const rows = pages.rows;
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.directory") }, { name: t("admin.guests") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head"><h2>{t("admin.guests")}</h2></header>
          <p className="ac-hint"><Icon name="info" size={18} />{t("admin.guests.about")}</p>
          <Filters filters={filters()} on={on} change={setOn} notify={notify} />
          <table className="ac-table">
            <thead><tr><th>{t("admin.users.name")}</th><th>{t("admin.users.email")}</th><th>{t("admin.users.status")}</th><th>{t("admin.drive.created")}</th></tr></thead>
            <tbody>
              {rows?.length === 0 && <tr><td colSpan={4} className="muted">{t("admin.guests.none")}</td></tr>}
              {rows?.map((user) => (
                <tr key={user.id} className={`ac-opens${user.suspended ? " muted" : ""}`} onClick={() => open(`users/${user.id}`)}>
                  <td><span className="ac-person"><Photo name={called(user)} photo={user.thumbnailPhotoUrl} /><ConsoleLink path={`users/${user.id}`}>{called(user)}</ConsoleLink></span></td>
                  <td>{user.primaryEmail}</td><td>{t(user.suspended ? "admin.users.suspended" : "admin.users.active")}</td><td>{user.creationTime && formatWhen(user.creationTime)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <PageFoot pages={pages} size={size} setSize={setSize} />
        </section>
      </div>
    </>
  );
}
