// Words joined after the words a draft already has, as the server joins them
// (internal/messenger/store/drafts.go, joinBlocks): on a line of their own —
// words after words in one section, one line break between, as a box keeps
// two lines — and what came after a box's own words in a joined draft, so a
// box takes the server's joining whole and never joins its words again.
import type { RichElement } from "./richtext";

// A value as JSON with every object's keys in one order, to tell the same
// rich text from another whatever order its keys came back in.
export function canonical(value: unknown): string {
  const sorted = (item: unknown): unknown =>
    Array.isArray(item)
      ? item.map(sorted)
      : item && typeof item === "object"
        ? Object.fromEntries(Object.entries(item as Record<string, unknown>).sort(([a], [b]) => (a < b ? -1 : 1)).map(([key, inner]) => [key, sorted(inner)]))
        : item;
  return JSON.stringify(sorted(value));
}

const lineBreak = { type: "text", text: "\n" } as const;

/** Words joined after the words there were, as the server joins them. */
export function joinWords(first: RichElement[], then: RichElement[]): RichElement[] {
  const before = first.at(-1);
  const after = then[0];
  if (before?.type !== "rich_text_section" || after?.type !== "rich_text_section") return [...first, ...then];
  return [...first.slice(0, -1), { type: "rich_text_section", elements: [...before.elements, lineBreak, ...after.elements] }, ...then.slice(1)];
}

/** What a joined draft (all) has after the words it was joined onto (had),
 * as joinWords joins them; null when it doesn't start with them. */
export function wordsAfter(all: RichElement[], had: RichElement[]): RichElement[] | null {
  if (had.length === 0 || all.length < had.length) return null;
  const same = (a: unknown, b: unknown) => canonical(a) === canonical(b);
  const last = had.length - 1;
  if (!had.slice(0, last).every((one, at) => same(one, all[at]))) return null;
  if (same(all[last], had[last])) return all.slice(had.length);
  const joined = all[last]!;
  const own = had[last]!;
  if (joined.type !== "rich_text_section" || own.type !== "rich_text_section") return null;
  const count = own.elements.length;
  const starts = own.elements.every((one, at) => same(one, joined.elements[at])) && same(joined.elements[count], lineBreak);
  if (!starts || joined.elements.length <= count + 1) return null;
  return [{ type: "rich_text_section", elements: joined.elements.slice(count + 1) }, ...all.slice(had.length)];
}
