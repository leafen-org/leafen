// A label's fields to fill in, each by its kind: words, a whole number, a
// day, one or some of its options, one or some people.
import { useEffect, useState } from "react";
import type { Person } from "../api";
import { initials } from "../format";
import { language, t } from "../i18n";
import { findPeople, useNames } from "../people";
import { Badge } from "./chips";
import { fieldsShown, kindOf, mostOf, type Choice, type Field, type Label } from "./labelsApi";
import { OutlinedBox, PickBox, type Pick } from "./Picks";

/** What is filled in, by the field's ID. */
export type Filled = Record<string, string[]>;

/** The fields of a label; `note` tells under each what filling it in does. */
export function LabelFields({ label, filled, onChange, note, missing = false }: {
  label: Label; filled: Filled; onChange: (filled: Filled) => void; note?: (field: Field) => string | undefined;
  /** Whether what the label asks for and lacks is marked. */
  missing?: boolean;
}) {
  return (
    <div className="label-fields">
      {fieldsShown(label).map((field) => (
        <FieldInput
          key={field.id}
          field={field}
          values={filled[field.id] ?? []}
          onChange={(values) => onChange({ ...filled, [field.id]: values })}
          hint={note?.(field)}
          missing={missing && Boolean(field.properties.required) && !filled[field.id]?.length}
        />
      ))}
    </div>
  );
}

type InputProps = { field: Field; values: string[]; onChange: (values: string[]) => void; hint?: string; missing: boolean };

export const pickOf = (choice: Choice): Pick => ({
  id: choice.id,
  name: choice.properties.displayName,
  note: choice.properties.description,
  shown: choice.properties.badgeConfig ? <Badge name={choice.properties.displayName} color={choice.properties.badgeConfig.color} /> : undefined,
});

function FieldInput({ field, values, onChange, hint, missing }: InputProps) {
  const name = field.properties.displayName;
  const box = { label: name, required: field.properties.required, missing, hint };
  const clear = values.length ? () => onChange([]) : undefined;
  switch (kindOf(field)) {
    case "selection": {
      const choices = field.selectionOptions!.choices;
      const most = mostOf(field);
      return (
        <PickBox
          {...box}
          options={choices.filter((choice) => choice.displayHints.shownInApply && choice.lifecycle.state !== "UNPUBLISHED_DRAFT").map(pickOf)}
          picked={values.flatMap((id) => choices.filter((choice) => choice.id === id).map(pickOf))}
          most={most}
          none={most === 1}
          onPick={(id) => onChange(most > 1 ? [...values, id] : [id])}
          onDrop={(id) => onChange(values.filter((value) => value !== id))}
          onClear={() => onChange([])}
        />
      );
    }
    case "user":
      return <PeopleInput {...box} most={mostOf(field)} counted values={values} onChange={onChange} />;
    case "integer": {
      const shown = /^-?\d+$/.test(values[0] ?? "") ? BigInt(values[0]).toLocaleString(language()) : (values[0] ?? "");
      return (
        <OutlinedBox {...box} filled={values.length > 0} icon="number" onClear={clear}>
          <input aria-label={name} aria-required={box.required} inputMode="numeric" value={shown} onChange={(event) => onChange(numberOf(event.target.value))} />
        </OutlinedBox>
      );
    }
    case "date":
      return (
        <OutlinedBox {...box} filled={values.length > 0}>
          <input type="date" aria-label={name} aria-required={box.required} value={values[0] ?? ""} onChange={(event) => onChange(event.target.value ? [event.target.value] : [])} />
        </OutlinedBox>
      );
    default:
      return (
        <OutlinedBox {...box} filled={values.length > 0} icon="text" count={t("labels.characters", { count: values[0]?.length ?? 0, most: 100 })}>
          <input aria-label={name} aria-required={box.required} maxLength={100} value={values[0] ?? ""} onChange={(event) => onChange(event.target.value ? [event.target.value] : [])} />
        </OutlinedBox>
      );
  }
}

/** The whole number typed, its thousands' marks and anything else let go. */
function numberOf(typed: string): string[] {
  const digits = typed.replace(/[^\d-]/g, "").replace(/(?!^)-/g, "").slice(0, 16);
  return digits ? [digits] : [];
}

/** People by their accounts, whether or not the organization shows their addresses, from those it finds as they are typed. */
export function PeopleInput({ values, onChange, most, ...box }: {
  label: string; most: number; values: string[]; onChange: (values: string[]) => void;
  counted?: boolean; plain?: boolean; required?: boolean; missing?: boolean; hint?: string;
}) {
  const [text, setText] = useState("");
  const [found, setFound] = useState<Person[]>([]);
  const called = useNames(values);
  useEffect(() => {
    let live = true;
    if (!text.trim()) return setFound([]);
    const wait = window.setTimeout(() => void findPeople(text.trim()).then(({ people }) => live && setFound(people), () => undefined), 150);
    return () => {
      live = false;
      window.clearTimeout(wait);
    };
  }, [text]);
  return (
    <PickBox
      {...box}
      icon="person"
      options={found.filter((person) => !values.includes(person.permissionId)).map(offerOf)}
      picked={values.map((id) => ({ id, name: called(id) }))}
      most={most}
      text={text}
      setText={setText}
      chip={(pick) => (
        <>
          <span className="avatar tiny" aria-hidden>
            {initials(pick.name)}
          </span>
          {pick.name}
        </>
      )}
      onPick={(id) => onChange(most > 1 ? [...values, id] : [id])}
      onDrop={(id) => onChange(values.filter((value) => value !== id))}
      onClear={() => onChange([])}
    />
  );
}

/** Someone found, offered by name over their address where it shows. */
function offerOf({ permissionId, displayName, emailAddress }: Person): Pick {
  const name = displayName || emailAddress;
  return { id: permissionId, name, note: emailAddress || undefined, face: <span className="avatar" aria-hidden>{initials(name)}</span> };
}
