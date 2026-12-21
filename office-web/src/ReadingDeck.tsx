// A deck only read, laid out as the original's viewer lays it out: the
// filmstrip down the side, one slide at a time — the wheel and Page Down
// going to the next —, its speaker notes under it, and under the filmstrip
// the buttons for the grid of all the slides and for hiding the filmstrip.
// View › Show speaker notes and Show filmstrip turn the two on and off, as
// the person keeps them in the editors (viewKept.ts); Grid view, and its
// keys, shows every slide to pick one. Nothing of it changes the file: it is
// drawn by what draws the deck read (the light view's pptx-renderer), its
// notes read from the file (deckFile.ts).
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { AppsIcon, CaretLeftIcon, CaretRightIcon } from "@leafen/shared-web/icons";
import { slideNotes, slideWidthOf } from "./deckFile";
import { t, type MessageKey } from "./i18n";
import { keepView, keptView, viewFromAccount } from "./menus/viewKept";
import type { Line } from "./menus/types";
import { vendor } from "./read";
import { slideShown } from "./readingShow";
import { ReadingBuilder, type Drawer } from "./ReadingBuilder";
import "./reading-deck.css";

type Handle = { dispose: () => void };
type Viewer = Drawer & { slideCount: number; destroy: () => void };
type Renderer = { PptxViewer: { open: (data: Uint8Array, container: HTMLElement, options: object) => Promise<Viewer> }; RECOMMENDED_ZIP_LIMITS: unknown };

/** The deck read, as the light view draws it: its slides one under another. */
const shownDeck = () => document.querySelector<HTMLElement>(".office-stage > main.pptx:not([hidden])");
const slideAt = (index: number) => shownDeck()?.querySelector<HTMLElement>(`[data-slide-index="${index}"]`) ?? null;
/** Where the light view draws the deck, drawn yet or not. */
const deckPlace = () => document.querySelector<HTMLElement>(".office-stage > main.light");

/** Draws the deck's slides small, apart from the one read: once the file and what draws it have come; and how many slides the deck has. */
function useThumbnails(on: boolean, base: string | null, bytes: () => Uint8Array | null): [Viewer | null, number] {
  const [viewer, setViewer] = useState<Viewer | null>(null);
  // Counted as it opened: the theme builder puts its themes and layouts among the drawer's slides.
  const [count, setCount] = useState(0);
  useEffect(() => {
    const file = bytes();
    if (!on || !base || !file) return;
    let gone = false;
    let made: Viewer | null = null;
    // Out of sight: what draws them small lays a slide out at its own size first, in a box it places itself.
    const room = Object.assign(document.createElement("div"), { className: "deck-drawing-room" });
    const drawn = room.appendChild(document.createElement("div"));
    document.body.append(room);
    void (async () => {
      const { PptxViewer, RECOMMENDED_ZIP_LIMITS } = (await import(/* @vite-ignore */ vendor(base, "pptx-renderer-1.4.0/aiden0z-pptx-renderer.browser.es.js"))) as Renderer;
      made = await PptxViewer.open(file, drawn, { zipLimits: RECOMMENDED_ZIP_LIMITS, renderMode: "slide", lazySlides: true, lazyMedia: true, pdfjs: false });
      if (gone) made.destroy();
      else (setCount(made.slideCount), setViewer(made));
    })().catch(() => undefined);
    return () => {
      gone = true;
      made?.destroy();
      room.remove();
      setViewer(null);
    };
  }, [on, base, bytes]);
  return [viewer, count];
}

