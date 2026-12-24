// A branch step's ways on: each with its name and color and what must hold
// for it ("지정한 규칙이 충족되는 첫 브랜치에서 계속 진행"), the last one, if it
// asks nothing, for everything else.
import { useContext } from "react";

import { useRef, useState } from "react";

import { emojiChar } from "../emoji";
import { EmojiPicker } from "../EmojiPicker";
import * as I from "../icons";
import { SelectField } from "../SelectField";
import { Under } from "../Under";
import type { Word } from "../words";
import { useKnown } from "./context";
import { PickOne } from "./fields";
import { newID, type Branch, type Condition, type Step, type Value } from "./model";
import { Values, VarText } from "./Variables";

const MOST = 15;
// A branch's colors, "none" for the line's own: one that says none has its place's of these, as those made before it could.
export const BRANCH_COLORS = ["blue", "green", "yellow", "orange", "red", "purple"];
const OFFERED = ["none", ...BRANCH_COLORS.slice(0, 5)];
const blank = (): Condition => ({ variable: "", operator: "" });
// A branch for what no other's rule holds for, as what is checked is picked.
const FALLBACK = "fallback";
const OPERATORS: [string, Word][] = [
  ["is", "opIs"], ["is_not", "opIsNot"], ["contains", "opContains"], ["not_contains", "opNotContains"],
  ["greater", "opGreater"], ["less", "opLess"], ["is_empty", "opIsEmpty"], ["is_not_empty", "opIsNotEmpty"],
];
const UNASKED = new Set(["is_empty", "is_not_empty"]);
const NAMED: Record<string, "people" | "channels"> = { user: "people", users: "people", channel: "channels", channels: "channels" };

/** A branch step with one more way on, before the one for everything else. */
export function withBranch(step: Step): Step {
  const branches = step.branches ?? [], rest = branches.length > 1 && !branches.at(-1)!.conditions?.length ? branches.slice(-1) : [];
  return { ...step, branches: [...branches.slice(0, branches.length - rest.length), { id: newID("b"), color: "none", conditions: [blank()], steps: [] }, ...rest] };
}

/** What must hold for a branch, in words: each condition by its value's name, or that no other's held. */
export function conditionsSaid(t: (word: Word, fill?: Record<string, string>) => string, branch: Branch, named: (value: string) => string): string {
  const conditions = (branch.conditions ?? []).filter((one) => one.variable);
  if (conditions.length === 0) return t("wfOtherwiseSaid");
  const said = conditions.map((one) => {
    const how = t(OPERATORS.find(([id]) => id === one.operator)?.[1] ?? "opIs");
    return [named(`{{${one.variable}}}`), how, UNASKED.has(one.operator) ? "" : named(one.value ?? "")].filter(Boolean).join(" ");
  });
  return said.join(` ${t(branch.any ? "wfOrWord" : "wfAndWord")} `);
}

export function BranchField(props: { step: Step; onChange: (step: Step) => void }) {
  const { t } = useKnown();
  const branches = props.step.branches ?? [];
  const put = (next: Branch[]) => props.onChange({ ...props.step, branches: next });
  const set = (at: number, next: Partial<Branch>) => put(branches.map((one, index) => (index === at ? { ...one, ...next } : one)));
  const rest = branches.length > 1 && (branches.at(-1)!.conditions ?? []).length === 0;
  const asks = rest ? branches.slice(0, -1) : branches;
  // One made what is gone on by when no other's rule holds: the last, asking nothing.
  const fallBack = (at: number) => put([...branches.filter((_, index) => index !== at), { ...branches[at]!, name: branches[at]!.name ?? t("wfOtherwise"), conditions: [] }]);
  return (
    <div className="m-wf-branches">
      <p className="m-wf-note"><I.Info size={16} /> <span>{t("wfBranchHelp")}</span></p>
      {asks.map((branch, at) => (
        <fieldset key={branch.id}>
          <legend>{t("wfBranchNumber", { at: at + 1 })}</legend>
          {branches.length > 1 && <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => put(branches.filter((_, index) => index !== at))}><I.Trash size={14} /></button>}
          <span>{t("wfOnlyIf")}</span>
          {(branch.conditions?.length ? branch.conditions : [blank()]).map((condition, index, all) => (
            <ConditionField
              key={index}
              condition={condition}
              onFallback={all.length === 1 && branches.length > 1 && !rest ? () => fallBack(at) : undefined}
              onChange={(next) => set(at, { conditions: all.map((one, other) => (other === index ? next : one)) })}
              onRemove={all.length > 1 ? () => set(at, { conditions: all.filter((_, other) => other !== index) }) : undefined}
            />
          ))}
          <div className="m-wf-question-foot">
            <button
              type="button"
              className="m-plain m-small"
              disabled={!branch.conditions?.length || branch.conditions.length >= 10}
              onClick={() => set(at, { conditions: [...(branch.conditions ?? []), blank()] })}
            ><I.Plus size={14} /> {t("wfAddCondition")}</button>
            {(branch.conditions?.length ?? 0) > 1 && (
              <select value={branch.any ? "any" : "all"} aria-label={t("wfMatch")} onChange={(event) => set(at, { any: event.target.value === "any" || undefined })}>
                <option value="all">{t("wfMatchAll")}</option>
                <option value="any">{t("wfMatchAny")}</option>
              </select>
            )}
          </div>
          <label className="m-wf-field">
            <span>{t("wfBranchName")}<small> {t("optionalWord")}</small></span>
            <NameWithEmoji value={branch.name ?? ""} onChange={(name) => set(at, { name: name || undefined })} />
            <small className="m-dim">{t("wfBranchNameHelp")}</small>
          </label>
          <div className="m-wf-colors" role="radiogroup" aria-label={t("colorWord")}>
            {[...OFFERED, ...(OFFERED.includes(colorOf(branch, at)) ? [] : [colorOf(branch, at)])].map((color) => (
              <button
                key={color}
                type="button"
                role="radio"
                data-color={color}
                aria-checked={colorOf(branch, at) === color}
                aria-label={color === "none" ? t("notifyNothing") : t(`color_${color}` as Word)}
                onClick={() => set(at, { color })}
              />
            ))}
          </div>
        </fieldset>
      ))}
      <button
        type="button"
        className="m-plain m-small"
        disabled={asks.length >= MOST}
        onClick={() => props.onChange(withBranch(props.step))}
      ><I.Plus size={14} /> {t("wfBranch")}</button>
      <label className="m-wf-check">
        <input type="checkbox" checked={rest} onChange={(event) => put(event.target.checked ? [...branches, { id: newID("b"), name: t("wfOtherwise"), color: "none", conditions: [], steps: [] }] : asks)} />
        {t("wfAddOtherwise")}
      </label>
    </div>
  );
}

