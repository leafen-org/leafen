// A field of a label in its editor: folded to its name, or open to what it
// asks for — its type while it isn't published, how a day is shown, its
// options, and whether it is asked to be filled in.
import { useState, type MouseEvent, type ReactNode } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import { Dialog } from "../../dialogs/Dialog";
import { ConfirmDialog } from "../../dialogs/ConfirmDialog";
import { sentences, t, type MessageKey } from "../../i18n";
import { Icon, type IconName } from "../../icons";
import { kindOf, mostOf, type Field } from "../../labels/labelsApi";
import { Menu, type MenuItem } from "../../Menu";
import { useDrive } from "../../state";
import { ChoiceRow } from "./ChoiceRow";
import { badged, badgeColors, type Change, type NewField } from "./labelAdminApi";
import { SavedText } from "./SavedText";
import type { Draft } from "./useDraft";

/** The fields there are to add: a badge's list, then each type. */
export const fieldTypes = ["badge", "one", "some", "number", "date", "text", "person"] as const;
export type FieldType = (typeof fieldTypes)[number];
export const typeIcons: Record<FieldType, IconName> = { badge: "tag", one: "oneOf", some: "someOf", number: "number", date: "date", text: "text", person: "person" };

export function typeOf(field: Field): FieldType {
  const kind = kindOf(field);
  if (kind === "selection") return badged(field) ? "badge" : mostOf(field) > 1 ? "some" : "one";
  return kind === "integer" ? "number" : kind === "date" ? "date" : kind === "user" ? "person" : "text";
}

const optionNames = (badge: boolean) => [1, 2, 3].map((number) => t(badge ? "admin.labels.badgeOption" : "admin.labels.option", { number }));

/** A field's options as the API takes a type: a list begins with three. */
export function typeOptions(type: FieldType): Omit<NewField, "properties"> {
  switch (type) {
    case "badge":
      return {
        selectionOptions: {
          choices: optionNames(true).map((displayName, at) => ({ properties: { displayName, badgeConfig: { color: [badgeColors[2], badgeColors[1], badgeColors[3]][at].color } } })),
        },
      };
    case "one":
      return { selectionOptions: { choices: optionNames(false).map((displayName) => ({ properties: { displayName } })) } };
    case "some":
      return { selectionOptions: { listOptions: { maxEntries: 10 }, choices: optionNames(false).map((displayName) => ({ properties: { displayName } })) } };
    case "number":
      return { integerOptions: {} };
    case "date":
      return { dateOptions: { dateFormatType: "LONG_DATE" } };
    case "person":
      return { userOptions: {} };
    default:
      return { textOptions: {} };
  }
}

export const keep = { hideInSearch: false, showInApply: false };

/** The up and down buttons, and the menu's, at the end of a field or an option. */
export function RowTools({ name, first, last, move, items, children }: { name: string; first: boolean; last: boolean; move: (by: number) => void; items: MenuItem[]; children: ReactNode }) {
  const [menu, setMenu] = useState<{ end: number; y: number } | null>(null);
  const open = (event: MouseEvent) => {
    const at = event.currentTarget.getBoundingClientRect();
    setMenu({ end: endOf(at), y: at.bottom + 2 });
  };
  return (
    <span className="label-row-tools">
      <span className="label-row-moves">
        <button className="icon-button small" aria-label={t("admin.labels.moveUp", { name })} disabled={first} onClick={() => move(-1)}>
          <Icon name="up" size={18} />
        </button>
        <button className="icon-button small" aria-label={t("admin.labels.moveDown", { name })} disabled={last} onClick={() => move(1)}>
          <Icon name="down" size={18} />
        </button>
      </span>
      <button className="icon-button small" aria-label={t("admin.labels.actionsOf", { name })} aria-haspopup="menu" onClick={open}>
        <Icon name="more" size={18} />
      </button>
      {children}
      {menu && <Menu items={items} end={menu.end} y={menu.y} onClose={() => setMenu(null)} />}
    </span>
  );
}

