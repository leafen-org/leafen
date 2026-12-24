// An option of a list in the label editor: its name, its badge's colour and
// what it says of itself.
import { useEffect, useRef, useState } from "react";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { Badge, paintOf } from "../../labels/chips";
import type { Choice, Color, Field } from "../../labels/labelsApi";
import type { MenuItem } from "../../Menu";
import { RowTools } from "./FieldCard";
import { badgeColors, colorName } from "./labelAdminApi";
import { SavedText } from "./SavedText";
import type { Draft } from "./useDraft";
import { labelled } from "../../i18n/joined";

export function ChoiceRow({ draft, field, choice, at, count, badge }: { draft: Draft; field: Field; choice: Choice; at: number; count: number; badge: boolean }) {
  const [open, setOpen] = useState(false);
  const { displayName, description, badgeConfig } = choice.properties;
  const state = choice.lifecycle.state;
  const which = { fieldId: field.id, id: choice.id };
  const drop = (disabled = false): MenuItem => ({ label: t("admin.labels.delete"), disabled, onSelect: () => void draft.send([{ deleteSelectionChoice: which }]) });
  const disable = (hideInSearch: boolean) => void draft.send([{ disableSelectionChoice: { ...which, disabledPolicy: { hideInSearch, showInApply: false } } }]);
  const items: MenuItem[] =
    state === "PUBLISHED"
      ? [{ label: t("admin.labels.optionShown"), onSelect: () => disable(false) }, { label: t("admin.labels.optionHidden"), onSelect: () => disable(true) }, drop(true)]
      : state === "DISABLED"
        ? [{ label: t("admin.labels.enable"), onSelect: () => void draft.send([{ enableSelectionChoice: which }]) }, drop()]
        : [drop()];
  const shown = badgeConfig ? <Badge name={displayName} color={badgeConfig.color} /> : displayName;
  return (
    <div className={`label-choice-row${open ? " open" : ""}`} role="group" aria-label={displayName}>
      <div className="label-choice-head">
        <span className="label-choice-number">{at + 1}.</span>
        {open ? (
          <div className="label-choice-name">
            <SavedText label={t("admin.labels.optionName")} required most={40} value={displayName} onSave={(name) => draft.choice(field, choice, { displayName: name })} />
          </div>
        ) : (
          <button className="label-choice-name folded" onClick={() => setOpen(true)}>
            {shown} {description && <span className="label-choice-note">{description}</span>}
          </button>
        )}
        {state === "DISABLED" && (
          <span className="label-choice-off" title={t("admin.labels.optionDisabled")}>
            <Icon name="spam" size={18} label={t("admin.labels.optionDisabled")} />
          </span>
        )}
        <RowTools name={displayName} first={at === 0} last={at === count - 1} move={(by) => draft.moveChoice(field, choice, by)} items={items}>
          <button className="icon-button small" aria-label={t(open ? "details.fold" : "details.unfold")} aria-expanded={open} onClick={() => setOpen(!open)}>
            <Icon name={open ? "up" : "down"} size={18} />
          </button>
        </RowTools>
      </div>
      {open && (
        <div className="label-choice-body">
          {badge && (
            <div className="label-badge-colors">
              <BadgeColor choice={choice} onPick={(color) => draft.choice(field, choice, { badgeConfig: color && { color } })} />
              <span className="label-badge-preview">
                <span>{t("admin.labels.preview")}</span>
                {shown}
              </span>
            </div>
          )}
          <SavedText label={t("admin.labels.optionAbout")} most={140} value={description ?? ""} onSave={(words) => draft.choice(field, choice, { description: words })} />
        </div>
      )}
    </div>
  );
}

/** The badge's colour: what it is, and, pressed, the ones to choose from. */
function BadgeColor({ choice, onPick }: { choice: Choice; onPick: (color?: Color) => void }) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (open) box.current?.querySelector<HTMLElement>("[role=radio][aria-checked=true]")?.focus();
  }, [open]);
  const current = colorName(choice) ?? (choice.properties.badgeConfig ? "other" : "none");
  const words = (name: string) => t(`admin.labels.color.${name}` as MessageKey);
  const pick = (color?: Color) => {
    onPick(color);
    setOpen(false);
    box.current?.querySelector<HTMLElement>(".label-color-box")?.focus();
  };
  return (
    <div
      className="label-color-pick"
      ref={box}
      onBlur={(event) => !event.currentTarget.contains(event.relatedTarget) && setOpen(false)}
      onKeyDown={(event) => event.key === "Escape" && open && (event.stopPropagation(), setOpen(false))}
    >
      <button className="label-color-box" aria-haspopup="true" aria-expanded={open} aria-label={labelled(t("admin.labels.badge"), words(current))} onClick={() => setOpen(!open)}>
        <span className="label-color-name" aria-hidden>
          {t("admin.labels.badge")}
        </span>
        <span className="label-color" style={choice.properties.badgeConfig && { background: paintOf(choice.properties.badgeConfig.color).background }} />
        <span className="grow">{words(current)}</span>
        <Icon name={open ? "up" : "down"} size={18} />
      </button>
      {open && (
        <div className="label-color-list" role="radiogroup" aria-label={t("admin.labels.badge")}>
          <button role="radio" aria-checked={current === "none"} className={`label-color-none${current === "none" ? " on" : ""}`} onClick={() => pick()}>
            <Icon name="close" size={18} /> {words("none")}
          </button>
          {badgeColors.map(({ name, color }) => (
            <button key={name} role="radio" aria-checked={current === name} className={`label-color-cell${current === name ? " on" : ""}`} aria-label={words(name)} title={words(name)} onClick={() => pick(color)}>
              <span className="label-color" style={{ background: paintOf(color).background }} />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
