// A document's outline in its editor, as the original's sidebar beside the
// page (OutlinePane.tsx, as a document read has it): the file's headings as
// the word processor resolves them — each paragraph's outline level, by its
// style or its own —, the document's Title among them as the original lists
// it, each going to its heading: the caret put at its start and the heading
// brought near the top of the view, as the original scrolls to it. The
// engine tells no paragraph's place on the screen, so the heading marked is
// the one the caret is under, where the original's is the one scrolled to.
// A heading taken out of the outline keeps its style and its words: the file
// says of its paragraph alone that it has no outline level (w:outlineLvl 9),
// which Word reads the same, and the right button's menu puts it back.
// Folded or not as the person keeps it, from file to file and as a document
// read keeps it (viewKept.ts). Where the window is narrow, the engine's canvas
// gives it room: the page moves right of it, open or folded to its round
// button, as the original's — the button then stands in a column of the
// engine's ground over the engine's ruler moved under it, as the open outline
// stands over it.
import { useCallback, useEffect, useLayoutEffect, useMemo, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";
import type { Kind } from "../engine";
import { aside, together } from "../engineCalls";
import { keysToDocument } from "../keysBack";
import { foldedWidth, OutlinePane, type OutlineHeading } from "../OutlinePane";
import { canvasClear, engineRuler, sideOf, startCanvas } from "../pagePlace";
import type { Control } from "./context/place";
import type { Here } from "./types";
import { keepView, keptView, viewFromAccount } from "./viewKept";

type Listed = OutlineHeading & { block: number };
type Block = { index: number; type: string; style?: string; text?: string; props?: { outlineLevel?: number } };
type Style = { id: string; name?: string };

/** How long after the last key or press the headings are read again. */
const settles = 600;
/** The outline level of a paragraph that is in no outline, as the file says it. */
export const NO_LEVEL = 9;
let readNow: (() => void) | null = null;
/** Has the outline shown read the document's headings again at once, after a command that changed them. */
export const outlineChanged = (): void => readNow?.();

/** The document's headings and its Title, read whole: each with the body block it is; and every paragraph's outline level, as they were read. */
type Read = { levels: number[]; headings: Listed[] };
async function headingsOf(control: Control): Promise<Read> {
  // The styles' list, not Manage Styles: that one opens the engine's own window as it answers.
  const [state, inspected, styles] = (await together(control, [["outline.state"], ["document.inspect"], ["styles.list"]])) as
    [{ levels?: number[] }, { blocks?: Block[] }, Style[] | { styles?: Style[] }];
  const levels = state?.levels ?? [];
  const blocks = new Map((inspected?.blocks ?? []).map((block) => [block.index, block]));
  // The Title by its name: a file written in another language's Word names its styles' ids in it.
  const titles = new Set((Array.isArray(styles) ? styles : styles?.styles ?? []).filter((style) => style.name?.toLowerCase() === "title").map((style) => style.id));
  const wanted = levels.flatMap((level, block) => (level <= 9 || (titles.has(blocks.get(block)?.style ?? "") && blocks.get(block)?.props?.outlineLevel !== NO_LEVEL) ? [block] : []));
  // The engine reads the first 2000 blocks whole: a heading past them is read on its own.
  const far = wanted.filter((block) => !blocks.has(block));
  const read = far.length ? (await together(control, far.map((block): [string, object] => ["document.paragraph", { path: [block] }]))) as { paragraph?: { text?: string } }[] : [];
  const words = new Map(far.map((block, n) => [block, read[n]?.paragraph?.text ?? ""]));
  return { levels, headings: wanted.map((block) => ({ block, level: levels[block] <= 9 ? levels[block] - 1 : 0, words: wordsOf(blocks.get(block)?.text ?? words.get(block)) })) };
}
const wordsOf = (text?: string) => (text ?? "").replace(/\s+/gu, " ").trim();
/** Those of the headings with words, which the sidebar lists. */
const listed = (read: Read): Listed[] => read.headings.filter(({ words }) => words);
const sameLevels = (one: number[], other: number[]) => one.length === other.length && one.every((level, n) => level === other[n]);

type Chosen = { focus?: { story?: unknown; path?: number[] } } | null;
/**
 * The headings again after what was typed, from what was read before: the paragraphs' levels read, and where they are
 * as before, only the words of the headings the caret is in and was in last are read again — what is typed changes
 * no other. Null where the paragraphs aren't as they were: the document is read whole.
 */
async function headingsTyped(control: Control, was: Read, last: number | null): Promise<{ read: Read; at: number | null } | null> {
  const [state, chosen] = (await together(control, [["outline.state"], ["document.selection"]])) as [{ levels?: number[] }, Chosen];
  if (!sameLevels(state?.levels ?? [], was.levels)) return null;
  const at = chosen?.focus?.story === "body" ? (chosen.focus.path?.[0] ?? null) : null;
  const again = [...new Set([at, last])].filter((block): block is number => block !== null && was.headings.some((heading) => heading.block === block));
  if (!again.length) return { read: was, at };
  const read = (await together(control, again.map((block): [string, object] => ["document.paragraph", { path: [block] }]))) as { paragraph?: { text?: string } }[];
  const words = new Map(again.map((block, n) => [block, wordsOf(read[n]?.paragraph?.text)]));
  return { read: { ...was, headings: was.headings.map((heading) => (words.has(heading.block) ? { ...heading, words: words.get(heading.block)! } : heading)) }, at };
}

export function useEditorOutline({ control, kind, here, again }: {
  control: Control | null;
  kind: Kind | null;
  here: Here;
  /** Reads where the person is again. */
  again: () => void;
}): { node: ReactNode; outline: { shown: boolean; toggle: () => void } | undefined } {
  const on = kind === "docx" && control !== null;
  const [shown, setShown] = useState(() => keptView("docx").outline ?? true);
  const [headings, setHeadings] = useState<Listed[]>([]);
  const [picked, setPicked] = useState<number | null>(null);
  const [stage, setStage] = useState<HTMLElement | null>(null);
  useEffect(() => setStage(on ? document.querySelector<HTMLElement>(".office-stage") : null), [on]);
  // As the person keeps it with their account, from another computer too.
  useEffect(() => {
    if (on) void viewFromAccount().then(() => setShown(keptView("docx").outline ?? true));
  }, [on]);
  const toggle = useCallback(() => setShown((was) => (keepView("docx", "outline", !was), !was)), []);
  // The headings, read as the file opens and again a while after each key or press, while the sidebar is shown: what is
  // typed in the document's words and a press in them change no paragraph but the one the caret is in, which is read
  // alone, while the paragraphs' levels are as they were; a key with a modifier, a press on a menu or a button, and a
  // paragraph made or joined have the document read whole.
  useEffect(() => {
    if (!on || !shown || !control) return;
    let timer = 0;
    let live = true;
    let known: Read | null = null;
    let last: number | null = null;
    let whole = true;
    const read = async () => {
      const wholly = whole || !known;
      whole = false;
      const typed = wholly ? null : await headingsTyped(control, known!, last);
      const now = typed?.read ?? (await headingsOf(control));
      if (!live) return;
      [known, last] = [now, typed ? typed.at : null];
      setHeadings(listed(now));
    };
    const readNowWhole = () => ((whole = true), void read().catch(() => undefined));
    const soon = (event: Event) => {
      const typing = event instanceof KeyboardEvent ? !event.metaKey && !event.ctrlKey && !event.altKey
        : event.target instanceof HTMLCanvasElement && Boolean(event.target.closest(".office-stage"));
      if (!typing) whole = true;
      window.clearTimeout(timer);
      timer = window.setTimeout(() => void read().catch(() => undefined), settles);
    };
    readNowWhole();
    readNow = readNowWhole;
    window.addEventListener("keyup", soon, true);
    window.addEventListener("pointerup", soon, true);
    return () => {
      live = false;
      readNow = null;
      window.clearTimeout(timer);
      window.removeEventListener("keyup", soon, true);
      window.removeEventListener("pointerup", soon, true);
    };
  }, [on, shown, control]);
  // The heading the caret is under, or the one just gone to till the caret is read there.
  const under = useMemo(() => {
    if (here.block === undefined) return -1;
    let found = -1;
    headings.forEach(({ block }, index) => block <= (here.block ?? -1) && (found = index));
    return found;
  }, [headings, here.block]);
  useEffect(() => setPicked(null), [here.block]);
  const go = useCallback((index: number) => {
    const heading = headings[index];
    if (!heading || !control) return;
    // Marked at once; the caret goes there with the heading brought near the top. The engine scrolls a caret into view as it
    // draws, by as little as it can, and has no command to scroll by: the end of the document first, drawn, then up to it.
    setPicked(index);
    void (async () => {
      await control.execute("caret.docEnd");
      await control.execute("caret.set", { pos: { story: "body", path: [heading.block], off: 0 } });
      keysToDocument();
      again();
    })().catch(() => undefined);
  }, [headings, control, again]);
  // Gone from the list at once; the document's headings are read before its paragraph is written to, as lines typed above it since move it.
  const remove = useCallback((index: number) => {
    const heading = headings[index];
    if (!heading || !control) return;
    setHeadings((all) => all.filter((one) => one !== heading));
    keysToDocument();
    void (async () => {
      const same = listed(await headingsOf(control)).filter(({ words, level }) => words === heading.words && level === heading.level);
      const [nearest] = same.sort((one, other) => Math.abs(one.block - heading.block) - Math.abs(other.block - heading.block));
      if (nearest) await aside(control, [[["caret.set", { pos: { story: "body", path: [nearest.block], off: 0 } }], ["para.outlineLevel", { level: NO_LEVEL }]]]);
    })().catch(() => undefined).finally(() => (outlineChanged(), again()));
  }, [headings, control, again]);
  // The engine's rulers' width where they are shown, beside which the sidebar stands.
  const side = here.view.ruler === false ? 0 : engineRuler;
  // The page clears the sidebar: the canvas starts as far right as the page needs to be at least `apart` from it.
  useLayoutEffect(() => {
    const canvas = on ? stage?.querySelector<HTMLCanvasElement>("canvas") : null;
    if (!canvas || !control) return;
    let live = true;
    const place = async () => {
      const ui = (await control.uiInspect().catch(() => null)) as { pages?: number[][] } | null;
      const page = ui?.pages?.[0];
      if (!live || !page) return;
      // Worked out from the stage's width, as the engine draws a canvas made narrower only a frame later; not while the
      // engine shows itself whole — its File screen, one of its windows (engineWhole.ts).
      const room = canvas.parentElement?.clientWidth ?? 0;
      startCanvas(canvas, canvas.classList.contains("crop") ? canvasClear(room, page[2], side, sideOf(shown)) : 0);
    };
    const soon = () => void place();
    const resized = new ResizeObserver(soon);
    resized.observe(stage!);
    const cut = new MutationObserver(soon);
    cut.observe(canvas, { attributeFilter: ["class"] });
    soon();
    return () => {
      live = false;
      resized.disconnect();
      cut.disconnect();
    };
  }, [on, shown, stage, control, here.view.zoom, side]);
  // Where it stands stays from one zoom or width to the next till it is worked out again, and goes with the editor.
  useLayoutEffect(() => {
    const canvas = on ? stage?.querySelector<HTMLCanvasElement>("canvas") : null;
    return canvas ? () => startCanvas(canvas, 0) : undefined;
  }, [on, stage, control]);
  const outline = useMemo(() => (on ? { shown, toggle } : undefined), [on, shown, toggle]);
  const style = { "--outline-x": `${side}px`, "--outline-y": `${side}px` } as CSSProperties;
  // A press on the folded button's column leaves the keys with the document, as one beside the page in the original does.
  const node = on && stage
    ? createPortal(<>
      {!shown && <div className="doc-outline-column" style={{ ...style, inlineSize: foldedWidth }} aria-hidden="true" onMouseDown={(event) => event.preventDefault()} />}
      <OutlinePane shown={shown} headings={headings} current={picked ?? under} onGo={go} onRemove={remove} onToggle={toggle} editor style={style} />
    </>, stage)
    : null;
  return { node, outline };
}
