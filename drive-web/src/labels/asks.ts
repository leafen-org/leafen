// What a search asks of labels: that a file carries one, and what its
// fields say. The address keeps it, a piece a label among the search's
// words (label:ID;FIELD.OPERATOR.VALUE|VALUE), which the search box leaves
// out and the advanced search shows; one picked with the Labels chip is
// labelchip:…, which the chip shows too. As the original's, the chip doesn't
// take up what the advanced search asked: it stays plain, its labels unpicked.
import { quoted } from "../api";
import type { FieldKind } from "./labelsApi";

/** How a field is compared, each kind with its own, so a search says what it asks by itself. */
export const operators = {
  integer: ["eq", "ne", "gt", "lt", "unset"],
  date: ["on", "off", "before", "until", "after", "since", "unset"],
  text: ["has", "starts", "lacks", "unset"],
  user: ["who", "notwho", "unset"],
  selection: ["in", "notin", "unset"],
} as const satisfies Record<FieldKind, readonly string[]>;
export type Operator = (typeof operators)[FieldKind][number];
export type FieldAsk = { field: string; operator: Operator; values: string[] };
/** chip: picked with the Labels chip, not the advanced search. */
export type LabelAsk = { label: string; fields: FieldAsk[]; chip?: boolean };

const known = new Set<string>(Object.values(operators).flat());
const shape = /^label(chip)?:([A-Za-z0-9]{8,})((?:;[A-Za-z0-9]+\.[a-z]+\.[^;"\s]*)*)$/;

/** A label asked for, read from a piece of the search's words; null for words. */
export function readAsk(piece: string): LabelAsk | null {
  const found = shape.exec(piece);
  if (!found) return null;
  const fields = found[3].split(";").filter(Boolean).flatMap((part): FieldAsk[] => {
    const [field, operator, ...rest] = part.split(".");
    if (!known.has(operator)) return [];
    try {
      return [{ field, operator: operator as Operator, values: rest.join(".").split("|").filter(Boolean).map(decodeURIComponent) }];
    } catch {
      return [];
    }
  });
  return { label: found[2], fields, ...(found[1] ? { chip: true } : {}) };
}

/** Whether a condition on a field asks anything: a field, and a value where one is compared. */
const asks = ({ field, operator, values }: FieldAsk) => Boolean(field) && (operator === "unset" || values.some((value) => value.trim()));

const writeField = ({ field, operator, values }: FieldAsk): string =>
  `${field}.${operator}.${values.map((value) => encodeURIComponent(value.trim())).filter(Boolean).join("|")}`;

export const writeAsk = ({ label, fields, chip }: LabelAsk): string => [(chip ? "labelchip:" : "label:") + label, ...fields.filter(asks).map(writeField)].join(";");

const compared: Partial<Record<Operator, string>> = { eq: "=", ne: "!=", gt: ">", lt: "<", on: "=", off: "!=", before: "<", until: "<=", after: ">", since: ">=" };

/** A label asked for as files.list's query terms. */
export function askTerms({ label, fields }: LabelAsk): string[] {
  const terms = [`${quoted(`labels/${label}`)} in labels`];
  for (const { field, operator, values } of fields.filter(asks)) {
    const key = `labels/${label}.${field}`;
    const [value] = values;
    switch (operator) {
      case "unset":
        terms.push(`${key} is null`);
        break;
      case "eq":
      case "ne":
      case "gt":
      case "lt":
        if (/^-?\d+$/.test(value)) terms.push(`${key} ${compared[operator]} ${value}`);
        break;
      case "has":
        terms.push(`${key} contains ${quoted(value)}`);
        break;
      case "starts":
        terms.push(`${key} starts with ${quoted(value)}`);
        break;
      case "lacks":
        terms.push(`not ${key} contains ${quoted(value)}`);
        break;
      case "who":
      case "in":
        // Any of those picked.
        terms.push(`(${values.map((each) => `${quoted(each)} in ${key}`).join(" or ")})`);
        break;
      case "notwho":
      case "notin":
        terms.push(...values.map((each) => `not ${quoted(each)} in ${key}`));
        break;
      default:
        terms.push(`${key} ${compared[operator]} ${quoted(value)}`);
    }
  }
  return terms;
}