export function FieldCard({ draft, field, at, count, open, setOpen }: { draft: Draft; field: Field; at: number; count: number; open: boolean; setOpen: (open: boolean) => void }) {
  const { openDialog } = useDrive();
  const { id, lifecycle } = field;
  const name = field.properties.displayName;
  const type = typeOf(field);
  const published = lifecycle.state !== "UNPUBLISHED_DRAFT";
  const drop: MenuItem = { label: t("admin.labels.delete"), onSelect: () => void draft.send([{ deleteField: { id } }]) };
  const items: MenuItem[] =
    lifecycle.state === "PUBLISHED"
      ? [
          {
            label: t("admin.labels.disable"),
            onSelect: () =>
              openDialog(
                <ConfirmDialog title={t("admin.labels.disableAsk", { name })} action={t("admin.labels.disableShow")} onConfirm={() => void draft.send([{ disableField: { id, disabledPolicy: keep } }])}>
                  {t("admin.labels.disableFieldWhat")}
                </ConfirmDialog>,
              ),
          },
        ]
      : published
        ? [{ label: t("admin.labels.enable"), onSelect: () => void draft.send([{ enableField: { id } }]) }, drop]
        : [drop];
  const retype = (next: FieldType) => void draft.send([{ updateFieldType: { id, ...typeOptions(next) } }]);
  const choices = field.selectionOptions?.choices ?? [];
  const addChoices = (names: string[]) =>
    void draft.send(
      names.map((displayName, number): Change => {
        const badgeConfig = type === "badge" ? { color: badgeColors[(choices.length + number) % badgeColors.length].color } : undefined;
        return { createSelectionChoice: { fieldId: id, choice: { properties: { displayName, badgeConfig } } } };
      }),
    );
  return (
    <section className={`label-field-card${open ? " open" : ""}${lifecycle.state === "DISABLED" ? " disabled" : ""}`} aria-label={name}>
      <div className="label-field-head">
        <span className="label-field-type" title={t(`admin.labels.type.${type}` as MessageKey)}>
          <Icon name={typeIcons[type]} size={20} label={t(`admin.labels.type.${type}` as MessageKey)} />
        </span>
        {open ? (
          <div className="label-field-title">
            <SavedText label={t("admin.labels.fieldName")} required most={40} value={name} focus={!published} onSave={(displayName) => draft.field(field, { displayName })} />
          </div>
        ) : (
          <button className="label-field-title folded" onClick={() => setOpen(true)}>
            {name}
            {field.properties.required && <span className="label-star">*</span>}
            {lifecycle.state === "DISABLED" && <span className="muted"> {t("admin.labels.disabled")}</span>}
          </button>
        )}
        <RowTools name={name} first={at === 0} last={at === count - 1} move={(by) => draft.moveField(field, by)} items={items}>
          <button className="icon-button small" aria-label={t(open ? "details.fold" : "details.unfold")} aria-expanded={open} onClick={() => setOpen(!open)}>
            <Icon name={open ? "up" : "down"} size={18} />
          </button>
        </RowTools>
      </div>
      {open && (
        <div className="label-field-body">
          {!published && type !== "badge" && (
            <label className="label-select">
              <span>{t("admin.labels.fieldType")}</span>
              <select value={type} onChange={(event) => retype(event.target.value as FieldType)}>
                {fieldTypes.filter((each) => each !== "badge").map((each) => (
                  <option key={each} value={each}>
                    {t(`admin.labels.type.${each}` as MessageKey)}
                  </option>
                ))}
              </select>
            </label>
          )}
          {type === "date" && (
            <label className="label-select wide">
              <span>{t("admin.labels.dateFormat")}</span>
              <select value={field.dateOptions?.dateFormatType} onChange={(event) => void draft.send([{ updateFieldType: { id, dateOptions: { dateFormatType: event.target.value } } }])}>
                <option value="LONG_DATE">{t("admin.labels.longDate", { day: new Date().toLocaleDateString(document.documentElement.lang || undefined, { dateStyle: "long" }) })}</option>
                <option value="SHORT_DATE">{t("admin.labels.shortDate", { day: new Date().toLocaleDateString(document.documentElement.lang || undefined, { dateStyle: "short" }) })}</option>
              </select>
            </label>
          )}
          {field.selectionOptions && <h4>{t("admin.labels.options")}</h4>}
          {type === "person" && !published && (
            <label className="label-check">
              <input type="checkbox" checked={mostOf(field) > 1} onChange={(event) => void draft.send([{ updateFieldType: { id, userOptions: event.target.checked ? { listOptions: { maxEntries: 10 } } : {} } }])} />
              {t("admin.labels.manyPeople")}
            </label>
          )}
          <label className="label-check">
            <input type="checkbox" checked={Boolean(field.properties.required)} onChange={(event) => draft.field(field, { required: event.target.checked })} />
            {t(`admin.labels.require.${field.selectionOptions ? "list" : type}` as MessageKey)}
            <span title={t("admin.labels.requireWhat")}>
              <Icon name="info" size={18} label={t("admin.labels.requireWhat")} />
            </span>
          </label>
          {field.selectionOptions && (
            <>
              <div className="label-choices">
                {choices.map((choice, order) => (
                  <ChoiceRow key={choice.id} draft={draft} field={field} choice={choice} at={order} count={choices.length} badge={type === "badge"} />
                ))}
              </div>
              <div className="label-choice-adds">
                <button className="outline-button" disabled={choices.length >= OPTIONS_MOST} title={choices.length >= OPTIONS_MOST ? t("admin.labels.optionsMost") : undefined}
                  onClick={() => addChoices([t(type === "badge" ? "admin.labels.badgeOption" : "admin.labels.option", { number: choices.length + 1 })])}>
                  {t("admin.labels.addOption")}
                </button>
                <button className="outline-button" disabled={choices.length >= OPTIONS_MOST} title={choices.length >= OPTIONS_MOST ? t("admin.labels.optionsMost") : undefined}
                  onClick={() => openDialog(<PasteOptions room={OPTIONS_MOST - choices.length} onAdd={addChoices} />)}>
                  {t("admin.labels.pasteOptions")}
                </button>
              </div>
            </>
          )}
        </div>
      )}
    </section>
  );
}

