// A select field's choices in its window: each on a line to drag, opened to be
// renamed, colored or taken out; one more typed under them, added by Enter.
import { useState } from "react";

import * as I from "../icons";
import { MenuLineBetween } from "../MenuParts";
import { Under } from "../Under";
import type { Word, Words } from "../words";
import { ChoiceChip } from "./Cell";
import { COLORS } from "./fieldKinds";
import type { Choice } from "./model";

/** A choice not kept yet has its own name already, so the field's default may be it. */
const fresh = (label: string): Choice => ({ value: `Opt${Array.from(crypto.getRandomValues(new Uint8Array(8)), (one) => "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"[one % 32]).join("")}`, label, color: "gray" });

export function FieldChoices(props: { t: Words; choices: Choice[]; onChoices: (choices: Choice[]) => void; typed: string; onTyped: (typed: string) => void; here: boolean }) {
  const { t, choices, onChoices } = props;
  const [opened, setOpened] = useState("");
  const [dragging, setDragging] = useState("");
  const [over, setOver] = useState("");
  const set = (value: string, next: Partial<Choice>) => onChoices(choices.map((one) => (one.value === value ? { ...one, ...next } : one)));
  const drop = (onto: string) => {
    const [from, to] = [choices.findIndex((one) => one.value === dragging), choices.findIndex((one) => one.value === onto)];
    if (from < 0 || to < 0 || from === to) return;
    const next = [...choices];
    next.splice(to, 0, ...next.splice(from, 1));
    onChoices(next);
  };
  return (
    <div className="m-field-choices">
      {choices.map((choice) => (
        <span key={choice.value} className="m-menu-holder m-field-choice" draggable={opened !== choice.value} data-over={over === choice.value ? "" : undefined}
          onDragStart={(event) => (event.dataTransfer.setData("text/plain", choice.label), setDragging(choice.value))}
          onDragOver={(event) => dragging && (event.preventDefault(), setOver(choice.value))}
          onDragLeave={() => setOver("")} onDragEnd={() => (setDragging(""), setOver(""))}
          onDrop={(event) => (event.preventDefault(), setOver(""), drop(choice.value))}>
          <button type="button" aria-expanded={opened === choice.value} onClick={() => setOpened(opened === choice.value ? "" : choice.value)}>
            <span className="m-field-choice-grip" aria-hidden="true">⠿</span><ChoiceChip choice={choice} /><I.CaretRight size={16} />
          </button>
          {opened === choice.value && (
            <Under label={choice.label} className="m-field-choice-menu" onClose={() => setOpened("")}>
              <input autoFocus maxLength={255} defaultValue={choice.label} aria-label={t("choicesWord")}
                onChange={(event) => event.target.value.trim() && set(choice.value, { label: event.target.value.trim() })}
                onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && (event.preventDefault(), setOpened(""))} />
              <button type="button" className="m-danger" onClick={() => (setOpened(""), onChoices(choices.filter((one) => one.value !== choice.value)))}><I.Trash size={16} /><span>{t("deleteChoice")}</span></button>
              <MenuLineBetween />
              <div className="m-menu-group">{t("colorWord")}</div>
              <div role="listbox" aria-label={t("colorWord")}>
                {COLORS.map((color) => (
                  <button key={color} type="button" role="option" aria-selected={(choice.color ?? "gray") === color} onClick={() => set(choice.value, { color })}>
                    <span className="m-menu-check">{(choice.color ?? "gray") === color && <I.Check size={14} />}</span>
                    <ChoiceChip choice={{ value: color, label: t(`color_${color}` as Word), color }} />
                  </button>
                ))}
              </div>
            </Under>
          )}
        </span>
      ))}
      {choices.length < 100 && (
        <input className="m-field-input" autoFocus={props.here} value={props.typed} maxLength={255} aria-label={t("addChoice")} placeholder={t("choiceTyped")}
          onChange={(event) => props.onTyped(event.target.value)}
          onKeyDown={(event) => {
            if (event.key !== "Enter" || event.nativeEvent.isComposing || !props.typed.trim()) return;
            event.preventDefault();
            event.stopPropagation();
            onChoices(withTyped(choices, props.typed));
            props.onTyped("");
          }} />
      )}
    </div>
  );
}

/** The choices with one more, unless one goes by the name already. */
export const withTyped = (choices: Choice[], typed: string) => {
  const label = typed.trim();
  return !label || choices.length >= 100 || choices.some((one) => one.label.toLowerCase() === label.toLowerCase()) ? choices : [...choices, fresh(label)];
};