/** A slide drawn small in a box as wide as the box is, as it comes into view. */
function Thumbnail({ viewer, index, width }: { viewer: Viewer | null; index: number; width: number }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const at = box.current;
    if (!viewer || !at) return;
    let drawn: Handle | null = null;
    const seen = new IntersectionObserver(([entry]) => {
      if (!entry.isIntersecting || drawn) return;
      drawn = viewer.renderThumbnailToContainer(index, at, { width });
      seen.disconnect();
    }, { rootMargin: "200px" });
    seen.observe(at);
    return () => {
      seen.disconnect();
      drawn?.dispose();
    };
  }, [viewer, index, width]);
  const height = viewer ? (width * viewer.slideHeight) / Math.max(1, viewer.slideWidth) : (width * 9) / 16;
  return <div className="deck-thumb-face" ref={box} style={{ width, height }} />;
}

/**
 * Lays the light view's slides out one in view at a time, as large as the
 * room lets them be: each as tall as the view, the next a wheel's turn away.
 */
function useOneAtATime(on: boolean, deps: unknown[], sized: () => number | null): void {
  useLayoutEffect(() => {
    const deck = on ? deckPlace() : null;
    if (!deck) return;
    deck.classList.add("deck-read");
    const fit = () => {
      const strip = deck.firstElementChild as HTMLElement | null;
      const slide = deck.querySelector<HTMLElement>("[data-slide-index]");
      if (!strip || !slide || !slide.offsetHeight) return;
      const style = getComputedStyle(deck);
      const room = [deck.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight), deck.clientHeight - 32];
      const shape = slide.offsetWidth / slide.offsetHeight;
      // At Fit as large as the room lets it be; at a size picked, its own width at that size, the deck scrolled sideways to it.
      const width = Math.floor(sized() ?? Math.min(room[0], room[1] * shape));
      strip.style.width = `${width}px`;
      deck.style.setProperty("--deck-gap", `${Math.max(16, deck.clientHeight - width / shape)}px`);
    };
    const resized = new ResizeObserver(fit);
    resized.observe(deck);
    // The slides come as the light view draws them.
    const drawn = new MutationObserver(() => deck.querySelector("[data-slide-index]") && (fit(), drawn.disconnect()));
    drawn.observe(deck, { childList: true, subtree: true });
    fit();
    return () => {
      resized.disconnect();
      drawn.disconnect();
      deck.classList.remove("deck-read");
      deck.style.removeProperty("--deck-gap");
      (deck.firstElementChild as HTMLElement | null)?.style.removeProperty("width");
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [on, ...deps]);
}

export type ReadingDeck = {
  /** View's lines of it. */
  master: Line;
  grid: Line;
  notes: Line;
  strip: Line;
  /** View's zoom, as the original viewer's: Fit, the sizes, zooming in and out; and its toolbar's list. */
  zoom: Line[];
  zoomTools: Line[];
  /** What is drawn in the stage beside the deck read. */
  node: ReactNode;
};

/** The sizes the original's zoom offers, and the one Mod+0 goes to. */
const sizes = [50, 75, 90, 100, 125, 150, 200];

export function useReadingDeck({ on, base, bytes }: { on: boolean; base: string | null; bytes: () => Uint8Array | null }): ReadingDeck {
  const kept = keptView("pptx");
  const [strip, setStrip] = useState(kept.thumbnails ?? true);
  const [notesShown, setNotesShown] = useState(kept.notes ?? true);
  const [grid, setGrid] = useState(false);
  // Theme builder, open over the slides: while it is, the filmstrip, the notes and the grid wait (ReadingBuilder.tsx).
  const [master, setMaster] = useState(false);
  const [current, setCurrent] = useState(0);
  const [notes, setNotes] = useState<string[][]>([]);
  const [stage, setStage] = useState<HTMLElement | null>(null);
  const [viewer, drawn] = useThumbnails(on, base, bytes);
  const viewerAt = useRef(viewer);
  viewerAt.current = viewer;
  // What the lines read when the menu draws them.
  const state = useRef({ strip, notesShown, grid, master, zoom: "fit" as number | "fit" });
  useEffect(() => setStage(on ? document.querySelector<HTMLElement>(".office-stage") : null), [on]);
  // As the person keeps them with their account, from another computer too.
  useEffect(() => {
    if (!on) return;
    void viewFromAccount().then(() => {
      const kept = keptView("pptx");
      setStrip(kept.thumbnails ?? true);
      setNotesShown(kept.notes ?? true);
    });
  }, [on]);
  useEffect(() => {
    const file = bytes();
    if (on && file) void slideNotes(file).then(setNotes, () => setNotes([]));
  }, [on, bytes]);
  // Fit as the deck opens, as the original's; a size picked draws the slide at that share of its own width.
  const [zoom, setZoom] = useState<number | "fit">("fit");
  const [natural, setNatural] = useState(0);
  useEffect(() => {
    const file = bytes();
    if (on && file) void slideWidthOf(file).then(setNatural, () => setNatural(0));
  }, [on, bytes]);
  useOneAtATime(on && !grid && !master, [stage, strip, notesShown, zoom, natural], () => (zoom === "fit" || !natural ? null : (natural * zoom) / 100));
  // The toolbar says it (reading.tsx).
  useEffect(() => {
    if (on) window.dispatchEvent(new CustomEvent("leafen:reading-zoom", { detail: zoom }));
  }, [on, zoom]);
  // The slide in view is the one the filmstrip marks and whose notes show.
  useEffect(() => {
    const deck = on ? deckPlace() : null;
    if (!deck) return;
    let asked = 0;
    const moved = () => {
      window.cancelAnimationFrame(asked);
      asked = window.requestAnimationFrame(() => setCurrent(slideShown()));
    };
    deck.addEventListener("scroll", moved, { passive: true });
    return () => (deck.removeEventListener("scroll", moved), window.cancelAnimationFrame(asked));
  }, [on, stage, grid, master]);
  const at = useRef(current);
  at.current = current;
  // Only the deck scrolls to it: the stage around it, which hides what overflows it, stays.
  const go = useCallback((index: number) => {
    setCurrent(index);
    const [deck, slide] = [shownDeck(), slideAt(index)];
    if (deck && slide) deck.scrollTo({ top: slide.offsetTop - (deck.clientHeight - slide.offsetHeight) / 2 });
  }, []);
  // Leaving the grid shows the slide picked in it.
  const leaveGrid = useCallback((index: number) => {
    setGrid(false);
    window.requestAnimationFrame(() => window.requestAnimationFrame(() => go(index)));
  }, [go]);
  const toggleGrid = useCallback(() => (state.current.grid ? leaveGrid(at.current) : setGrid(true)), [leaveGrid]);
  const toggleStrip = useCallback(() => setStrip((was) => (keepView("pptx", "thumbnails", !was), !was)), []);
  // Leaving the theme builder shows the slide shown before it.
  const toggleMaster = useCallback(() => (state.current.master ? (setMaster(false), leaveGrid(at.current)) : (setGrid(false), setMaster(true))), [leaveGrid]);
  state.current = { strip, notesShown, grid, master, zoom };
  const building = () => state.current.master;
  // Zooming in or out goes to the next size, from the size the slide is drawn at.
  const step = useCallback((by: 1 | -1) => setZoom((was) => {
    const slide = shownDeck()?.querySelector<HTMLElement>("[data-slide-index]");
    const now = was === "fit" ? (natural && slide ? (slide.offsetWidth / natural) * 100 : 100) : was;
    return (by > 0 ? sizes.find((size) => size > now + 0.5) : [...sizes].reverse().find((size) => size < now - 0.5)) ?? was;
  }), [natural]);
  const lines = useMemo(() => ({
    master: { label: "slides.master", do: toggleMaster, off: () => !viewerAt.current } as Line,
    grid: { label: "slides.sorter", keys: "Mod+Alt+1", do: toggleGrid, off: building } as Line,
    notes: { label: "view.notes", on: () => state.current.notesShown, do: () => setNotesShown((was) => (keepView("pptx", "notes", !was), !was)), off: building } as Line,
    strip: { label: "slides.showFilmstrip", on: () => state.current.strip, do: toggleStrip, off: building } as Line,
    ...(() => {
      const fit: Line = { label: "view.fit", keys: "Mod+Alt+[", on: () => state.current.zoom === "fit", do: () => setZoom("fit") };
      const sized = sizes.map((percent): Line => ({ label: "menu.item" as MessageKey, text: `${percent}%`, keys: percent === 100 ? "Mod+0" : undefined,
        on: () => state.current.zoom === percent, do: () => setZoom(percent) }));
      return {
        zoom: [fit, ...sized, "line", { label: "view.zoomIn", keys: "Mod+=", do: () => step(1) }, { label: "view.zoomOut", keys: "Mod+-", do: () => step(-1) }] as Line[],
        zoomTools: [fit, "line", ...sized] as Line[],
      };
    })(),
  }), [toggleGrid, toggleStrip, toggleMaster, step]);
  const file = bytes();
  const count = drawn || notes.length;
  const said = (notes[current] ?? []).join("\n").trim();
  const node = on && stage ? createPortal(master && viewer && file ? (
    <ReadingBuilder drawer={viewer} bytes={file} count={count} thumbnail={(index) => <Thumbnail viewer={viewer} index={index} width={146} />} onClose={toggleMaster} />
  ) : (
    <>
      <aside className="deck-strip" aria-label={t("slides.filmstrip")} hidden={!strip || grid}>
        <ol>
          {Array.from({ length: count }, (_, index) => (
            <li key={index}>
              <span className="deck-number" aria-hidden>{index + 1}</span>
              <button type="button" className="deck-thumb" aria-current={index === current ? "true" : undefined} aria-label={t("link.slide", { n: index + 1 })}
                onClick={() => go(index)} onKeyDown={(event) => {
                  const to = { ArrowDown: index + 1, ArrowUp: index - 1, Home: 0, End: count - 1 }[event.key];
                  if (to === undefined || to < 0 || to >= count) return;
                  event.preventDefault();
                  go(to);
                  (event.currentTarget.closest("ol")?.children[to]?.querySelector("button") as HTMLButtonElement | null)?.focus();
                }}>
                <Thumbnail viewer={viewer} index={index} width={146} />
              </button>
            </li>
          ))}
        </ol>
      </aside>
      {grid && (
        <div className="deck-grid" role="listbox" aria-label={t("slides.sorter")}>
          {Array.from({ length: count }, (_, index) => (
            <button key={index} type="button" role="option" className="deck-thumb" aria-selected={index === current} aria-label={t("link.slide", { n: index + 1 })}
              onClick={() => setCurrent(index)} onDoubleClick={() => leaveGrid(index)} onKeyDown={(event) => event.key === "Enter" && (event.preventDefault(), leaveGrid(index))}>
              <Thumbnail viewer={viewer} index={index} width={240} />
              <span className="deck-number">{index + 1}</span>
            </button>
          ))}
        </div>
      )}
      <div className="deck-notes" role="region" aria-label={t("qa.speakerNotes")} hidden={!notesShown || grid}>
        <span className="deck-notes-handle" aria-hidden />
        <div className="deck-notes-words">{said}</div>
      </div>
      <div className="deck-foot">
        <button type="button" className="round" aria-pressed={grid} title={t("slides.sorter")} aria-label={t("slides.sorter")} onClick={toggleGrid}>
          <AppsIcon size={20} />
        </button>
        {!grid && (
          <button type="button" className="round" aria-pressed={strip} title={t(strip ? "slides.hideFilmstrip" : "slides.showFilmstrip")}
            aria-label={t(strip ? "slides.hideFilmstrip" : "slides.showFilmstrip")} onClick={toggleStrip}>
            {strip ? <CaretLeftIcon size={18} /> : <CaretRightIcon size={18} />}
          </button>
        )}
      </div>
    </>
  ), stage) : null;
  return { ...lines, node };
}