/** The most options a field holds, and the longest an option's name is. */
const OPTIONS_MOST = 200;
const OPTION_NAME_MOST = 40;

/** Many options at once, a line each: what doesn't fit, or is cut to an option's length, is said before it's added. */
function PasteOptions({ room, onAdd }: { room: number; onAdd: (names: string[]) => void }) {
  const { closeDialog } = useDrive();
  const [text, setText] = useState("");
  const lines = text.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);
  const names = lines.slice(0, room).map((line) => line.slice(0, OPTION_NAME_MOST));
  const left = lines.length - names.length;
  const long = lines.slice(0, room).filter((line) => line.length > OPTION_NAME_MOST).length;
  return (
    <Dialog
      title={t("admin.labels.pasteOptions")}
      wide="options"
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="pill-button primary" disabled={!names.length} onClick={() => (onAdd(names), closeDialog())}>
            {t("admin.labels.addOption")}
          </button>
        </>
      }
    >
      <p className="dialog-text">{t("admin.labels.pasteWhat")}</p>
      <textarea className="text-field" rows={6} autoFocus aria-label={t("admin.labels.content")} placeholder={t("admin.labels.content")} value={text} onChange={(event) => setText(event.target.value)} />
      {names.length > 0 && (
        <p className="dialog-text" aria-live="polite">
          {sentences([t("admin.labels.pasteCount", { count: names.length }), left > 0 && t("admin.labels.pasteNoRoom", { count: left }),
            long > 0 && t("admin.labels.pasteLong", { count: long })])}
        </p>
      )}
    </Dialog>
  );
}
