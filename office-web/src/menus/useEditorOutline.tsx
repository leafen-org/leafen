// A document's outline in its editor, as the original's sidebar beside the
// page (OutlinePane.tsx, as a document read has it): the file's headings as
// the word processor resolves them — each paragraph's outline level, by its
// style or its own —, the document's Title among them as the original lists
// it, each going to its heading: the caret put at its start and the heading
// brought near the top of the view, as the original scrolls to it. The
// engine tells no paragraph's place on the screen, so the heading marked is
// the one the caret is under, where the original's is the one scrolled to.
// Folded or not as the person keeps it, from file to file and as a document
// read keeps it (viewKept.ts). Where the window is narrow, the engine's canvas
// gives it room: the page moves right of it, open or folded to its round
// button, as the original's — the button then stands in a column of the
// engine's ground over the engine's ruler moved under it, as the open outline
// stands over it.
import { useCallback, useEffect, useLayoutEffect, useMemo, useState, type CSSProperties, type ReactNode } from "react";
import { createPortal } from "react-dom";
import type { Kind } from "../engine";
import { together } from "../engineCalls";
import { keysToDocument } from "../keysBack";
import { foldedWidth, OutlinePane, outlineWidth, type OutlineHeading } from "../OutlinePane";
import type { Control } from "./context/place";
import type { Here } from "./types";
import { keepView, keptView, viewFromAccount } from "./viewKept";

type Listed = OutlineHeading & { block: number };
type Block = { index: number; type: string; style?: string; text?: string };
type Style = { id: string; name?: string };

/** The width WordCraft draws its rulers at, down the left and over the page, beside which the outline stands. */
const ruler = 18;
/** The room WordCraft leaves past its ruler before a page too wide to be centred, which it scrolls sideways. */
const gap = 18;
/** The least room the original leaves between the outline, open or folded, and the page. */
const apart = 5;
/** How long after the last key or press the headings are read again. */
const settles = 600;

/** The document's headings and its Title, in their order, each with the body block it is. */
async function headingsOf(control: Control): Promise<Listed[]> {
  // The styles' list, not Manage Styles: that one opens the engine's own window as it answers.
  const [state, inspected, styles] = (await together(control, [["outline.state"], ["document.inspect"], ["styles.list"]])) as
    [{ levels?: number[] }, { blocks?: Block[] }, Style[] | { styles?: Style[] }];
  const levels = state?.levels ?? [];
  const blocks = new Map((inspected?.blocks ?? []).map((block) => [block.index, block]));
  // The Title by its name: a file written in another language's Word names its styles' ids in it.
  const titles = new Set((Array.isArray(styles) ? styles : styles?.styles ?? []).filter((style) => style.name?.toLowerCase() === "title").map((style) => style.id));
  const wanted = levels.flatMap((level, block) => (level <= 9 || titles.has(blocks.get(block)?.style ?? "") ? [block] : []));
  // The engine reads the first 2000 blocks whole: a heading past them is read on its own.
  const far = wanted.filter((block) => !blocks.has(block));
  const read = far.length ? (await together(control, far.map((block): [string, object] => ["document.paragraph", { path: [block] }]))) as { paragraph?: { text?: string } }[] : [];
  const words = new Map(far.map((block, n) => [block, read[n]?.paragraph?.text ?? ""]));
  return wanted.flatMap((block) => {
    const text = (blocks.get(block)?.text ?? words.get(block) ?? "").replace(/\s+/gu, " ").trim();
    const level = levels[block] <= 9 ? levels[block] - 1 : 0;
    return text ? [{ block, level, words: text }] : [];
  });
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
  // The headings, read as the file opens and again a while after each key or press, while the sidebar is shown.
  useEffect(() => {
    if (!on || !shown || !control) return;
    let timer = 0;
    let live = true;
    const read = () => void headingsOf(control).then((listed) => live && setHeadings(listed), () => undefined);
    const soon = () => (window.clearTimeout(timer), (timer = window.setTimeout(read, settles)));
    read();
    window.addEventListener("keyup", soon, true);
    window.addEventListener("pointerup", soon, true);
    return () => {
      live = false;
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
  // The engine's rulers' width where they are shown, beside which the sidebar stands.
  const side = here.view.ruler === false ? 0 : ruler;
  // The page clears the sidebar: the canvas starts as far right as the page needs to be at least `apart` from it.
  useLayoutEffect(() => {
    const canvas = on ? stage?.querySelector<HTMLCanvasElement>("canvas") : null;
    if (!canvas || !control) return;
    let live = true;
    let moved = 0;
    const place = async () => {
      const ui = (await control.uiInspect().catch(() => null)) as { pages?: number[][] } | null;
      const page = ui?.pages?.[0];
      if (!live || !page) return;
      const wide = page[2];
      // The engine centres the page between its ruler and the canvas's end, or puts it `gap` past its ruler where it is too
      // wide to be: moved `by`, the canvas moves a centred page half of that, the other all of it — as far as it must and no
      // further. Worked out from the stage's width, as the engine draws a canvas made narrower only a frame later.
      const room = canvas.parentElement?.clientWidth ?? 0;
      const whole = (side + room) / 2 - wide / 2;
      const clear = side + (shown ? outlineWidth : foldedWidth) + apart;
      let by = 0;
      // Not while the engine shows itself whole — its File screen, one of its windows (engineWhole.ts).
      if (whole < clear && canvas.classList.contains("crop")) by = Math.min(2 * (clear - whole), clear - side - gap);
      by = Math.max(0, Math.round(by));
      if (by === moved) return;
      moved = by;
      canvas.style.marginInlineStart = by ? `${by}px` : "";
      canvas.style.width = by ? `calc(100% - ${by}px)` : "";
      stage?.classList.toggle("outline-room", by > 0);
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
      canvas.style.marginInlineStart = "";
      canvas.style.width = "";
      stage?.classList.remove("outline-room");
    };
  }, [on, shown, stage, control, here.view.zoom, side]);
  const outline = useMemo(() => (on ? { shown, toggle } : undefined), [on, shown, toggle]);
  const style = { "--outline-x": `${side}px`, "--outline-y": `${side}px` } as CSSProperties;
  // A press on the folded button's column leaves the keys with the document, as one beside the page in the original does.
  const node = on && stage
    ? createPortal(<>
      {!shown && <div className="doc-outline-column" style={{ ...style, inlineSize: foldedWidth }} aria-hidden="true" onMouseDown={(event) => event.preventDefault()} />}
      <OutlinePane shown={shown} headings={headings} current={picked ?? under} onGo={go} onToggle={toggle} editor style={style} />
    </>, stage)
    : null;
  return { node, outline };
}
