// What a search asks of one label's fields: a field, how it is compared,
// and the value, a row each.
import { useLayoutEffect, useRef } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { operators, type FieldAsk, type Operator } from "./asks";
import { PeopleInput, pickOf } from "./LabelFields";
import { kindOf, type Field, type Label } from "./labelsApi";
import { OutlinedBox, PickBox } from "./Picks";

const searched = (label: Label) => label.fields.filter((field) => field.lifecycle.state !== "UNPUBLISHED_DRAFT" && !(field.displayHints.disabled && field.displayHints.hiddenInSearch));

/** inLine: a condition is one line with the way to another at the last one's end, as the advanced search has room for; else, as the Labels chip's panel, each is two and that way is under them. */
export function LabelConditions({ label, asks, onChange, inLine = false }: { label: Label; asks: FieldAsk[]; onChange: (asks: FieldAsk[]) => void; inLine?: boolean }) {
  const fields = searched(label);
  // With none asked yet, an empty one to begin with.
  const rows = asks.length ? asks : fields.length ? [{ field: "", operator: "unset" as Operator, values: [] }] : [];
  const put = (at: number, next: FieldAsk) => onChange(rows.map((row, index) => (index === at ? next : row)));
  const add = fields.length > rows.length ? () => onChange([...rows, { field: "", operator: "unset", values: [] }]) : undefined;
  // One let go or asked for, its button gone with it, the keyboard stays among them: on the last one's field.
  const box = useRef<HTMLDivElement>(null);
  const count = useRef(asks.length);
  useLayoutEffect(() => {
    if (asks.length !== count.current && !box.current?.contains(document.activeElement)) box.current?.querySelector<HTMLElement>(".label-condition:last-of-type > select")?.focus({ preventScroll: true });
    count.current = asks.length;
  }, [asks.length]);
  return (
    <div className="label-conditions" ref={box}>
      {rows.map((row, at) => {
        const field = fields.find((each) => each.id === row.field);
        return (
          <div key={at} className={`label-condition${field ? " asked" : ""}`} role="group" aria-label={field?.properties.displayName ?? t("labels.field")}>
            <select
              className="label-condition-field"
              aria-label={t("labels.field")}
              value={row.field}
              onChange={(event) => {
                const next = fields.find((each) => each.id === event.target.value);
                put(at, { field: event.target.value, operator: next ? operators[kindOf(next)][0] : "unset", values: [] });
              }}
            >
              <option value="">{inLine ? "" : t("labels.pickField")}</option>
              {fields.map((each) => (
                <option key={each.id} value={each.id}>
                  {each.properties.displayName}
                </option>
              ))}
            </select>
            {field && (
              <>
                <select aria-label={t("labels.compare")} value={row.operator} onChange={(event) => put(at, { ...row, operator: event.target.value as Operator, values: event.target.value === "unset" ? [] : row.values })}>
                  {operators[kindOf(field)].map((operator) => (
                    <option key={operator} value={operator}>
                      {t(`labels.by.${operator}` as MessageKey)}
                    </option>
                  ))}
                </select>
                {row.operator !== "unset" && <AskedValue key={row.field} field={field} values={row.values} onChange={(values) => put(at, { ...row, values })} />}
              </>
            )}
            {(asks.length > 0 || rows.length > 1) && (
              <button type="button" className="icon-button small" aria-label={t("labels.dropField")} onClick={() => onChange(rows.filter((_, index) => index !== at))}>
                <Icon name="close" size={inLine ? 24 : 18} />
              </button>
            )}
            {inLine && field && add && at === rows.length - 1 && (
              <button type="button" className="icon-button small" aria-label={t("labels.addField")} onClick={add}>
                <Icon name="plus" size={24} />
              </button>
            )}
          </div>
        );
      })}
      {!inLine && add && (
        <button type="button" className="text-button" onClick={add}>
          <Icon name="plus" size={18} /> {t("labels.addField")}
        </button>
      )}
    </div>
  );
}

function AskedValue({ field, values, onChange }: { field: Field; values: string[]; onChange: (values: string[]) => void }) {
  const kind = kindOf(field);
  const label = t(`labels.any.${kind}` as MessageKey);
  const one = (value: string) => onChange(value ? [value] : []);
  if (kind === "selection") {
    const choices = (field.selectionOptions?.choices ?? []).filter((choice) => !choice.displayHints.hiddenInSearch && choice.lifecycle.state !== "UNPUBLISHED_DRAFT");
    return (
      <PickBox
        plain
        label={label}
        options={choices.map(pickOf)}
        picked={values.flatMap((id) => choices.filter((choice) => choice.id === id).map(pickOf))}
        most={choices.length + 1}
        counted={false}
        onPick={(id) => onChange([...values, id])}
        onDrop={(id) => onChange(values.filter((value) => value !== id))}
        onClear={() => onChange([])}
      />
    );
  }
  if (kind === "user") return <PeopleInput plain counted label={label} most={1} values={values} onChange={onChange} />;
  return (
    <OutlinedBox plain label={label} filled={values.length > 0} icon={kind === "integer" ? "number" : undefined}>
      <input
        type={kind === "date" ? "date" : "text"}
        inputMode={kind === "integer" ? "numeric" : undefined}
        aria-label={label}
        value={values[0] ?? ""}
        onChange={(event) => one(kind === "integer" ? event.target.value.replace(/[^\d-]/g, "").slice(0, 16) : event.target.value)}
      />
    </OutlinedBox>
  );
}
