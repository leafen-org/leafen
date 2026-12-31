import { mergeTitleValues, sameTitle } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import { wordsTogether } from "../../../shared-web/src/writtenTogether";

// Settings two people changed at once — a property's, a button's steps —
// put together as the server merges a property's write into what it holds
// (content_graph_property_merge.go): each setting by its key, and options,
// steps and what a step sets by their IDs. What both changed is the later
// writer's, but for words: a name, a description, a step's message keep both
// ones', by the one rule everything typed goes by (writtenTogether.ts).

/** A setting or option a side doesn't have. */
const absent = Symbol("absent");

/** Whether words both wrote stay, both ones'; without, the change's are taken, as a step of ⌘Z takes back what it did. */
type Joins = {
  words: boolean;
  /** Whether a property holds words, which a step may set it to; undefined for one not known here. */
  holdsWords?: HoldsWords;
  /** Whether the value being put together is words, as what it is set to holds them. */
  isWords?: boolean;
  /** Whether it is a button's steps, whose names are what their formulas and other steps call something by; `app`, what one gives an app. */
  steps?: true | "app";
};
export type HoldsWords = (propertyId: string) => boolean | undefined;

// Fields that hold what someone wrote, in a property's settings and in a step.
const SETTING_WORDS = new Set(["name", "description", "buttonLabel", "label"]);
const STEP_WORDS = new Set(["message", "subject", "confirmLabel", "cancelLabel", "title"]);
// Words with what they carry beside them, by the two names a step keeps them under.
const SPANNED = [["message", "messageSpans"], ["value", "spans"]] as const;
// Fields that hold spans alone, in a block a step puts in.
const SPANS = new Set(["rich", "caption"]);

const recordOf = (value: unknown) => value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;

/** A value's JSON with each object's keys in order, as the server compares them. */
export function sortedJson(value: unknown): string {
  return JSON.stringify(value, (_key, held: unknown) => recordOf(held)
    ? Object.fromEntries(Object.entries(held as Record<string, unknown>).sort(([left], [right]) => (left < right ? -1 : left > right ? 1 : 0)))
    : held);
}

const equal = (left: unknown, right: unknown) => left === absent || right === absent ? left === right : sortedJson(left) === sortedJson(right);
const under = (values: Record<string, unknown>, key: string) => values[key] === undefined ? absent : values[key];

export const spansOf = (value: unknown): TextSpan[] | null => value === undefined || value === null || value === absent ? []
  : Array.isArray(value) && value.every((span) => typeof span?.text === "string") ? value as TextSpan[] : null;
export const spansWords = (spans: readonly TextSpan[]) => spans.map(({ text }) => text).join("");

/**
 * Words with their spans two wrote over each other's, neither lost
 * (titleMerge.ts). A mention goes back as it was read, what its reader's
 * screen says of it too.
 */
export function spansTogether(base: TextSpan[], mine: TextSpan[], theirs: TextSpan[]): TextSpan[] {
  const valueOf = (spans: TextSpan[]) => ({ title: spansWords(spans), spans });
  const { title, spans } = mergeTitleValues(valueOf(base), valueOf(mine), valueOf(theirs), true);
  if (!spans) return title ? [{ text: title }] : [];
  const read = [...mine, ...theirs];
  return spans.map((span) => read.find((one) => one.text === span.text && sameTitle(valueOf([one]), valueOf([span]))) ?? span);
}

/** What a change (`from` to `to`) makes of settings as they stand now (`shown`). */
export function settingsTogether<Value>(from: unknown, to: Value, shown: unknown, joins: Joins = { words: true }): Value {
  return merged(from, to, shown, joins, "") as Value;
}

function merged(from: unknown, to: unknown, shown: unknown, joins: Joins, key: string): unknown {
  if (equal(from, to)) return shown;
  if (equal(shown, from) || equal(shown, to)) return to;
  if (joins.words) {
    const said = wordsUnder(from, to, shown, joins.steps === "app" ? null : (joins.steps ? STEP_WORDS : SETTING_WORDS).has(key), SPANS.has(key));
    if (said !== undefined) return said;
  }
  const [was, next, now] = [recordOf(from) ?? stepsNone(to, shown), recordOf(to), recordOf(shown)];
  if (was && next && now) {
    // One of another kind by now shares nothing with this one but its name.
    if (["type", "kind"].some((kind) => !equal(under(next, kind), under(now, kind)))) return to;
    const spanned = joins.words ? spannedWords(was, next, now, joins) : {};
    return Object.fromEntries([...new Set([...Object.keys(was), ...Object.keys(next), ...Object.keys(now)])].flatMap((field) => {
      const value = field in spanned ? spanned[field] : merged(under(was, field), under(next, field), under(now, field), forField(joins, next, field), field);
      return value === absent || value === undefined ? [] : [[field, value]];
    }));
  }
  return Array.isArray(from) && Array.isArray(to) && Array.isArray(shown) ? mergedItems(from, to, shown, joins) ?? to : to;
}

/** Words alone, or spans alone, under a field that holds them (null, one that isn't known to); undefined for anything else. */
function wordsUnder(from: unknown, to: unknown, shown: unknown, words: boolean | null, spans: boolean) {
  // One without it says nothing there: emptied, it takes away what stood there and none of what another wrote.
  const sides = [from, to, shown].map((side) => side === absent ? "" : side);
  if (words !== false && sides.every((side) => typeof side === "string") && (words || sides.some(spaced))) {
    return wordsTogether(...sides as [string, string, string]) || (to === absent || shown === absent ? absent : "");
  }
  if (!spans || to === absent || shown === absent) return undefined;
  const [base, mine, theirs] = [from, to, shown].map(spansOf);
  return base && mine && theirs ? spansTogether(base, mine, theirs) : undefined;
}

