// A branch step's ways on: each with its name and color and what must hold
// for it ("지정한 규칙이 충족되는 첫 브랜치에서 계속 진행"), the last one, if it
// asks nothing, for everything else.
import { useContext } from "react";

import * as I from "../icons";
import type { Word } from "../words";
import { useKnown } from "./context";
import { PickOne } from "./fields";
import { newID, type Branch, type Condition, type Step, type Value } from "./model";
import { Values, VarText } from "./Variables";

const MOST = 15;
export const BRANCH_COLORS = ["blue", "green", "yellow", "orange", "red", "purple"];
const OPERATORS: [string, Word][] = [
  ["is", "opIs"], ["is_not", "opIsNot"], ["contains", "opContains"], ["not_contains", "opNotContains"],
  ["greater", "opGreater"], ["less", "opLess"], ["is_empty", "opIsEmpty"], ["is_not_empty", "opIsNotEmpty"],
];
const NAMED: Record<string, "people" | "channels"> = { user: "people", users: "people", channel: "channels", channels: "channels" };

export function BranchField(props: { step: Step; onChange: (step: Step) => void }) {
  const { t } = useKnown();
  const branches = props.step.branches ?? [];
  const put = (next: Branch[]) => props.onChange({ ...props.step, branches: next });
  const set = (at: number, next: Partial<Branch>) => put(branches.map((one, index) => (index === at ? { ...one, ...next } : one)));
  const rest = branches.length > 1 && (branches.at(-1)!.conditions ?? []).length === 0;
  const asks = rest ? branches.slice(0, -1) : branches;
  return (
    <div className="m-wf-branches">
      <p className="m-dim">{t("wfBranchHelp")}</p>
      {asks.map((branch, at) => (
        <fieldset key={branch.id}>
          <legend>{t("wfBranchNumber", { at: at + 1 })}</legend>
          {branches.length > 1 && <button type="button" className="m-icon-button" aria-label={t("delete")} title={t("delete")} onClick={() => put(branches.filter((_, index) => index !== at))}><I.Trash size={14} /></button>}
          <span>{t("wfOnlyIf")}</span>
          {(branch.conditions?.length ? branch.conditions : [{ variable: "", operator: "is" }]).map((condition, index, all) => (
            <ConditionField
              key={index}
              condition={condition}
              onChange={(next) => set(at, { conditions: all.map((one, other) => (other === index ? next : one)) })}
              onRemove={all.length > 1 ? () => set(at, { conditions: all.filter((_, other) => other !== index) }) : undefined}
            />
          ))}
          <div className="m-wf-question-foot">
            <button
              type="button"
              className="m-plain m-small"
              disabled={!branch.conditions?.length || branch.conditions.length >= 10}
              onClick={() => set(at, { conditions: [...(branch.conditions ?? []), { variable: "", operator: "is" }] })}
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
            <input value={branch.name ?? ""} maxLength={60} onChange={(event) => set(at, { name: event.target.value || undefined })} />
          </label>
          <div className="m-wf-colors" role="radiogroup" aria-label={t("colorWord")}>
            {BRANCH_COLORS.map((color) => (
              <button
                key={color}
                type="button"
                role="radio"
                data-color={color}
                aria-checked={(branch.color ?? BRANCH_COLORS[at % BRANCH_COLORS.length]) === color}
                aria-label={t(`color_${color}` as Word)}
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
        onClick={() => put([...asks, { id: newID("b"), conditions: [], steps: [] }, ...(rest ? branches.slice(-1) : [])])}
      ><I.Plus size={14} /> {t("wfBranch")}</button>
      <label className="m-wf-check">
        <input type="checkbox" checked={rest} onChange={(event) => put(event.target.checked ? [...branches, { id: newID("b"), name: t("wfOtherwise"), conditions: [], steps: [] }] : asks)} />
        {t("wfAddOtherwise")}
      </label>
    </div>
  );
}

function ConditionField(props: { condition: Condition; onChange: (next: Condition) => void; onRemove?: () => void }) {
  const known = useKnown();
  const { t } = known;
  const { values, nameOf } = useContext(Values);
  const { condition } = props;
  const about = values.find((one) => one.name === condition.variable);
  const named = about && NAMED[about.type];
  const places = [...new Set(values.map((one) => one.from))];
  const asks = !["is_empty", "is_not_empty"].includes(condition.operator);
  const words = condition.value ?? "";
  return (
    <div className="m-wf-condition">
      <select value={condition.variable} aria-label={t("wfPickVariable")} onChange={(event) => props.onChange({ ...condition, variable: event.target.value, value: undefined })}>
        <option value="">{t("wfPickVariable")}</option>
        {places.map((from) => (
          <optgroup key={from} label={nameOf(from)}>
            {values.filter((one: Value) => one.from === from).map((one) => <option key={one.name} value={one.name}>{one.label}</option>)}
          </optgroup>
        ))}
      </select>
      <select value={condition.operator} aria-label={t("operatorWord")} onChange={(event) => props.onChange({ ...condition, operator: event.target.value })}>
        {OPERATORS.filter(([id]) => !named || !["greater", "less", "contains", "not_contains"].includes(id)).map(([id, word]) => <option key={id} value={id}>{t(word)}</option>)}
      </select>
      {asks && (named
        ? <PickOne label={t("valueWord")} placeholder={t("choosePlaceholder")} choices={known[named]} of={[about!.type]} value={words} onPick={(value) => props.onChange({ ...condition, value })} />
        : <VarText label={t("valueWord")} value={words} placeholder={t("valueWord")} onChange={(value) => props.onChange({ ...condition, value })} />)}
      {props.onRemove && <button type="button" className="m-icon-button" aria-label={t("delete")} onClick={props.onRemove}><I.Close size={14} /></button>}
    </div>
  );
}
