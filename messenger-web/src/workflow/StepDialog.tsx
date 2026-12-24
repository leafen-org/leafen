// The window that adds a step or changes one: on the left what there is to look
// through, on the right the steps of it; then what the step chosen is told.
import { useState } from "react";

import { Confirm, Over } from "../Confirm";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { useKnown } from "./context";
import { StepField } from "./fields";
import { BranchField } from "./Branches";
import { appCategories, appKind } from "./appSteps";
import { FormImport } from "./FormImport";
import { called, CATEGORIES, filled, kindOf, missingIn, newID, type Step, type Value } from "./model";
import { RequiredHere, useRequired } from "./required";
import { answersMessage } from "./starters";
import { Values } from "./Variables";
import { listed } from "../namesSaid";

const ICONS: Record<string, typeof I.Thread> = {
  lists: I.ListTable, messages: I.Thread, people: I.Person, forms: I.Checklist, utilities: I.Gear, channels: I.Hash, canvases: I.Canvas, sheets: I.ListTable,
};
/** A step's mark: its category's. */
export const stepIcon = (type: string) => ICONS[kindOf(type)?.category ?? ""] ?? I.Workflow;

// The steps the window offers first, "빠른 단계".
const QUICK = ["repeat", "send_channel", "form", "branch", "send_user"];
// The kinds of value a repeat goes through, and the steps that give one.
const COLLECTIONS = new Set(["items", "users", "channels", "texts", "files", "values"]);
const GATHERS = ["collect", "list_find", "channel_info"];
// The steps that write a message: after a form, theirs starts with its answers.
const WRITES = new Set(["send_channel", "send_user", "reply", "send_ephemeral"]);

/** A step just added, as it begins: a message after a form with the form's answers in it. */
export function begun(t: Words, type: string, form?: Step): Step {
  if (type === "branch") return { id: newID("s"), type, branches: [{ id: newID("b"), color: "none", conditions: [], steps: [] }] };
  // A minute, until another is written.
  if (type === "delay") return { id: newID("s"), type, inputs: { seconds: "60" } };
  if (type === "repeat") return { id: newID("s"), type, inputs: {}, steps: [] };
  const message = WRITES.has(type) && form ? answersMessage(t, form) : undefined;
  return { id: newID("s"), type, inputs: message ? { message } : {} };
}

