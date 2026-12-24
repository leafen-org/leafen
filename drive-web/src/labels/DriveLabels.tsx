// The labels suggested for a shared drive's items. A label the organization
// publishes is suggested for every file everywhere, so the window shows which
// there are, and leads an administrator to where they are made.
import { useState, type MouseEvent } from "react";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import { go } from "../router";
import { useDrive } from "../state";
import { fieldsShown, useLabels } from "./labelsApi";
import "./labels.css";

export function DriveLabels({ name }: { name: string }) {
  const { about, closeDialog } = useDrive();
  const labels = (useLabels() ?? []).filter((label) => label.lifecycle.state === "PUBLISHED");
  const administrator = about.leafenOrganization?.administrator === true;
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const open = (event: MouseEvent) => {
    const at = event.currentTarget.getBoundingClientRect();
    setMenu({ x: fromStart(sidesOf(at).start - 160), y: at.bottom + 4 });
  };
  return (
    <Dialog
      title={
        <span className="label-dialog-head">
          <span className="grow" data-dialog-name>{t("labels.ofDrive")}</span>
          {administrator && (
            <button className="icon-button" aria-label={t("row.more")} aria-haspopup="menu" onClick={open}>
              <Icon name="more" />
            </button>
          )}
        </span>
      }
      actions={
        <button className="text-button" onClick={closeDialog}>
          {t("labels.done")}
        </button>
      }
    >
      <p className="label-about">{t("labels.ofDriveWhat", { name })}</p>
      {labels.map((label) => (
        <section key={label.id} className="label-suggested" aria-label={label.properties.title}>
          <div>
            <span className="label-title">{label.properties.title}</span>
            <label>
              {t("labels.everywhere")} <input type="checkbox" role="switch" checked disabled readOnly />
            </label>
          </div>
          {label.properties.description && <small>{label.properties.description}</small>}
          <div className="label-suggested-fields">
            {fieldsShown(label).map((field) => (
              <span key={field.id}>{field.properties.displayName}</span>
            ))}
          </div>
        </section>
      ))}
      {menu && <Menu items={[{ label: t("labels.makeAndEdit"), onSelect: () => (closeDialog(), go("/drive/ac/dc/labels")) }]} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
    </Dialog>
  );
}
