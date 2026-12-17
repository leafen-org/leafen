// Ownership transfer: moving all of one person's files to another.
import { useEffect, useState } from "react";
import { t } from "../i18n";
import { adminApi, type AdminUser } from "./adminApi";
import { Crumbs, PersonField } from "./parts";
import { SideCard } from "./SideCard";
import { failed, type ScreenProps } from "./useAdmin";

export function TransferOwnership({ reload, notify }: ScreenProps) {
  const [from, setFrom] = useState<AdminUser | null>(null);
  const [to, setTo] = useState<AdminUser | null>(null);
  const [busy, setBusy] = useState(false);
  // A person's own page opens this one for them.
  useEffect(() => {
    const asked = new URLSearchParams(window.location.search).get("from");
    if (asked) adminApi.user(asked).then(setFrom, () => undefined);
  }, []);
  const send = () => {
    if (!from || !to || from.id === to.id) return notify(t("admin.transfer.pick"));
    setBusy(true);
    adminApi.transfer(from.id, to.id).then((done) => {
      notify(t("admin.transfer.done", { count: done.leafenFilesTransferred ?? 0 }));
      reload("overview");
    }, failed(notify)).finally(() => setBusy(false));
  };
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.apps") }, { path: "managedsettings", name: t("admin.nav.driveDocs") }, { name: t("admin.transfer.title") }]} />
      <div className="ac-columns">
        <SideCard subject={{ name: t("admin.nav.driveDocs"), icon: "drive" }} />
        <section className="ac-box ac-card">
          <h3>{t("admin.transfer.title")}</h3>
          <p>{t("admin.transfer.body")}</p>
          <div className="ac-form">
            <label>{t("admin.transfer.from")}<PersonField value={from} onChange={setFrom} label={t("admin.transfer.from")} notify={notify} /></label>
            <label>{t("admin.transfer.to")}<PersonField value={to} onChange={setTo} label={t("admin.transfer.to")} notify={notify} /></label>
            <span className="ac-form-buttons"><button className="text-button primary" disabled={busy || !from || !to} onClick={send}>{t("admin.transfer.send")}</button></span>
          </div>
        </section>
      </div>
    </>
  );
}
