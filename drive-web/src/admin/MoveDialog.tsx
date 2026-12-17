// The window that asks for another unit, for people or a shared drive.
import { useState } from "react";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { UnitTree } from "./parts";
import type { AdminData } from "./useAdmin";

/** Whom or what is moved, the units to pick one of, and no change while it is where it was (`from`, "" for several). */
export function MoveDialog({ data, name, from, move, close }: { data: AdminData; name: string; from: string; move: (unit: string) => void; close: () => void }) {
  const [to, setTo] = useState(from);
  return (
    <Dialog title={t("admin.drive.move")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!to || to === from} onClick={() => move(to)}>{t("admin.unit.move")}</button>
      </>
    }>
      <p className="ac-moving"><span className="ac-filter">{name}</span></p>
      <UnitTree data={data} current={to} choose={setTo} />
    </Dialog>
  );
}
