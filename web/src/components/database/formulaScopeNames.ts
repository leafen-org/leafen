import type { DbProperty } from "@/lib/types";
import type { FormulaValueMark } from "./PropertyTypeIcon";
import type { FormulaShape, FormulaValueType } from "./formulaTypes";

/**
 * A name a formula may use where it runs beside its page's properties — an
 * automation's "실행한 모든 사람" (executionActor) and the rest — written bare
 * and listed before the properties.
 */
export type FormulaScopeName = {
  name: string; label: string; type: DbProperty["type"]; description: string;
  /** What the help shows written with it; the name alone when none. */
  examples?: readonly string[];
  /** A page whose properties follow its "." — prop("Name"). */
  page?: boolean;
  /** That page's database, whose properties its prop() reads: a database automation's or button's run page. */
  database?: string;
  /**
   * The page's own fields its "." reads where no database's properties are
   * at hand — a page button's "이 페이지" — each with the words its "@" menu
   * lists it by ("생성자:").
   */
  fields?: readonly { property: DbProperty; label: string }[];
  /**
   * What it holds, where its type doesn't say it: an automation variable's
   * value as its formula gives it — a number, a list of numbers, a value of
   * a type that can't be told.
   */
  shape?: FormulaShape;
  /** The mark its chips show where its type's isn't theirs: a list's "[ ]", "?" for one that can't be told. */
  chip?: FormulaValueMark;
  /** An automation's variable, which its chips show in blue, the run's and pages' names in grey. */
  variable?: boolean;
};

/**
 * A name's mark in a formula's list of names: its type's, but the page an
 * earlier step adds its step's round with its words beside, "❶ 페이지 추가됨".
 */
export function formulaScopeNameMark(name: FormulaScopeName) {
  return name.chip?.startsWith("step_") ? name.chip : name.type;
}

/**
 * The type a formula reads a name as: what it holds where that is known, a
 * time's a date, the run's people a person and its page a page ("block") of
 * its database, whose prop reads that database's property; the others as
 * text. The automation editor names their problems so.
 */
export function formulaScopeNameType(names: readonly FormulaScopeName[]) {
  return (name: string): FormulaValueType | FormulaShape => {
    const found = names.find((candidate) => candidate.name === name);
    if (found?.shape) return found.shape;
    if (!found) return "unknown";
    if (found.page) return { type: "block", ...(found.database ? { source: found.database } : {}) };
    return found.type === "person" ? "person" : found.type === "date" ? "date" : "text";
  };
}
