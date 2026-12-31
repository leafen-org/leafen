import type { DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import type { Session } from "@/types";
import { rowValueOf, rowValueWords, sendRowValues } from "./rowValuesKept";
import { mergeTitleValues, sameTitle, type TitleValue } from "./titleMerge";
import { onTypedDraftsDiscarded, rowValueRecord, typedField, type TypedField } from "./typedDraftSender";

/*
 * A row's value typed into its field — a table's title, text, URL, email or
 * phone cell, a row's text value in its page — is one edit: it shows at
 * each key, is kept on this device at each key (typedDraftSender.ts), so a
 * browser killed or a phone's app ended mid-word loses nothing, and is saved
 * once, as the typing pauses for TYPING_PAUSE_MS or ends otherwise (Enter,
 * Escape, Tab, the field left, ⌘Z, the page hidden or going), as one change
 * of the row's values through its page's route (rowValuesKept.ts) under the
 * ID its record holds: one save, which a database's automations hear once
 * (typedWrites.ts). A title or a text goes over the value its typing began
 * on, merged with another the server holds by then (sendKeptRowValues), and
 * each key adds to it what that key changed alone (typedOver): a value saved
 * elsewhere that came to the field between two keys is no part of the typing.
 */

type Held = { rowId: string; propertyId: string; field: TypedField; hostPageId: string; value: DatabaseRowPageValue; base: DatabaseRowPageValue | null;
  /** Its field said what it was typed on, at each key: none of the typing is in what comes from elsewhere (mergeTitleValues). */
  said: boolean; answers: Array<(saved: boolean) => void>; go?: () => void;
  /** With letters an input method still makes in it, which wait for their end: kept on the device alone (keepMadeRowValue). */
  made?: TypedRowValue };
const held = new Map<string, Held>();
// What keeps the letters an input method makes in a value nothing else typed is held of, by its record.
const making = new Map<string, TypedField>();
// How often a value began to be held on each page: a read of the page begun before one doesn't hold it, sent and answered since or not.
const heldTimes = new Map<string, number>();
// Discarded with what the device kept typed, each held value is given up, its edit unwound.
onTypedDraftsDiscarded(() => {
  const given = [...held.values()];
  held.clear();
  making.clear();
  for (const entry of given) for (const answer of entry.answers.splice(0)) answer(false);
  letGo();
});

/**
 * Whether a value typed into a row's field is held still on the page, not
 * yet in the outbox: the page's reads wait for it, as for its other writes
 * on their way (nativeContentGraphWriteCoordinator.ts), so a read meanwhile
 * doesn't put the value it had back under the typing.
 */
export function typedRowValueHeldOn(pageId: string) {
  for (const entry of held.values()) if (entry.hostPageId === pageId) return true;
  return false;
}
/** How many values typed in rows' fields the page has held so far (heldTimes). */
export const typedRowValuesHeldOn = (pageId: string) => heldTimes.get(pageId) ?? 0;
const letGoListeners = new Set<() => void>();
/** Hears each held value go — sent, its change on its way as the outbox tells, or given up. */
export function onTypedRowValueLetGo(listener: () => void): () => void {
  letGoListeners.add(listener);
  return () => { letGoListeners.delete(listener); };
}
const letGo = () => { for (const listener of [...letGoListeners]) listener(); };

/**
 * Sends at once the values typed and held on the page, and in the rows
 * named: another change made of them goes after them, in the order made
 * (typedWrites.ts) — a write of the page's content, its rows to the trash,
 * moved or copied.
 */
export function sendTypedRowValuesNow(pageId: string | null | undefined, rowIds: readonly string[] = []) {
  for (const entry of [...held.values()]) if (entry.hostPageId === pageId || rowIds.includes(entry.rowId)) entry.go?.();
}

/** A row's values as read, with those typed here and held still on them: read, one had the value it holds back under the typing. */
export function withTypedRowValues(rowId: string, values: Record<string, DatabaseRowPageValue>): Record<string, DatabaseRowPageValue> {
  const typed = [...held.values()].filter((entry) => entry.rowId === rowId);
  return typed.length === 0 ? values : { ...values, ...Object.fromEntries(typed.map((entry) =>
    [entry.propertyId, typedOver(entry.base, entry.value, values[entry.propertyId] ?? { type: entry.value.type, value: null }, entry.said)])) };
}

/**
 * What was typed on `over`, a title's or a text's, put on `now`, the value as
 * it is held: what the typing changed goes on it, the rest of it staying. Any
 * other value, or one typed on `now` itself, is as typed. `said`: `over` is
 * what its field says it was typed on (Held).
 */
function typedOver(over: DatabaseRowPageValue | null, typed: DatabaseRowPageValue, now: DatabaseRowPageValue, said: boolean): DatabaseRowPageValue {
  const words = rowValueWords(typed), base = rowValueWords(over), held = rowValueWords(now);
  return words && base && held && !sameTitle(base, held) ? rowValueOf(typed.type, mergeTitleValues(base, words, held, said)) : typed;
}

/**
 * A row's value as typed now, the page its changes go with, and the value it
 * held before this key: as its place shows it (`before`), and as its field
 * says it was typed on (`typedOn`), where that knows — its place may hold
 * another by then, or be a render behind the keys.
 */
export type TypedRowValue = { rowId: string; propertyId: string; value: DatabaseRowPageValue; hostPageId: string; before?: unknown; typedOn?: TitleValue | null };

/**
 * Holds a row's value typed: kept on the device now, and `send` — given the
 * value typed and, a title's or a text's, the one the typing began on, and
 * whether its field said so (`said`) or its place showed it — run
 * once the typing pauses or ends, the latest value's alone; each value held answers
 * whether that save was taken, so a refused one unwinds the whole edit.
 * Typed back to the value it began on, nothing goes: it is held no more, and
 * what waited for it is answered as for one saved. `send` writes it through
 * sendRowValues, which takes the record's ID.
 */
export function holdTypedRowValue(typed: TypedRowValue, send: (value: DatabaseRowPageValue, base: DatabaseRowPageValue | null, said: boolean) => Promise<boolean>): Promise<boolean> {
  const { rowId, propertyId } = typed, key = rowValueRecord(rowId, propertyId), before = held.get(key);
  const entry: Held = before ?? { rowId, propertyId, field: making.get(key) ?? typedField(), hostPageId: typed.hostPageId, value: typed.value,
    base: wordsBase(typed.value.type, typed.typedOn ? rowValueOf(typed.value.type, typed.typedOn) : typed.before), said: true, answers: [] };
  const value = entry.value = before && typed.typedOn ? typedOver(rowValueOf(typed.value.type, typed.typedOn), typed.value, before.value, true) : typed.value;
  entry.said &&= Boolean(typed.typedOn);
  making.delete(key);
  delete entry.made;
  if (!before) heldTimes.set(typed.hostPageId, typedRowValuesHeldOn(typed.hostPageId) + 1);
  held.set(key, entry);
  return new Promise<boolean>((answer) => {
    entry.answers.push(answer);
    // Held no more, each value held is answered as `went` is, the latest first, and what waits for the page's typing goes on.
    const end = (went: () => Promise<boolean>) => {
      if (held.get(key) !== entry) return;
      held.delete(key);
      const answers = entry.answers.splice(0), saved = went();
      letGo();
      // Letters still being made since are typed on what went now.
      if (entry.made) keepMadeRowValue(entry.made);
      void saved.then((ok) => { for (const settle of answers.reverse()) settle(ok); });
    };
    entry.go = () => end(() => entry.field.send(() => send(entry.value, entry.base, entry.said).catch(() => false)));
    const goes = entry.field.key(keptValue(typed, value, entry.base), entry.go);
    if (!goes) end(() => Promise.resolve(true));
  });
}

// A row's value as this device keeps it, over the value it is typed on.
function keptValue({ rowId, propertyId, hostPageId }: TypedRowValue, value: DatabaseRowPageValue, base: DatabaseRowPageValue | null) {
  return { recordKey: rowValueRecord(rowId, propertyId), kind: "rowValue" as const, hostPageId, row: { rowId, propertyId, type: value.type },
    value: { title: typeof value.value === "string" ? value.value : "", ...(value.spans?.length ? { spans: value.spans.map((span) => ({ ...span })) } : {}) }, base };
}

/**
 * Keeps a row's value on this device as it stands with letters an input method still makes in it, at each of them: what
 * is sent waits for their end, or for the page to go (composedWordsGo.ts), and a browser killed or a phone's app ended
 * before either lost the word's last syllable. Over the value typed and held before them, which goes as it would without
 * them; the letters then stand on that. One said to be the value it is typed on has none: what was kept of them goes.
 */
export function keepMadeRowValue(typed: TypedRowValue) {
  const key = rowValueRecord(typed.rowId, typed.propertyId), entry = held.get(key), on = typed.typedOn ? rowValueOf(typed.value.type, typed.typedOn) : null;
  const none = on !== null && sameWritten(on, typed.value);
  if (entry) {
    entry.made = none ? undefined : typed;
    entry.field.made(keptValue(typed, none || !on ? entry.value : typedOver(on, typed.value, entry.value, true), entry.base));
    return;
  }
  const field = making.get(key) ?? typedField();
  if (none) { making.delete(key); field.sent(); return; }
  making.set(key, field);
  field.made(keptValue(typed, typed.value, wordsBase(typed.value.type, on ?? typed.before)));
}

// The value a title or a text was typed on, which its write goes over; none for any other value, which goes as typed.
function wordsBase(type: string, before: unknown): DatabaseRowPageValue | null {
  if (type !== "title" && type !== "rich_text") return null;
  const held = before && typeof before === "object" ? before as Partial<DatabaseRowPageValue> : {};
  return { type, value: typeof held.value === "string" ? held.value : "", ...(held.spans?.length ? { spans: held.spans.map((span) => ({ ...span })) } : {}) };
}

// The values a person types into their field: words, a link, an email address, a phone number.
const TYPED_VALUE_TYPES = new Set(["title", "rich_text", "url", "email", "phone"]);

/** A row's change that is one value typed into its field, which goes as typed values do (typedRowValueSent); null for any other. */
export function typedRowValueIn(row: { id: string; values: Record<string, { type: string; value: unknown; spans?: unknown }> }) {
  const entries = Object.entries(row.values), [propertyId, value] = entries[0] ?? [];
  return entries.length === 1 && value && TYPED_VALUE_TYPES.has(value.type)
    ? { rowId: row.id, propertyId, value: value as DatabaseRowPageValue } : null;
}

// The last refusal of each value typed, which every value held for that save is answered with.
const typedRefusals = new Map<string, unknown>();
// How many saves of each value typed are on their way, and what one was written as when it isn't what was typed (merged).
const going = new Map<string, number>(), writtenAs = new Map<string, DatabaseRowPageValue>();

/**
 * A table's cell typed in — a title, a text, a link, an address — held,
 * kept and sent as holdTypedRowValue says, through the row's page's route
 * with the page showing it (`pageId`), over the value it was typed on
 * (TypedRowValue); answers whether it was saved, and the refusal of one not saved
 * to `refused`, which the table says (its row deleted for good since, say) —
 * to each value held for that save, not only the latest. One written merged
 * with another (rowValuesKept.ts) is given to `merged` to show once nothing
 * typed in it since is held or on its way: that is written over it, and what
 * it is written as holds both; shown sooner, the words typed since went from
 * the field till then.
 */
export function typedRowValueSent(session: Session, typed: NonNullable<ReturnType<typeof typedRowValueIn>>, pageId: string,
  on: Pick<TypedRowValue, "before" | "typedOn">,
  merged: (value: DatabaseRowPageValue) => void, refused?: (error: unknown) => void): Promise<boolean> {
  const { rowId, propertyId } = typed, key = rowValueRecord(rowId, propertyId);
  return holdTypedRowValue({ rowId, propertyId, value: typed.value, hostPageId: pageId, ...on }, (value, base, said) => {
    going.set(key, (going.get(key) ?? 0) + 1);
    return sendRowValues(session, rowId, { values: { [propertyId]: value }, ...(base ? { expected: { [propertyId]: base }, overShown: !said } : {}) }, pageId).then((answer) => {
      typedRefusals.delete(key);
      const written = answer?.merged?.[propertyId] ?? value;
      if (sameWritten(written, typed.value)) writtenAs.delete(key);
      else writtenAs.set(key, written);
      return true;
    }, (error: unknown) => {
      typedRefusals.set(key, error);
      throw error;
    }).finally(() => {
      const left = (going.get(key) ?? 1) - 1;
      if (left) going.set(key, left);
      else going.delete(key);
    });
  }).then((saved) => {
    if (!saved && typedRefusals.has(key)) refused?.(typedRefusals.get(key));
    if (held.has(key) || going.has(key)) return saved;
    const written = writtenAs.get(key);
    writtenAs.delete(key);
    if (saved && written) merged(written);
    return saved;
  });
}

// Whether a value was written as it was typed: its words and their marks.
function sameWritten(written: DatabaseRowPageValue, typed: DatabaseRowPageValue) {
  const words = rowValueWords(written), own = rowValueWords(typed);
  return written === typed || Boolean(words && own && sameTitle(words, own));
}
