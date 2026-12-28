import type { DbProperty } from "@/lib/types";
import { CLOSED_DATABASE } from "@/lib/closedDatabase";
import { formulaPropertyTypes } from "./formulaPropertyTypes";
import { formulaSyntaxProblems } from "./formulaSyntaxProblems";
import { formulaTypeProblems } from "./formulaTypes";
import type { FormulaWarning } from "./formula";

// A formula its editor names a problem in, in red, has no value on any page,
// whatever its functions would make of what they are given: round() and
// length() with nothing in them, abs("a") and "a" * 2, a name nothing
// defines. Worked out all the same it said 0 on every page, which its sums,
// sorts and filters then read as an answer. The server's evaluator asks the
// same (database_formula_faults.go).
//
// One thing is left to each page: arithmetic on a text property of the
// formula's own database, as once a number property it reads is turned to
// text. prop("Amount") * 2 then has no value where the text holds anything
// and is 0 where it is empty (formulaValues.ts arithmeticNumber).

type Related = Record<string, DbProperty[]> | undefined;

// What each list of properties was asked about, kept as long as the list.
const kept = new WeakMap<object, WeakMap<object, Map<string, boolean>>>();
const NO_RELATED = {};

/** Whether a formula of a database has a problem its editor names, `warnings` those its names and calls make. */
export function formulaFaulty(expression: string, props: DbProperty[], propsByDb: Related, warnings: () => readonly FormulaWarning[]): boolean {
  let byRelated = kept.get(props);
  if (!byRelated) kept.set(props, byRelated = new WeakMap());
  let found = byRelated.get(propsByDb ?? NO_RELATED);
  if (!found) byRelated.set(propsByDb ?? NO_RELATED, found = new Map());
  const known = found.get(expression);
  if (known !== undefined) return known;
  const faulty = readFaulty(expression, props, propsByDb, warnings);
  found.set(expression, faulty);
  return faulty;
}

function readFaulty(expression: string, props: DbProperty[], propsByDb: Related, warnings: () => readonly FormulaWarning[]): boolean {
  // What failing on some page alone says ("syntax") its evaluation there says itself.
  if (formulaSyntaxProblems(expression).problems.length || warnings().some((warning) => warning.code !== "syntax")) return true;
  // A database closed to its reader has no properties to them: a formula reads a relation to it as empty, and is no
  // problem for it.
  const open = propsByDb && Object.fromEntries(Object.entries(propsByDb).filter(([, properties]) => properties !== CLOSED_DATABASE));
  return formulaTypeProblems(expression, formulaPropertyTypes(props, true, open), undefined, true).length > 0;
}
