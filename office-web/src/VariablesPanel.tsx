// Tools › Variables and Insert › Smart chips › Variable, as the original's
// side sheet: the document's variables, each with its value and Insert, and
// New variable. A Word file keeps a variable as a document property of its
// own, and its chips as fields that show the property (DOCPROPERTY), which
// Word reads the same: a value changed here is changed in every one of them.
import { useCallback, useEffect, useState } from "react";
import { CloseIcon, MoreVerticalIcon, PlusIcon } from "@leafen/shared-web/icons";
import { entered } from "./entered";
import { t } from "./i18n";
import type { Ask } from "./menus/types";

type Engine = (command: string, params?: object) => Promise<unknown>;
type Property = { name: string; value: string; kind?: string };

/** A field that shows a variable, as Word writes one. */
export const variableField = (name: string) => `DOCPROPERTY "${name.replace(/"/gu, "")}" \\* MERGEFORMAT`;

/** The next name the original offers for a new variable: "Variable 1", "Variable 2" … */
function nextName(taken: Property[]): string {
  for (let n = 1; ; n++) {
    const name = t("variables.named", { n });
    if (!taken.some((one) => one.name.toLowerCase() === name.toLowerCase())) return name;
  }
}

type Spot = { story: string; path: number[]; off: number };
/**
 * Works out again the fields that show these variables, each by its own code written again, going from field to
 * field till the first comes round again; the caret is put back where it was.
 */
async function refresh(engine: Engine, names: string[]): Promise<void> {
  // A field Word wrote may space or quote its code otherwise: its property's name is what tells.
  const named = new Set(names.map((name) => name.replace(/"/gu, "").toLowerCase()));
  const shows = (instr: string) => named.has(/^\s*DOCPROPERTY\s+(?:"([^"]*)"|(\S+))/iu.exec(instr)?.slice(1).find(Boolean)?.toLowerCase() ?? "");
  const at = ((await engine("document.selection", {}).catch(() => null)) ?? {}) as { anchor?: Spot; focus?: Spot };
  const seen = new Set<string>();
  for (let step = 0; step < 2000; step++) {
    if ((await engine("fields.next", {}).catch(() => null)) === null) break;
    const [field] = ((await engine("fields.selected", {}).catch(() => null)) ?? []) as { instr?: string; pos?: Spot }[];
    const where = JSON.stringify(field?.pos ?? null);
    if (!field || seen.has(where)) break;
    seen.add(where);
    if (field.instr && shows(field.instr)) await engine("fields.setCode", { code: field.instr }).catch(() => undefined);
  }
  if (at.anchor && at.focus) await engine("select.range", { anchor: at.anchor, focus: at.focus }).catch(() => undefined);
}

export function VariablesPanel({ engine, ask, ran, reading = false, onClose }: {
  engine: Engine;
  /** One who only reads the document sees its variables and their values, as the original's viewer, and changes none. */
  reading?: boolean;
  ask: (window: Ask) => void;
  /** After the file has changed: the menus look where the person is again. */
  ran: () => void;
  onClose: () => void;
}) {
  const [variables, setVariables] = useState<Property[] | null>(null);
  const [values, setValues] = useState<Record<string, string>>({});
  const [menu, setMenu] = useState<string | null>(null);
  const read = useCallback(async () => {
    const { custom = [] } = ((await engine("file.properties", {}).catch(() => null)) ?? {}) as { custom?: Property[] };
    const text = custom.filter((one) => !one.kind || one.kind === "lpwstr");
    setVariables(text);
    setValues(Object.fromEntries(text.map((one) => [one.name, one.value])));
  }, [engine]);
  useEffect(() => void read(), [read]);

  const write = async (custom: Record<string, string | null>) => {
    await engine("file.properties", { custom }).catch(() => undefined);
    // Every chip of it shows the new value; the document's other fields — a date, a page count — stay as they are.
    await refresh(engine, Object.keys(custom));
    ran();
    await read();
  };
  const create = () => ask({
    title: "variables.create",
    fields: [{ name: "name", label: "variables.name", value: nextName(variables ?? []), longest: 255 }],
    press: "variables.make",
    // Shown by its name till it is given a value.
    then: ({ name }) => write({ [name]: name }),
  });
  const insert = async (name: string) => {
    await engine("insert.field", { instr: variableField(name), result: values[name] ?? "" }).catch(() => undefined);
    ran();
  };
  const commit = (name: string) => {
    const now = variables?.find((one) => one.name === name);
    if (now && values[name] !== now.value) void write({ [name]: values[name] ?? "" });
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
      {variables?.map(({ name }) => (
        <div key={name} className="variable-card">
          <div className="variable-head">
            <strong>{name}</strong>
            {!reading && <button type="button" className="round small" aria-label={t("variables.more", { name })} title={t("variables.more", { name })} aria-haspopup="menu"
              aria-expanded={menu === name} onClick={() => setMenu(menu === name ? null : name)}><MoreVerticalIcon size={18} /></button>}
            {menu === name && (
              <div className="variable-menu" role="menu">
                <button type="button" role="menuitem" onClick={() => (setMenu(null), void write({ [name]: null }))}>{t("variables.delete")}</button>
              </div>
            )}
          </div>
          <input aria-label={t("variables.value", { name })} placeholder={t("variables.valueHint")} value={values[name] ?? ""} maxLength={4000} readOnly={reading}
            onChange={(event) => setValues({ ...values, [name]: event.target.value })} onBlur={() => commit(name)} onKeyDown={(event) => entered(event) && commit(name)} />
          {!reading && <button type="button" className="pill variable-insert" onClick={() => void insert(name)}>{t("variables.insert")}</button>}
        </div>
      ))}
    </aside>
  );
}