const NAME_MOST = 60;
/** A branch's name, an emoji put where the caret is by the button at its end. */
function NameWithEmoji(props: { value: string; onChange: (name: string) => void }) {
  const { t } = useKnown();
  const [open, setOpen] = useState(false);
  const field = useRef<HTMLInputElement>(null);
  const put = (name: string) => {
    const at = field.current?.selectionStart ?? props.value.length;
    props.onChange(`${props.value.slice(0, at)}${emojiChar(name) ?? `:${name}:`}${props.value.slice(at)}`.slice(0, NAME_MOST));
    setOpen(false);
    field.current?.focus();
  };
  return (
    <span className="m-wf-counted m-wf-branch-name">
      <input ref={field} value={props.value} maxLength={NAME_MOST} placeholder={t("wfBranchNameExample")} onChange={(event) => props.onChange(event.target.value)} />
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("wfAddEmoji")} title={t("wfAddEmoji")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Smile size={16} /></button>
        {open && <Under plain label={t("wfAddEmoji")} onClose={() => setOpen(false)}><EmojiPicker t={t} onClose={() => setOpen(false)} onPick={put} /></Under>}
      </span>
    </span>
  );
}

const colorOf = (branch: Branch, at: number) => branch.color ?? BRANCH_COLORS[at % BRANCH_COLORS.length]!;

// What is checked first; then how; then with what — each asked once the one before is chosen.
function ConditionField(props: { condition: Condition; onChange: (next: Condition) => void; onFallback?: () => void; onRemove?: () => void }) {
  const known = useKnown();
  const { t } = known;
  const { values, nameOf } = useContext(Values);
  const { condition } = props;
  const about = values.find((one) => one.name === condition.variable);
  const named = about && NAMED[about.type];
  const places = [...new Set(values.map((one) => one.from))];
  const asks = condition.operator !== "" && !UNASKED.has(condition.operator);
  const words = condition.value ?? "";
  return (
    <div className="m-wf-condition">
      <SelectField label={t("wfPickVariable")} value={condition.variable} placeholder={t("wfPickVariable")} search
        onChange={(variable) => (variable === FALLBACK ? props.onFallback?.() : props.onChange({ variable, operator: "", value: undefined }))}
        options={[...(props.onFallback ? [{ value: FALLBACK, label: t("wfOtherwise"), about: t("wfOtherwiseSaid"), part: t("wfFallback") }] : []),
          ...places.flatMap((from) => values.filter((one: Value) => one.from === from).map((one) => ({ value: one.name, label: one.label, part: nameOf(from) })))]} />
      {condition.variable && (
        <select value={condition.operator} aria-label={t("operatorWord")} onChange={(event) => props.onChange({ ...condition, operator: event.target.value })}>
          {!condition.operator && <option value="">{t("wfPickOperator")}</option>}
          {OPERATORS.filter(([id]) => (!named || !["contains", "not_contains"].includes(id)) && (!["greater", "less"].includes(id) || about?.type === "number" || condition.operator === id))
            .map(([id, word]) => <option key={id} value={id}>{t(word)}</option>)}
        </select>
      )}
      {asks && (named
        ? <PickOne label={t("valueWord")} placeholder={t("choosePlaceholder")} choices={known[named]} of={[about!.type]} value={words} onPick={(value) => props.onChange({ ...condition, value })} />
        : <VarText label={t("valueWord")} value={words} placeholder={t("valueWord")} onChange={(value) => props.onChange({ ...condition, value })} />)}
      {props.onRemove && <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={props.onRemove}><I.Close size={14} /></button>}
    </div>
  );
}