export function StepDialog(props: {
  // The step changed, none for a new one; begin: the kind a new one starts as.
  step?: Step;
  begin?: string;
  // The form nearest before it, whose answers a message starts with.
  form?: Step;
  values: Value[];
  nameOf: (from: string) => string;
  problem?: string;
  onClose: () => void;
  // The step kept, with those after it a form made from another's fields brings.
  onSave: (step: Step, more?: Step[]) => void;
}) {
  const { t } = useKnown();
  const [first] = useState<Step | null>(() => props.step ?? (props.begin ? begun(t, props.begin, props.form) : null));
  const [step, setStep] = useState<Step | null>(first);
  const [place, setPlace] = useState("");
  const [find, setFind] = useState("");
  // Closing what was changed asks first.
  const [leaving, setLeaving] = useState(false);
  // A new form: built here, or from another step's fields (two tabs).
  const [importing, setImporting] = useState(false);
  const [imported, setImported] = useState("");
  const tabs = step?.type === "form" && !props.step && !imported;
  // Changed by what it says (altered, below): a step only opened, or written in and put back as it was,
  // closes without asking.
  const close = () => (altered || (first !== null && step?.type !== first.type) ? setLeaving(true) : props.onClose());
  const wanted = find.trim().toLowerCase();
  const kind = step && kindOf(step.type);
  const title = imported || (kind ? called(t, kind) : t("wfAddStep"));
  const all = [...CATEGORIES, ...appCategories()];
  const exploring = !place && !wanted;
  const shown = all.filter((category) => wanted || category.key === place)
    .map((category) => ({ ...category, kinds: category.kinds.filter((one) => !wanted || called(t, one).toLowerCase().includes(wanted)) }))
    .filter((category) => category.kinds.length > 0);
  const pick = (type: string) => setStep(begun(t, type, props.form));
  // Changed by what it says, not by a field that only began empty (a message box does); a new form's
  // button is open from the start.
  const said = (one: Step | null) => one && JSON.stringify(Object.fromEntries(Object.entries(one.inputs ?? {}).filter(([, value]) => filled(value))));
  const altered = step !== null && said(step) !== said(first ?? begun(t, step.type, props.form));
  const need = useRequired(step?.type ?? "", step ? missingIn(step) : [], Boolean(props.step), { changed: altered, open: step?.type === "form" && !props.step });
  const row = (one: { type: string; word: Word; label?: string; about?: Word; note?: string }, Icon: typeof I.Thread) => (
    <button key={one.type} type="button" onClick={() => pick(one.type)}>
      <StepMark type={one.type} Icon={Icon} />
      <span><strong>{called(t, one)}</strong>{(one.note || one.about) && <small>{one.note || t(one.about!)}</small>}</span>
      <I.Plus size={14} />
    </button>
  );
  return (
    <Values.Provider value={{ t, values: props.values, nameOf: props.nameOf }}>
      <Over onClose={close}>
        <div className={step ? "m-modal m-wf-step" : "m-modal m-wf-steps"} role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head">
            {step && !props.step && !props.begin && <button type="button" className="m-icon-button" aria-label={t("stepBack")} title={t("stepBack")} onClick={() => setStep(null)}><I.CaretLeft size={20} /></button>}
            <h2>{title}</h2>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={close}><I.Close size={18} /></button>
          </div>
          {tabs && (
            <div className="m-tabs" role="tablist">
              <button type="button" role="tab" aria-selected={!importing} onClick={() => setImporting(false)}>{t("wfOwnForm")}</button>
              <button type="button" role="tab" aria-selected={importing} onClick={() => setImporting(true)}>{t("wfFromStep")} <span className="m-badge-new">{t("newBadge")}</span></button>
            </div>
          )}
          {importing && step?.type === "form" && !props.step ? (
            <FormImport onCancel={close} onTitle={setImported} onMade={(steps) => props.onSave(steps[0]!, steps.slice(1))} />
          ) : step && kind ? (
            <>
              <div className="m-wf-step-body" onFocus={need.touch}>
                {(kind.note || (kind.about && step.type !== "form")) && <p className="m-dim">{kind.note || t(kind.about!)}</p>}
                {step.type === "repeat" && !props.values.some((one) => COLLECTIONS.has(one.type)) && (
                  <div className="m-wf-kinds m-wf-collections">
                    <p>{t("wfRepeatNeeds")}</p>
                    {GATHERS.map((type) => row({ ...kindOf(type)!, type }, stepIcon(type)))}
                  </div>
                )}
                {step.type === "branch" ? (
                  <BranchField step={step} onChange={setStep} />
                ) : (
                  <RequiredHere marks={need.marks}>
                    {kind.fields.map((field) => (
                      <StepField key={field.name} field={field} inputs={step.inputs ?? {}} onChange={(next) => setStep((now) => now && { ...now, inputs: clean({ ...now.inputs, ...next }) })} />
                    ))}
                  </RequiredHere>
                )}
              </div>
              <div className="m-modal-buttons">
                <button type="button" className="m-plain" onClick={close}>{t("cancel")}</button>
                <button type="button" className="m-green" aria-disabled={need.dim || undefined} onClick={() => need.press() && props.onSave(step)}>{t("save")}</button>
              </div>
            </>
          ) : (
            <div className="m-wf-catalog">
              <nav aria-label={t("wfCategories")}>
                <input autoFocus value={find} placeholder={t("wfFindStep")} aria-label={t("wfFindStep")} onChange={(event) => setFind(event.target.value)} />
                <button type="button" aria-current={!place} onClick={() => setPlace("")}><I.Search size={16} /> {t("wfExplore")}</button>
                {all.map((category) => {
                  const Icon = ICONS[category.key] ?? I.Workflow;
                  return <button key={category.key} type="button" aria-current={place === category.key} onClick={() => (setFind(""), setPlace(category.key))}><Icon size={16} /> {called(t, category)}</button>;
                })}
              </nav>
              <div className="m-wf-kinds">
                {exploring ? (
                  <section aria-label={t("wfExploreSteps")}>
                    <h2>{t("wfExploreSteps")}</h2>
                    <h3>{t("wfQuickSteps")}</h3>
                    {QUICK.map((type) => row({ ...kindOf(type)!, type }, stepIcon(type)))}
                  </section>
                ) : shown.map((category) => {
                  const Icon = ICONS[category.key] ?? I.Workflow;
                  return (
                    <section key={category.key} aria-label={called(t, category)}>
                      {place && !wanted ? <h2><span className="m-wf-mark"><Icon size={18} /></span>{called(t, category)}</h2> : <h3>{called(t, category)}</h3>}
                      {category.kinds.map((one) => row(one, Icon))}
                    </section>
                  );
                })}
                {!exploring && shown.length === 0 && <p className="m-empty">{t("wfNoSteps")}</p>}
              </div>
            </div>
          )}
        </div>
      </Over>
      {leaving && (
        <Confirm t={t} title={t("wfDiscardChanges")} help={t("wfDiscardHelp")} no={t("wfKeepEditing")} yes={t("wfCloseAndDiscard")} danger
          onClose={() => setLeaving(false)} onYes={props.onClose} />
      )}
    </Values.Provider>
  );
}

