// Adding fields to a label: how many of each type, and how the label looks
// with them.
import { useState } from "react";
import { Dialog } from "../../dialogs/Dialog";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { useDrive } from "../../state";
import { fieldTypes, typeIcons, typeOf, typeOptions, type FieldType } from "./FieldCard";
import { LabelPreview } from "./LabelPreview";
import type { AdminLabel, NewField } from "./labelAdminApi";
import type { Field } from "../../labels/labelsApi";

export const FIELDS_MOST = 10;

export function AddFields({ label, onAdd }: { label: AdminLabel; onAdd: (fields: NewField[]) => void }) {
  const { closeDialog } = useDrive();
  const [counts, setCounts] = useState<Partial<Record<FieldType, number>>>({});
  const hasBadge = label.fields.some((field) => typeOf(field) === "badge");
  const added = fieldTypes.flatMap((type) => Array.from({ length: counts[type] ?? 0 }, () => type));
  const room = FIELDS_MOST - label.fields.length - added.length;
  const most = (type: FieldType) => room <= 0 || (type === "badge" && (hasBadge || Boolean(counts.badge)));
  const turn = (type: FieldType, by: number) => setCounts({ ...counts, [type]: (counts[type] ?? 0) + by });
  const made = added.map((type): NewField => ({ properties: { displayName: t("admin.labels.newField") }, ...typeOptions(type) }));
  return (
    <Dialog
      title={t("admin.labels.addField")}
      wide
      actions={
        <>
          <span className="label-add-note grow">
            {room <= 0 ? t("admin.labels.fieldsMost") : counts.badge || hasBadge ? t("admin.labels.oneBadge") : ""}
          </span>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="pill-button primary" disabled={!added.length} onClick={() => (onAdd(made), closeDialog())}>
            {t("admin.labels.addField")}
          </button>
        </>
      }
    >
      <div className="label-add-fields">
        <div>
          <p>{t("admin.labels.addFieldWhat")}</p>
          {fieldTypes.map((type) => {
            const name = t(`admin.labels.type.${type}` as MessageKey);
            return (
              <div key={type} className={`label-add-type${counts[type] ? " on" : ""}`} role="group" aria-label={name}>
                <Icon name={typeIcons[type]} size={22} />
                <span className="grow">
                  <strong>{name}</strong>
                  <small>{t(`admin.labels.about.${type}` as MessageKey)}</small>
                </span>
                <button className="icon-button small" aria-label={t("admin.labels.fewer", { name })} disabled={!counts[type]} onClick={() => turn(type, -1)}>
                  <span aria-hidden>−</span>
                </button>
                <span className="label-add-count" aria-live="polite">
                  {counts[type] ?? 0}
                </span>
                <button className="icon-button small" aria-label={t("admin.labels.moreOf", { name })} disabled={most(type)} onClick={() => turn(type, 1)}>
                  <Icon name="plus" size={18} />
                </button>
              </div>
            );
          })}
        </div>
        <aside>
          <h3>{t("admin.labels.preview")}</h3>
          <LabelPreview label={{ ...label, fields: [...label.fields, ...made.map(asShown)] }} />
        </aside>
      </div>
    </Dialog>
  );
}

/** A field not yet made, as the label shows it. */
const asShown = (field: NewField, at: number): Field => ({
  ...(field as unknown as Field),
  id: `new ${at}`,
  lifecycle: { state: "PUBLISHED" },
  displayHints: { disabled: false, shownInApply: true },
  ...(field.selectionOptions ? { selectionOptions: { listOptions: field.selectionOptions.listOptions, choices: [] } } : {}),
});
