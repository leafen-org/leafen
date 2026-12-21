// Tools › Variables and Insert › Smart chips › Variable, as the original's
// side sheet: the document's variables, each with its value, how many times the
// document shows it, and, pointed at, its name changed, taken out and
// inserted, and New variable. A Word file keeps a variable as a document
// property of its own, and its chips as fields that show the property
// (variableChips.ts), which Word reads the same: a value changed here is
// changed in every one of them. The original's value is written in its chip;
// a field's words can't be written in in the engine, and are written here.
import { useCallback, useEffect, useRef, useState } from "react";
import { CloseIcon, EditIcon, PlusIcon, TextFieldIcon, TrashIcon } from "@leafen/shared-web/icons";
import { drawn, together } from "./engineCalls";
import { entered } from "./entered";
import { t } from "./i18n";
import type { Ask } from "./menus/types";
import { whyNot } from "./protectedSheet";
import { countChips, removeVariable, renameVariable, variableField, variableName } from "./variableChips";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Property = { name: string; value: string; kind?: string };

/** The next name the original offers for a new variable: "Variable 1", "Variable 2" … */
function nextName(taken: Property[]): string {
  for (let n = 1; ; n++) {
    const name = t("variables.named", { n });
    if (!taken.some((one) => one.name.toLowerCase() === name.toLowerCase())) return name;
  }
}

/** How long after the last key or press the chips are counted again. */
const settles = 600;
const usedTimes = (count: number) => t(count === 1 ? "variables.usedOnce" : "variables.used", { count });

