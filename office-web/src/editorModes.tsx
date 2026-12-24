// A file edited, put in another mode by View › Mode, is read as its readers read it: a presentation in Commenting or Viewing —
// the filmstrip, the slide, its notes (ReadingDeck.tsx) —, a document in Viewing — its pages as they are, its outline beside them
// (ReadingDoc.tsx), what is only suggested left out, no comments —, with the modes' menus (menus/deckModes.ts, menus/docModes.ts).
// A document's own mode stands at the head, its toolbar gone (ModePill.tsx). Editing, or a document's Suggesting, goes back to the
// editor at the slide last read, or the place in the document. The editor is not closed meanwhile: it stays open, hidden, with the
// file, its lock and its undo, and takes no key. What is unsaved is saved first, which the file is then read from; where it can't
// be, the file stays edited. Each mode is said as it is taken, at the window's foot.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import { editorSeen, readingSeen, seeInEditor, seeInReading, type Seen } from "./docPlace";
import type { EngineControl, Kind } from "./engine";
import { t, type MessageKey } from "./i18n";
import { editorAside } from "./keysBack";
import { ModePill } from "./menus/ModePill";
import type { EditorMode, Page } from "./menus/types";
import { toastFor } from "./motion";
import { nextPicture } from "./pictured";
import { readInLight } from "./read";
import { slideShown } from "./readingShow";

const said: Record<EditorMode, MessageKey> = { editing: "mode.editingNow", suggesting: "mode.suggestingNow", commenting: "mode.commentingNow", viewing: "mode.viewingNow" };
/** The modes the editor itself is in; a document's Suggesting is its own, which its menu's line has it take (menus/word.ts). */
const written = (mode: EditorMode) => mode === "editing" || mode === "suggesting";
/** What is only suggested is left out of a document read so (reading-doc.css). */
const unsuggested = "changes-rejected";

/**
 * Shows a slide of the deck read, as its filmstrip does, once the light view has drawn it: again as the deck is laid out one
 * slide at a time around the filmstrip (ReadingDeck.tsx), for a moment or until the person moves in it.
 */
function showSlide(index: number) {
  const deck = document.querySelector<HTMLElement>(".office-stage > main.pptx:not([hidden])");
  if (!deck) return;
  const stops: (() => void)[] = [];
  const stop = () => stops.forEach((one) => one());
  const scroll = () => {
    const slide = deck.querySelector<HTMLElement>(`[data-slide-index="${index}"]`);
    if (slide) deck.scrollTo({ top: slide.offsetTop - (deck.clientHeight - slide.offsetHeight) / 2 });
  };
  const laid = new ResizeObserver(scroll), drawn = new MutationObserver(scroll);
  laid.observe(deck);
  drawn.observe(deck, { childList: true, subtree: true });
  const timer = window.setTimeout(stop, 1500);
  stops.push(() => laid.disconnect(), () => drawn.disconnect(), () => window.clearTimeout(timer));
  for (const kind of ["wheel", "pointerdown", "keydown"]) {
    deck.addEventListener(kind, stop, { once: true });
    stops.push(() => deck.removeEventListener(kind, stop));
  }
}

