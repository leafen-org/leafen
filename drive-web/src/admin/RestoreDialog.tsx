// Bringing back what a person or a shared drive deleted for good in the
// last 25 days, between two days of them.
import { useState } from "react";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import type { Restored } from "../restoreWire.generated";
import { failed, type Notify } from "./useAdmin";

/** A day as its field keeps it, by the person's own clock. */
export const day = (offset: number) => {
  const at = new Date();
  at.setDate(at.getDate() + offset);
  return [at.getFullYear(), String(at.getMonth() + 1).padStart(2, "0"), String(at.getDate()).padStart(2, "0")].join("-");
};

export function RestoreDialog({ name, restore, close, done, notify }: {
  name: string; restore: (from: string, to: string) => Promise<Restored>; close: () => void; done: () => void; notify: Notify;
}) {
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [busy, setBusy] = useState(false);
  const run = () => {
    setBusy(true);
    restore(new Date(`${from}T00:00:00`).toISOString(), new Date(`${to}T23:59:59.999`).toISOString())
      .then((answer) => (notify(t("admin.restoreData.done", { count: answer.restored })), close(), done()), (error) => (setBusy(false), failed(notify)(error)));
  };
  return (
    <Dialog title={t("admin.restoreData.title")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={busy || !from || !to} onClick={run}>{t("admin.restore")}</button>
      </>
    }>
      <p className="ac-moving"><span className="ac-filter">{name}</span></p>
      <p className="muted">{t("admin.restoreData.body")}</p>
      <div className="ac-form two">
        <label>{t("admin.restoreData.from")}<input type="date" value={from} min={day(-25)} max={to || day(0)} onChange={(event) => setFrom(event.target.value)} /></label>
        <label>{t("admin.restoreData.to")}<input type="date" value={to} min={from || day(-25)} max={day(0)} onChange={(event) => setTo(event.target.value)} /></label>
      </div>
    </Dialog>
  );
}