/** A step's mark: its app's picture — or an app's sign —, else its kind's. */
export function StepMark({ type, Icon }: { type: string; Icon: typeof I.Thread }) {
  const app = appKind(type), Sign = app ? I.Apps : Icon;
  return app?.image ? <img className="m-wf-mark m-wf-app-mark" src={app.image} alt="" aria-hidden="true" /> : <span className="m-wf-mark"><Sign size={18} /></span>;
}

// What is told of a step without what it says nothing of.
const clean = (inputs: Record<string, unknown>) => Object.fromEntries(Object.entries(inputs).filter(([, value]) => value !== undefined));

/** The words of the message a step sends, its values by their names; "" for one that sends none. */
export function messageSaid(step: Step, labels: Map<string, string>): string {
  if (!WRITES.has(step.type)) return "";
  const words = (node: unknown): string => {
    if (Array.isArray(node)) return node.map(words).join("");
    if (!node || typeof node !== "object") return "";
    const one = node as { type?: string; text?: string; name?: string; label?: string; elements?: unknown };
    if (one.type === "variable") return `{} ${labels.get(one.name ?? "") ?? one.label ?? ""}`;
    if (one.type === "text") return one.text ?? "";
    return words(one.elements) + (one.type === "rich_text_section" ? "\n" : "");
  };
  return words(step.inputs?.message).trim().replace(/\{\{([^}]+)\}\}/g, (_, name: string) => `{} ${labels.get(name) ?? ""}`);
}

/** What a step says of itself under its name in the builder: the words of
 * its first input that has any. */
export function stepSays(step: Step, named: (value: string) => string): string {
  // A spreadsheet by its name and the sheet the row goes to.
  if (step.type === "sheet_add_row") return [step.inputs?.name, step.inputs?.sheet].filter((one) => typeof one === "string" && one).join(" · ");
  for (const field of kindOf(step.type)?.fields ?? []) {
    const value = step.inputs?.[field.name];
    if (field.kind === "questions" && Array.isArray(value)) return listed((value as { label: string }[]).map((one) => one.label));
    if (Array.isArray(value) && value.every((one) => typeof one === "string") && value.length) return listed(value.map((one) => named(String(one))));
    if (typeof value === "string" && value && field.kind !== "choice" && field.kind !== "switch" && field.kind !== "wait") return named(value);
  }
  return "";
}
