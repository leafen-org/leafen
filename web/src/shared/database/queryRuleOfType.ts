import { foldNfcText } from "./natural-order.mjs";
import { isNoValueRelativeDateFilterOperator, isRelativeDateFilterOperator, isRelativeFilterDay } from "./queryRelativeDate.mjs";
import type { QueryFilter } from "./queryTypes";

/**
 * Whether a view's rule compares a property as its type does, with a value of
 * its type. A property may have become another type since the rule was
 * written, by which "is Done" says nothing: the view then reads as if the
 * rule weren't there, and has it again with the type. "Is empty" goes on by
 * any type, and a text's words by a link's. The server reads them the same
 * way (database_view_rule_of_type.go).
 */
type RuledProperty = { type: string; config?: unknown };

const TEXT = new Set(["equals", "does_not_equal", "contains", "does_not_contain", "starts_with", "ends_with"]);
const NUMBER = new Set(["equals", "does_not_equal", "greater_than", "greater_than_or_equal_to", "less_than", "less_than_or_equal_to"]);
const DAY = new Set(["equals", "before", "after", "on_or_before", "on_or_after", "is_between"]);
const IS = new Set(["equals", "does_not_equal"]), HOLDS = new Set(["contains", "does_not_contain"]);
/** An ID alone, told from a name. */
const NAMED_ID = /^([a-z0-9]{15}|[A-Za-z0-9_:.-]*[0-9_:-][A-Za-z0-9_:.-]*)$/u;
const DATED = /^\d{4}-\d{2}-\d{2}($|[T ])/u;

/** Whether words alone, where a rule lists what it names, are an option or a group, there or gone: a text's rule has its words so, whatever they say. */
function namesOption({ type, config }: RuledProperty, words: string): boolean {
  const held = config as { options?: unknown; goneOptions?: unknown; statusGroups?: unknown } | null | undefined;
  return [held?.options, held?.goneOptions, type === "status" ? held?.statusGroups : undefined]
    .some((listed, at) => Array.isArray(listed) && listed.some((one: { id?: unknown; name?: unknown } | null) => at === 1 ? one?.id === words
      : [one?.id, one?.name].some((name) => typeof name === "string" && foldNfcText(name) === foldNfcText(words))));
}

/** One waiting for its value (filterAwaitsValue). */
function awaitsValue(operator: string, value: unknown): boolean {
  if (isNoValueRelativeDateFilterOperator(operator)) return false;
  if (operator === "is_between") return !dayOf(value, "start") && !dayOf(value, "end");
  return value == null || (typeof value === "string" ? !value.trim() : Array.isArray(value) && !value.length);
}

function dayOf(range: unknown, end: "start" | "end"): string {
  const day = range && typeof range === "object" ? (range as Record<string, unknown>)[end] : undefined;
  return typeof day === "string" ? day.trim() : "";
}

/** A rule as its editor shows it: one that isn't its property's now waits for a value, never showing an ID no one can read. */
export function ruleAsShown<R extends { operator: string; value?: unknown }>(rule: R, property: RuledProperty): R {
  return ruleOfType(rule, property) ? rule : { ...rule, value: undefined };
}

export function ruleOfType({ operator, value }: Pick<QueryFilter, "operator" | "value">, property: RuledProperty): boolean {
  const valueless = operator === "is_empty" || operator === "is_not_empty";
  if (!valueless && awaitsValue(operator, value)) return true;
  const words = typeof value === "string" ? value : undefined, listed = words === undefined || namesOption(property, words);
  switch (property.type) {
    case "title":
    case "rich_text":
    case "url":
    case "email":
    case "phone":
      return valueless || (TEXT.has(operator) && words !== undefined);
    case "files":
    case "place":
      return valueless;
    case "number":
    case "unique_id":
      return valueless || (NUMBER.has(operator) && typeof value === "number");
    case "checkbox":
      return IS.has(operator) && (typeof value === "boolean" || words === "true" || words === "false");
    case "select":
    case "status":
      return valueless || ((IS.has(operator) || HOLDS.has(operator)) && listed);
    case "multi_select":
      return valueless || (HOLDS.has(operator) && listed);
    case "person":
    case "relation":
    case "created_by":
    case "last_edited_by":
      // Only a select "is" what it lists, but for whoever reads it.
      return valueless || (HOLDS.has(operator) && (words === undefined || NAMED_ID.test(words))) || (IS.has(operator) && typeof value === "object" && !Array.isArray(value));
    case "date":
    case "created_time":
    case "last_edited_time":
      return valueless || isRelativeDateFilterOperator(operator)
        || (DAY.has(operator) && (words === undefined ? typeof value === "object" && !Array.isArray(value) : isRelativeFilterDay(words) || DATED.test(words.trim())));
    default:
      return true;
  }
}