// What no one here knows the kind of is words with a space in it: an option's ID, a day or a web address has none.
const spaced = (text: unknown) => typeof text === "string" && /\s/u.test(text);

// A button's document neither had when both gave it a first step.
const stepsNone = (to: unknown, shown: unknown) => {
  const [next, now] = [recordOf(to), recordOf(shown)];
  return Array.isArray(next?.actions) && Array.isArray(now?.actions) ? { ...now, actions: [] } : null;
};

// A step's value is words where the property it sets holds them, and a new page's title always.
function forField(joins: Joins, { propertyId }: Record<string, unknown>, field: string): Joins {
  if (field === "actions") return { ...joins, steps: true };
  if (field === "appInput") return { ...joins, steps: "app" };
  if (field === "title") return { ...joins, isWords: true };
  return field === "value" ? { ...joins, isWords: typeof propertyId === "string" ? joins.holdsWords?.(propertyId) : undefined } : joins;
}

/** Words and their spans under two fields, both ones' kept where both wrote; nothing where they aren't words. */
function spannedWords(was: Record<string, unknown>, next: Record<string, unknown>, now: Record<string, unknown>, joins: Joins): Record<string, unknown> {
  const said: Record<string, unknown> = {};
  for (const [field, beside] of SPANNED) {
    if (field === "value" && next.kind !== "literal") continue;
    const sides = [was, next, now].map((side) => {
      const words = side[field] ?? "", spans = spansOf(side[beside]);
      return typeof words !== "string" || !spans ? null : spans.length ? spans : words ? [{ text: words }] : [];
    });
    if (sides.some((side) => side === null)) continue;
    const [base, mine, theirs] = sides as TextSpan[][];
    if ([mine, theirs].some((side) => equal(side, base)) || equal(mine, theirs)) continue;
    if (field === "value" && !(joins.isWords ?? sides.some((side) => spaced(spansWords(side!))))) continue;
    const both = spansTogether(base, mine, theirs);
    said[field] = spansWords(both);
    said[beside] = both.some((span) => Object.keys(span).length > 1) ? both : absent;
  }
  return said;
}

const itemKey = (item: unknown) => typeof item === "string" ? item : recordOf(item)?.id ?? recordOf(item)?.propertyId ?? recordOf(item)?.name;

function itemsByKey(list: readonly unknown[]) {
  const items = new Map(list.map((item) => [itemKey(item), item] as const));
  return items.size === list.length && [...items.keys()].every((key) => typeof key === "string" && key) ? items as Map<string, unknown> : null;
}

/** Options and steps by ID, in the change's order where it moved them, else in the order shown; null for a list of anything else. */
function mergedItems(from: readonly unknown[], to: readonly unknown[], shown: readonly unknown[], joins: Joins): unknown[] | null {
  const was = itemsByKey(from), next = itemsByKey(to), now = itemsByKey(shown);
  if (!was || !next || !now) return null;
  const common = (list: Map<string, unknown>, other: Map<string, unknown>) => [...list.keys()].filter((key) => other.has(key)).join("\n");
  const first = common(was, next) === common(next, was) ? now : next;
  return [...new Set([...first.keys(), ...next.keys(), ...now.keys()])].flatMap((key) => {
    if (was.has(key) && !(next.has(key) && now.has(key))) return [];
    if (next.has(key) && now.has(key)) return [merged(was.has(key) ? was.get(key) : absent, next.get(key), now.get(key), joins, "")];
    return [next.has(key) ? next.get(key) : now.get(key)];
  });
}

/**
 * Settings as the server keeps them (`kept`), with the space a word was typed
 * up to given it back (`typed`): it keeps a step's words without the spaces at
 * their ends, and a field written in takes none back from under its caret, or
 * the next word would go right against the last.
 */
export function spacesAsTyped<Value>(typed: unknown, kept: Value): Value {
  if (typeof kept === "string") return (typeof typed === "string" ? endAsTyped(typed, kept) : kept) as Value;
  if (Array.isArray(kept)) {
    if (!Array.isArray(typed)) return kept;
    const items = itemsByKey(typed);
    return kept.map((item, at) => spacesAsTyped(items ? items.get(itemKey(item) as string) : typed[at], item)) as Value;
  }
  const [given, held] = [recordOf(typed), recordOf(kept)];
  return given && held ? Object.fromEntries(Object.entries(held).map(([key, value]) => [key, spacesAsTyped(given[key], value)])) as Value : kept;
}

function endAsTyped(typed: string, kept: string) {
  const said = typed.trim();
  if (!said || said === typed || kept !== kept.trim()) return kept;
  if (kept === said) return typed;
  // Another's words before them: the last word typed ends both.
  return kept.endsWith(said.slice(said.search(/\S+$/u))) ? kept + typed.slice(typed.trimEnd().length) : kept;
}

/** Whether two settings say the same, but for the spaces at the ends of words, which the server keeps none of. */
export const saysTheSame = (left: unknown, right: unknown) => sortedJson(trimmed(left)) === sortedJson(trimmed(right));

const trimmed = (value: unknown): unknown => typeof value === "string" ? value.trim() : Array.isArray(value) ? value.map(trimmed)
  : recordOf(value) ? Object.fromEntries(Object.entries(value as object).map(([key, held]) => [key, trimmed(held)])) : value;
