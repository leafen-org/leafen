// A file shown the moment it comes, before its editor can open it: the light
// view draws it to read (read.ts) — tens of kilobytes where the editor's
// engine is tens of megabytes, which a browser fetches the first time it
// opens a file of that kind —, and the editor takes its place once it has
// opened the file in its engine, a presentation at the slide the person was
// looking at. Where the file is read and not edited, what was drawn first is
// what is read.
import { takeOpening } from "./openingBegun";
import { prepareEngine, readInLight, type Kind } from "./engine";
import { openFile, type Reached } from "./offline";
import { engineBase, hangulBase } from "./packages";
import { keptView } from "./menus/viewKept";
import { engineRuler, placeEdited, sideOf } from "./pagePlace";
import { readyLight } from "./read";
import { driveFacts, type DriveFacts } from "./wopi";
import "./first-look.css";

/**
 * Where the package is, what the drive keeps of the file and how to open it,
 * as the page began them as it started (begin.ts) — once: the editor's own
 * askings after it are its own —, else asked now.
 */
export async function begunOpening(fileId: string, hangul: boolean): Promise<[string | null, DriveFacts, () => Promise<Reached>]> {
  const taken = takeOpening(fileId);
  const [base, facts] = await Promise.all([taken?.base ?? (hangul ? hangulBase() : engineBase()), taken?.facts ?? driveFacts(fileId)]);
  return [base, facts, () => taken?.reached ?? openFile(fileId)];
}

export type FirstLook = {
  /** Draws the file to read: once, however many ask. */
  draw: () => Promise<void>;
  /** The editor shows the file now: what was drawn goes, where the person was in it kept. */
  away: () => void;
  /** Takes the editor where the person was in what was drawn: a deck's slide. */
  keepPlace: (control: { execute: (command: string, params?: object) => Promise<unknown> }) => void;
  /** The file is read after all: what was drawn shows again. */
  back: () => void;
};

/**
 * Has what draws a file of a kind to read come while the file itself comes,
 * and, where the person may edit it, the editor's engine come and compile
 * (engine.ts prepareEngine; `heard` hears its bytes come).
 */
export function readyToLook(base: string, kind: Kind | null, editor: boolean, heard: (come: number, there: number) => void): void {
  if (!kind) return;
  readyLight(base, kind);
  if (editor) prepareEngine(base, kind, heard);
}

/** Whether the file was drawn first, and for one who may edit it or one who only reads. */
export type Looked = "read" | "edit" | null;

/**
 * Whether keys are held, by one who may edit the file while it is drawn first and its editor still comes,
 * and whether what was drawn first shows: to read, and till the editor shows the file.
 */
export const shownFirst = (looked: Looked, phase: string, untouchable: boolean, opening: string | null) => ({
  holding: untouchable || (looked === "edit" && phase === "loading"),
  lightShown: phase === "reading" || (looked !== null && (phase === "loading" || (untouchable && opening === "covered"))),
});

export function firstLook(base: string, kind: string, bytes: () => Promise<Uint8Array>, name: string, language: string,
  root: () => HTMLElement | null, tabs: () => HTMLElement | null, editing: boolean): FirstLook {
  let drawn: Promise<void> | null = null;
  // A workbook's sheets are listed under it, which the light view shows itself.
  let tabsShown = false;
  let slide = 0;
  // Where a document's page to be edited stands, let go of once the editor shows it or it is read after all.
  let unplace: () => void = () => undefined;
  // The editor took its place before it was drawn whole: the light view shows itself as it draws, and is put away again.
  let gone = false;
  const putAway = () => {
    const at = root();
    const under = tabs();
    if (under) under.hidden = true;
    if (at) at.hidden = true;
  };
  return {
    draw: () => (drawn ??= (async () => {
      const at = root();
      const under = tabs();
      if (!at || !under) return;
      // Pages to be edited are drawn at the size the editor will show them at, not as wide as the window.
      if (editing) at.dataset.fit = "down";
      // A document's suggested changes shown, as the original's viewer and the editor's markup show them.
      await readInLight(base, kind, await bytes(), name, language, at, under, { changes: true });
      tabsShown = !under.hidden;
      if (editing && kind === "docx" && !gone) unplace = standAsEdited(at);
      if (gone) putAway();
    })()),
    away: () => {
      const at = root();
      gone = true;
      unplace();
      if (at && kind === "pptx") slide = slideIn(at);
      putAway();
    },
    keepPlace: (control) => {
      if (slide > 0) void control.execute("slide.go", { index: slide }).catch(() => undefined);
    },
    back: () => {
      gone = false;
      unplace();
      const at = root();
      const under = tabs();
      if (under && tabsShown) under.hidden = false;
      // Read after all, the pages are as wide as the window again, as the light view keeps them when it is resized.
      if (at?.dataset.fit) (delete at.dataset.fit, window.dispatchEvent(new Event("resize")));
    },
  };
}

/**
 * A document's page drawn for one who will edit it stands where its editor will draw it once the outline beside it has come
 * (pagePlace.ts placeEdited), not where it would move from as the editor comes: in the middle, or clear of the outline the
 * person keeps open or folded, past the ruler they keep. Placed again as the window changes.
 */
function standAsEdited(root: HTMLElement): () => void {
  const wrapper = () => root.querySelector<HTMLElement>(":scope > .docx-wrapper");
  const place = () => {
    const box = wrapper();
    const page = root.querySelector<HTMLElement>("section.docx");
    const stage = root.parentElement;
    if (!box || !page || !stage || root.hidden) return;
    box.style.removeProperty("inset-inline-start");
    const kept = keptView("docx");
    const left = placeEdited(stage.clientWidth, page.offsetWidth, kept.ruler === false ? 0 : engineRuler, sideOf(kept.outline ?? true));
    const now = page.getBoundingClientRect().left - stage.getBoundingClientRect().left;
    if (left > now) box.style.setProperty("inset-inline-start", `${left - now}px`);
  };
  place();
  const resized = new ResizeObserver(place);
  resized.observe(root);
  return () => {
    resized.disconnect();
    wrapper()?.style.removeProperty("inset-inline-start");
  };
}

/** The slide in view of a deck drawn to read, counted from 0: the first whose bottom is below the top third of the view. */
function slideIn(root: HTMLElement): number {
  const top = root.getBoundingClientRect().top + root.clientHeight / 3;
  const slides = [...root.querySelectorAll<HTMLElement>(SLIDES)];
  return Math.max(0, slides.findIndex((slide) => slide.getBoundingClientRect().bottom > top));
}

/** A slide as the light view draws a deck: each a box in the box pptx-renderer draws them in. */
const SLIDES = ":scope > div > div";