export function useEditorModes({ kind, control, settle, bytes, base, name, language, reading, sheets, canvas, page }: {
  /** The kind of the file edited here, where it has these modes; null for none. */
  kind: Kind | null;
  control: EngineControl | null;
  /** Saves what is unsaved; false where it couldn't be. */
  settle: () => Promise<boolean>;
  /** The file as it was last saved. */
  bytes: () => Uint8Array | null;
  base: string | null;
  name: string;
  language: string;
  reading: RefObject<HTMLElement | null>;
  sheets: RefObject<HTMLElement | null>;
  canvas: RefObject<HTMLCanvasElement | null>;
  /** The page's, which the menus' Mode lines are given the mode by. */
  page: Page;
}): { mode: EditorMode; shown: boolean; /** It is to be read, and not drawn yet. */ waits: boolean; page: Page; toast: ReactNode; pill: ReactNode } {
  const on = kind === "pptx" || kind === "docx";
  const [mode, setMode] = useState<EditorMode>("editing");
  // The file is read in place of the editor: once what was unsaved is saved and the file drawn.
  const [shown, setShown] = useState(false);
  const [told, setTold] = useState<{ key: MessageKey; at: number } | null>(null);
  const now = useRef<EditorMode>("editing");
  // Where a document was as it began to be read.
  const from = useRef<Seen | null>(null);
  // Each change of mode; one begun before another is left.
  const turns = useRef(0);
  useEffect(() => {
    if (!told) return;
    const timer = window.setTimeout(() => setTold(null), toastFor);
    return () => window.clearTimeout(timer);
  }, [told]);
  const set = useCallback((to: EditorMode) => {
    const was = now.current;
    if (!control || (to === was && !written(to))) return;
    const turn = ++turns.current;
    now.current = to;
    if (!written(to) || written(was)) setMode(to);
    setTold({ key: to === "editing" && kind === "pptx" ? "mode.deckEditingNow" : said[to], at: turn });
    const editAgain = () => {
      if (turns.current !== turn) return;
      now.current = "editing";
      setMode("editing");
      setShown(false);
    };
    if (written(to)) {
      if (written(was)) return;
      void (async () => {
        // The press is answered first, its list closed: the editor laid out again under its toolbar is work of its own.
        await nextPicture();
        if (turns.current !== turn) return;
        const shown = document.querySelector(".office-stage > main.light:not([hidden])");
        const [slide, seen] = [kind === "pptx" && shown ? slideShown() : null, kind === "docx" && shown ? readingSeen() : null];
        reading.current?.classList.remove(unsuggested);
        setMode(to);
        setShown(false);
        if (kind === "docx") await control.execute("review.trackChanges", { value: to === "suggesting" }).catch(() => undefined);
        if (slide !== null) await control.execute("slide.go", { index: slide }).catch(() => undefined);
        if (seen) await seeInEditor(control, seen, from.current);
        window.requestAnimationFrame(() => canvas.current?.focus({ preventScroll: true }));
      })();
      return;
    }
    if (!written(was)) return;
    // No key goes to the editor from now on: what has the keys lets go of them.
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    void (async () => {
      const inspected = kind === "pptx" ? ((await control.execute("document.inspect").catch(() => null)) as { selection?: { slide?: number } } | null) : null;
      from.current = kind === "docx" ? await editorSeen(control) : null;
      const saved = await settle();
      const file = bytes(), at = reading.current, under = sheets.current;
      if (turns.current !== turn) return;
      if (!saved || !file || !base || !at || !under || !kind) return editAgain();
      at.replaceChildren();
      under.replaceChildren();
      await readInLight(base, kind, file, name, language, at, under, { changes: kind === "docx" && "rejected" });
      if (turns.current !== turn) return;
      at.classList.toggle(unsuggested, kind === "docx");
      setShown(true);
      window.requestAnimationFrame(() => (kind === "pptx" ? showSlide(inspected?.selection?.slide ?? 0) : from.current && seeInReading(from.current)));
    })().catch(editAgain);
  }, [control, kind, settle, bytes, base, name, language, reading, sheets, canvas]);
  // The editor takes no press or key while the file is put in another mode (keysBack.ts).
  useEffect(() => editorAside(canvas.current, !written(mode)), [mode, canvas]);
  // Left (another file, the editor let go of): edited again.
  useEffect(() => {
    if (on) return;
    turns.current++;
    now.current = "editing";
    setMode("editing");
    setShown(false);
  }, [on]);
  const moded = useMemo((): Page => (on ? { ...page, mode: { now: () => now.current, set } } : page), [on, page, set]);
  const toast = useMemo(() => (told ? <div key={told.at} className="toast mode-toast" role="status">{t(told.key)}</div> : null), [told]);
  const read = shown && !written(mode);
  return { mode, shown: read, waits: on && !shown && !written(mode), page: moded, toast, pill: read && kind === "docx" ? <ModePill page={moded} /> : null };
}
