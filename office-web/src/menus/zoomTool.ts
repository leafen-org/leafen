// A presentation's toolbar Zoom, as the original's: a tool that stays on —
// its button pressed, the pointer a magnifier over the slide — till it is
// pressed again, another tool is picked or Escape is pressed; each press on
// the slide zooms in, with Shift or Alt out.
import type { Do, Tool } from "./types";

let stop: (() => void) | null = null;

/** Whether the zoom tool is on. */
export const zooming = () => stop !== null;

/** The tool turned off, where it is on. */
export const stopZooming = () => stop?.();

const zoomTool: Do = (doing) => {
  if (stop) return stop();
  const stage = () => [...document.querySelectorAll<HTMLElement>(".office-stage canvas")];
  const press = (event: PointerEvent) => {
    if (!(event.target instanceof HTMLCanvasElement) || !event.target.closest(".office-stage") || event.button !== 0) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    void doing.run(event.shiftKey || event.altKey ? "view.zoomOut" : "view.zoomIn");
  };
  const key = (event: KeyboardEvent) => event.key === "Escape" && stop?.();
  const pointers = stage().map((canvas) => [canvas, canvas.style.cursor] as const);
  stop = () => {
    window.removeEventListener("pointerdown", press, true);
    window.removeEventListener("keydown", key, true);
    for (const [canvas, cursor] of pointers) canvas.style.cursor = cursor;
    stop = null;
    // The toolbar shows the tool off on its next drawing.
    void doing.run("document.inspect");
  };
  window.addEventListener("pointerdown", press, true);
  window.addEventListener("keydown", key, true);
  for (const [canvas] of pointers) canvas.style.cursor = "zoom-in";
  void doing.run("document.inspect");
};

export const zoomToolButton: Tool = { icon: "zoomIn", label: "view.zoomIn", do: zoomTool, on: zooming };