export function VariablesPanel({ engine, one, ask, ran, tell, reading = false, onClose }: {
  engine: Engine;
  /** The engine for one thing done, however many commands it takes: one undo. None for one who only reads. */
  one?: () => Engine;
  /** One who only reads the document sees its variables and their values, as the original's viewer, and changes none. */
  reading?: boolean;
  ask: (window: Ask) => void;
  /** After the file has changed: the menus look where the person is again. */
  ran: () => void;
  /** Says at the page's foot what was done. */
  tell?: (words: string) => void;
  onClose: () => void;
}) {
  const [variables, setVariables] = useState<Property[] | null>(null);
  const [values, setValues] = useState<Record<string, string>>({});
  const [counts, setCounts] = useState<Map<string, number> | null>(null);
  // The variable whose value is being written.
  const [writing, setWriting] = useState<string | null>(null);
  // Each variable's value as it was last read or given: a field that says otherwise is being written in.
  const given = useRef<Record<string, string>>({});
  const writes = useRef(0);
  /** Why the engine wouldn't take what was asked, said at the page's foot. */
  const refused = (error: unknown) => tell?.(t(whyNot(error)));
  const read = useCallback(async () => {
    const { custom = [] } = ((await engine("file.properties", {}).catch(() => null)) ?? {}) as { custom?: Property[] };
    const text = custom.filter((one) => !one.kind || one.kind === "lpwstr");
    setVariables(text);
    const was = given.current;
    given.current = Object.fromEntries(text.map((one) => [one.name, one.value]));
    setValues((typed) => Object.fromEntries(text.map(({ name, value }) => [name, name in typed && name in was && typed[name] !== was[name] ? typed[name] : value])));
  }, [engine]);
  useEffect(() => void read(), [read]);
  const count = useCallback(() => void countChips({ execute: engine }).then(setCounts, () => undefined), [engine]);
  // Counted as the sheet opens, and a while after the person last wrote or pressed: a chip put in or deleted in the document.
  useEffect(() => {
    if (reading) return;
    let timer = 0;
    const soon = () => (window.clearTimeout(timer), (timer = window.setTimeout(count, settles)));
    count();
    window.addEventListener("keyup", soon, true);
    window.addEventListener("pointerup", soon, true);
    return () => (window.clearTimeout(timer), window.removeEventListener("keyup", soon, true), window.removeEventListener("pointerup", soon, true));
  }, [reading, count]);

  const write = async (custom: Record<string, string | null>) => {
    // Every chip of it shows the new value, in a header, a footer, a note or a text box too: the document's fields are worked
    // out again all at once, in the frame the value is changed in and with the caret where it is. The engine has no less:
    // one field's code written again works out every field of the text it is in. That holds a frame, so what was pressed is
    // drawn before it.
    const mine = ++writes.current;
    await drawn();
    await together({ execute: engine }, [["file.properties", { custom }], ["references.updateFields", { all: true }]]).catch(refused);
    ran();
    // Read once the last of those given one after another is in the file.
    if (writes.current === mine) await read();
  };
  const called = (name: string) => variables?.find((other) => other.name.toLowerCase() === name.toLowerCase());
  /** The name given, where no other variable has it: one that has keeps its value. */
  const free = (asked: string, but?: string): string | null => {
    const name = variableName(asked);
    const taken = called(name);
    if (!name || (taken && taken.name !== but)) return (name && tell?.(t("variables.taken", { name })), null);
    return name;
  };
  const create = () => ask({
    title: "variables.create",
    fields: [{ name: "name", label: "variables.name", value: nextName(variables ?? []), longest: 255 }],
    press: "variables.make",
    // Shown by its name till it is given a value.
    then: ({ name: asked }) => {
      const name = free(asked);
      if (name) return write({ [name]: name });
    },
  });
  /** Does one thing to a variable and its chips, what shows of it first, and reads what the document has then. */
  const change = async (shown: () => void, act: (at: Engine) => Promise<void>) => {
    shown();
    await drawn();
    await act(one?.() ?? engine).catch(refused);
    ran();
    await read();
    count();
  };
  const rename = (name: string) => ask({
    title: "variables.rename",
    fields: [{ name: "name", label: "variables.name", value: name, longest: 255 }],
    press: "variables.save",
    then: ({ name: asked }) => {
      const to = free(asked, name);
      if (!to || to === name) return;
      const value = given.current[name] === name ? to : given.current[name] ?? "";
      return change(() => {
        given.current = { ...given.current, [to]: value };
        setValues((typed) => ({ ...typed, [to]: value }));
        setVariables((all) => all?.map((each) => (each.name === name ? { ...each, name: to, value } : each)) ?? null);
        setCounts((all) => all && new Map([...all, [to.toLowerCase(), all.get(name.toLowerCase()) ?? 0]]));
      }, (at) => renameVariable({ execute: engine }, { execute: at }, name, to, value));
    },
  });
  const remove = (name: string) => ask({
    title: "variables.delete", titled: t("variables.deleteTitle", { name }), fields: [], cancel: true, press: "variables.delete",
    said: t("variables.deleteSaid", { count: counts?.get(name.toLowerCase()) ?? 0 }),
    then: () => change(() => setVariables((all) => all?.filter((each) => each.name !== name) ?? null), (at) => removeVariable({ execute: engine }, { execute: at }, name)),
  });
  const insert = async (name: string) => {
    setCounts((all) => all && new Map([...all, [name.toLowerCase(), (all.get(name.toLowerCase()) ?? 0) + 1]]));
    await engine("insert.field", { instr: variableField(name), result: values[name] ?? "" }).catch(refused);
    ran();
    count();
  };
  const commit = (name: string) => {
    const was = given.current[name], value = values[name] ?? "";
    if (was === undefined || value === was) return;
    given.current = { ...given.current, [name]: value };
    // As the original says it, at once: a first value is set, another takes its place.
    tell?.(t(was === name ? "variables.set" : "variables.updated", { name }));
    void write({ [name]: value });
  };
  return (
    <aside className="comments variables" aria-label={t("chips.variables")}>
      <div className="comments-head">
        <h2>{t("chips.variables")}</h2>
        <button className="round small" aria-label={t("comments.close")} title={t("comments.close")} onClick={onClose}><CloseIcon /></button>
      </div>
      {!reading && <button type="button" className="variables-new" onClick={create}><PlusIcon size={18} />{t("variables.new")}</button>}
      {variables?.length === 0 && (
        <div className="variables-none">
          <strong>{t("variables.none")}</strong>
          <p>{t("variables.noneHow")}</p>
        </div>
      )}
      {variables?.map(({ name }) => {
        const value = values[name] ?? "";
        // One given no value of its own shows its name in its chips.
        const none = !value || value === name;
        return (
          <div key={name} className="variable-card">
            <strong className="variable-name" title={name}>{name}</strong>
            {!reading && (
              <span className="variable-acts">
                <button type="button" className="round" aria-label={t("variables.deleteIt")} title={t("variables.deleteIt")} onClick={() => remove(name)}><TrashIcon size={20} /></button>
                <button type="button" className="round" aria-label={t("variables.renameIt")} title={t("variables.renameIt")} onClick={() => rename(name)}><EditIcon size={20} /></button>
              </span>
            )}
            {writing === name ? (
              <input autoFocus className="variable-value" aria-label={t("variables.value", { name })} placeholder={t("variables.valueHint")} value={none ? "" : value} maxLength={4000}
                onChange={(event) => setValues({ ...values, [name]: event.target.value })} onBlur={() => (setWriting(null), commit(name))}
                onKeyDown={(event) => {
                  if (entered(event)) event.currentTarget.blur();
                  if (event.key !== "Escape" || event.nativeEvent.isComposing) return;
                  event.stopPropagation();
                  setValues({ ...values, [name]: given.current[name] ?? "" });
                  setWriting(null);
                }} />
            ) : (
              <button type="button" className="variable-value" aria-label={t("variables.value", { name })} disabled={reading} onClick={() => setWriting(name)}>
                <TextFieldIcon size={16} /><span>{none ? t("variables.noValue") : value}</span>
              </button>
            )}
            {counts && <span className="variable-used">{usedTimes(counts.get(name.toLowerCase()) ?? 0)}</span>}
            {!reading && <button type="button" className="variable-insert" onClick={() => void insert(name)}>{t("variables.insert")}</button>}
          </div>
        );
      })}
    </aside>
  );
}
