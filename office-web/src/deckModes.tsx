// A presentation edited, put in Commenting or Viewing by View › Mode (menus/deckModeLines.ts), is read as its readers read it —
// the filmstrip, the slide, its notes (ReadingDeck.tsx) — with the modes' menus (menus/deckModes.ts), and goes back to Editing at
// the slide last read. The editor is not closed meanwhile: it stays open, hidden, with the file, its lock and its undo, and takes
// no key. What is unsaved is saved first, which the deck is then read from; where it can't be, the deck stays edited. The original
// says each mode as it is taken, at the window's foot.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";
import type { EngineControl } from "./engine";
import { t, type MessageKey } from "./i18n";
import { editorAside } from "./keysBack";
import type { DeckMode } from "./menus/deckModeLines";
import type { Page } from "./menus/types";
import { toastFor } from "./motion";
import { readInLight } from "./read";
import { slideShown } from "./readingShow";

const said: Record<DeckMode, MessageKey> = { editing: "mode.deckEditingNow", commenting: "mode.commentingNow", viewing: "mode.viewingNow" };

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

export function useDeckModes({ on, control, settle, bytes, base, name, language, reading, sheets, canvas, page }: {
  /** A presentation edited here. */
  on: boolean;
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
}): { mode: DeckMode; shown: boolean; page: Page; toast: ReactNode } {
  const [mode, setMode] = useState<DeckMode>("editing");
  // The deck is read in place of the editor: once what was unsaved is saved and the deck drawn.
  const [shown, setShown] = useState(false);
  const [told, setTold] = useState<{ key: MessageKey; at: number } | null>(null);
  const now = useRef<DeckMode>("editing");
  // Each change of mode; one begun before another is left.
  const turns = useRef(0);
  useEffect(() => {
    if (!told) return;
    const timer = window.setTimeout(() => setTold(null), toastFor);
    return () => window.clearTimeout(timer);
  }, [told]);
  const set = useCallback((to: DeckMode) => {
    const from = now.current;
    if (to === from || !control) return;
    const turn = ++turns.current;
    now.current = to;
    setMode(to);
    setTold({ key: said[to], at: turn });
    const editAgain = () => {
      if (turns.current !== turn) return;
      now.current = "editing";
      setMode("editing");
      setShown(false);
    };
    if (to === "editing") {
      const at = document.querySelector(".office-stage > main.pptx:not([hidden])") ? slideShown() : null;
      setShown(false);
      void (async () => {
        if (at !== null) await control.execute("slide.go", { index: at }).catch(() => undefined);
        window.requestAnimationFrame(() => canvas.current?.focus({ preventScroll: true }));
      })();
      return;
    }
    if (from !== "editing") return;
    // No key goes to the editor from now on: what has the keys lets go of them.
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    void (async () => {
      const inspected = (await control.execute("document.inspect").catch(() => null)) as { selection?: { slide?: number } } | null;
      const saved = await settle();
      const file = bytes(), at = reading.current, under = sheets.current;
      if (turns.current !== turn) return;
      if (!saved || !file || !base || !at || !under) return editAgain();
      at.replaceChildren();
      under.replaceChildren();
      await readInLight(base, "pptx", file, name, language, at, under);
      if (turns.current !== turn) return;
      setShown(true);
      window.requestAnimationFrame(() => showSlide(inspected?.selection?.slide ?? 0));
    })().catch(editAgain);
  }, [control, settle, bytes, base, name, language, reading, sheets, canvas]);
  // The editor takes no press or key while the deck is put in another mode (keysBack.ts).
  useEffect(() => editorAside(canvas.current, mode !== "editing"), [mode, canvas]);
  // Left (another file, the editor let go of): edited again.
  useEffect(() => {
    if (on) return;
    turns.current++;
    now.current = "editing";
    setMode("editing");
    setShown(false);
  }, [on]);
  const moded = useMemo((): Page => (on ? { ...page, deckMode: { now: () => now.current, set } } : page), [on, page, set]);
  const toast = useMemo(() => (told ? <div key={told.at} className="toast mode-toast" role="status">{t(told.key)}</div> : null), [told]);
  return { mode, shown: shown && mode !== "editing", page: moded, toast };
}
