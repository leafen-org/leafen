// Words joined after the words a draft already has, as the server joins them
// (internal/messenger/richtext/joined.go): on a line of their own —
// words after words in one section, one line break between, as a box keeps
// two lines —; and the one rule for a draft written in two places at once,
// whether it is heard as it happens (useBoxDraft.ts) or found as the drafts
// are read or saved (deviceDrafts.ts): both stay, the lines both began with
// once.
import type { RichElement, Section } from "./richtext";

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

type Inline = Section["elements"][number];
type Listed = Extract<RichElement, { type: "rich_text_list" }>;
// One line of a box: a line of words, an item of a list, or what stands as
// one piece (a quote, code, a heading, a divider); key tells it from others.
type Line = { key: string; words?: Inline[]; item?: { list: Listed; section: Section }; piece?: RichElement };
const BLANK = canonical([]);

// A section's words line by line, those of one style next to each other as one.
function broken(elements: Inline[]): Inline[][] {
  const lines: Inline[][] = [[]];
  for (const one of elements) {
    if (one.type !== "text") {
      lines.at(-1)!.push(one);
      continue;
    }
    one.text.split("\n").forEach((text, at) => {
      if (at > 0) lines.push([]);
      if (!text) return;
      const line = lines.at(-1)!, last = line.at(-1);
      if (last?.type === "text" && canonical(last.style ?? {}) === canonical(one.style ?? {})) line[line.length - 1] = { ...last, text: last.text + text };
      else line.push({ ...one, text });
    });
  }
  return lines;
}

function linesOf(elements: RichElement[]): Line[] {
  return elements.flatMap((one): Line[] => {
    if (one.type === "rich_text_section") return broken(one.elements).map((words) => ({ key: canonical(words), words }));
    if (one.type === "rich_text_list") return one.elements.map((section) => ({ key: canonical([one.style, one.indent, one.border ?? 0, broken(section.elements)]), item: { list: one, section } }));
    return [{ key: canonical(one), piece: one }];
  });
}

function fromLines(lines: Line[]): RichElement[] {
  const all: RichElement[] = [];
  for (const { words, item, piece } of lines) {
    const last = all.at(-1);
    if (piece) all.push(piece);
    else if (words && last?.type === "rich_text_section") last.elements.push(lineBreak, ...words);
    else if (words) all.push({ type: "rich_text_section", elements: [...words] });
    else if (item && last?.type === "rich_text_list" && last.style === item.list.style && last.indent === item.list.indent && last.border === item.list.border) last.elements.push(item.section);
    else if (item) all.push({ ...item.list, elements: [item.section] });
  }
  return all;
}

/** What a draft written elsewhere meanwhile (theirs) has beside the words
 * here (own): its lines that neither the words here have nor any draft did
 * that both went on from (had) — so what both began with, or what was sent
 * there from here, never stands twice —, and whether they go after the words
 * here: where they were only put after what was there, as the server joins
 * them. None where the words here have it all. */
export function beside(theirs: RichElement[], own: RichElement[], had: RichElement[][]): { words: RichElement[]; after: boolean } {
  const lines = linesOf(theirs);
  const kept = [own, ...had].map((one) => {
    const count = new Map<string, number>();
    for (const { key } of linesOf(one)) count.set(key, (count.get(key) ?? 0) + 1);
    return count;
  });
  // A line said once here and twice there is one more there; one is the same line in each of those it is in.
  const isNew = lines.map(({ key }) => {
    const known = kept.filter((count) => (count.get(key) ?? 0) > 0);
    known.forEach((count) => count.set(key, count.get(key)! - 1));
    return key !== BLANK && known.length === 0;
  });
  const first = isNew.indexOf(true), last = isNew.lastIndexOf(true);
  if (first < 0) return { words: [], after: false };
  // The blank lines among them are theirs too.
  const taken = lines.filter(({ key }, at) => isNew[at] || (key === BLANK && at > first && at < last && isNew[at - 1]));
  const after = lines.some(({ key }, at) => at < first && key !== BLANK) && lines.every(({ key }, at) => at < first || isNew[at] || key === BLANK);
  return { words: fromLines(taken), after };
}

/** The words here with those of a draft written elsewhere meanwhile: nothing written anywhere is lost or stands twice. */
export function both(theirs: RichElement[], own: RichElement[], had: RichElement[][]): RichElement[] {
  const more = beside(theirs, own, had);
  if (more.words.length === 0) return own;
  return more.after ? joinWords(own, more.words) : joinWords(more.words, own);
}
