// How the preview shows each kind of file, and the tools each has above it.
import { OFFICE_DRAWN_MOST } from "@leafen/shared-web/officeReading";

import type { DriveFile } from "../api";
import { editorKind } from "../files/editors";
import { kindOf } from "../format";

export type Shown = "image" | "pdf" | "video" | "audio" | "text" | "markdown" | "table" | "archive" | "office" | "sheet" | "none";

/** How much of a text file the preview reads (the rest is the download's). */
export const TEXT_MOST = 2 << 20;

/** How a file is shown. */
export function shownAs(file: DriveFile): Shown {
  const editable = editorKind(file.mimeType);
  if (editable) {
    // An office or Hangul file too large to draw whole in the page is downloaded instead.
    if (Number(file.size ?? 0) > OFFICE_DRAWN_MOST) return "none";
    return editable === "spreadsheets" ? "sheet" : "office";
  }
  const type = file.mimeType.split(";")[0];
  if (type === "text/csv" || type === "text/tab-separated-values") return "table";
  if (type === "text/markdown" || type === "text/x-markdown") return "markdown";
  switch (kindOf(type)) {
    case "image":
      return "image";
    case "pdf":
      return "pdf";
    case "video":
      return "video";
    case "audio":
      return "audio";
    case "text":
      return "text";
    case "archive":
      return "archive";
  }
  return "none";
}

/** details: the film's row has its details (ⓘ) where the others have full screen, as the original's (the player has its own). */
export type Tools = { pages: boolean; print: boolean; zoom: "steps" | "image" | null; find: boolean; select: "area" | "text" | null; details?: boolean };

/** How a file its viewer may not take is shown: what the server draws of it, an office file's pages as a PDF's. */
export const seenAs = (shown: Shown): Shown => (shown === "office" || shown === "sheet" ? "pdf" : shown);

/** What can be done with one: nothing that takes its words away. Printing stands there and can't be pressed, as the original's. */
export function seenTools(shown: Shown): Tools {
  const tools = toolsOf(shown);
  return { ...tools, print: shown === "pdf", find: false, select: shown === "pdf" || shown === "image" ? "area" : null };
}

/** What can be done with a file as it is shown. */
export function toolsOf(shown: Shown): Tools {
  switch (shown) {
    case "pdf":
    case "office":
      return { pages: true, print: true, zoom: "steps", find: true, select: "text" };
    case "sheet":
      // As the original's, a sheet's cells are looked through (⌘F), each on its own.
      return { pages: false, print: true, zoom: "steps", find: true, select: null };
    case "text":
      // As the original's, plain text has no find of its own: ⌘F is the browser's.
      return { pages: false, print: true, zoom: "steps", find: false, select: "text" };
    case "markdown":
      return { pages: false, print: true, zoom: "steps", find: true, select: "text" };
    case "table":
      return { pages: false, print: true, zoom: "steps", find: true, select: null };
    case "image":
      return { pages: false, print: true, zoom: "image", find: false, select: "area" };
  }
  return { pages: false, print: false, zoom: null, find: false, select: null, details: shown === "video" };
}

/** A page's width at 100%, as the original draws one. */
export const PAGE_WIDTH = 800;
/**
 * The room a file's pages keep beside them in the preview, both sides together, as the original's viewer (the scroll bar's
 * place kept too): 24 each side of an Office file's, 8 before and 24 after a PDF's; the others' 16 each side.
 */
export const gutterOf = (shown: Shown) => (shown === "office" ? 48 : 32);
/** The size, in percent, at which a page is as wide as the room it has. */
export const fitOf = (width: number) => Math.max(25, (width / PAGE_WIDTH) * 100);
/** The window under which the original's viewer starts a page as wide as its room (measured: 777 fits, 780 doesn't). */
const FITTED_UNDER = 780;
/**
 * Whether a page starts as wide as the room. An Office file's and a PDF's, as the original's viewer, only in a window narrower
 * than that, whatever they take of it — in a wider one at 100%, the window scrolling sideways to the rest —; the others'
 * wherever the page is wider than the room; a sheet, which is no page, never. stage is as wide as the window with its
 * scroll bar, width what is left for the page.
 */
export const startsFitted = (shown: Shown, tools: Tools, stage: number, width: number) =>
  tools.zoom === "steps" && shown !== "sheet" && (shown === "office" || shown === "pdf" ? stage < FITTED_UNDER : width < PAGE_WIDTH);

/** The room a PDF's pages shown small take beside it. */
export const THUMBS_WIDTH = 188;
/**
 * Whether a PDF's small pages open beside it by themselves, as the original's viewer: where its pages at 100% still have
 * their room beside them, the window not scrolling sideways. width is the room left for a page, taken what else stands there.
 */
export const thumbsFit = (width: number, taken = 0) => width - taken - THUMBS_WIDTH >= PAGE_WIDTH;

export const ZOOM_STEPS = [50, 75, 100, 125, 150, 200];
const IMAGE_STEPS = [100, 125, 150, 200, 300, 400, 600, 800];

/** The zoom after (or before) one, among the steps its kind has. */
export function nextZoom(zoom: number, by: 1 | -1, image: boolean): number {
  const steps = image ? IMAGE_STEPS : ZOOM_STEPS;
  if (by > 0) return steps.find((step) => step > zoom) ?? steps[steps.length - 1];
  return [...steps].reverse().find((step) => step < zoom) ?? steps[0];
}
