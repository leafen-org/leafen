// The keyboard given to an editor that has its file, and what was pressed and typed till then (keptKeys.ts) done in it
// in its order: a place pressed is gone to, and what was typed after it written there as if pressed there, so that each
// engine does with it what it does with any — begins a cell, enters it, breaks a line. What was typed after a place that
// isn't to be found is let go: never written where the one before it was, or where the editor opens.
import type { EngineControl, Kind } from "./engine";
import type { Kept, Taken } from "./keptKeys";
import { windowOver } from "./keysBack";
import { writeInSheet } from "./sheetTakes";

/** How long an engine may take to have the keyboard. */
const takesMs = 2_000;
/** Till the next picture is drawn, or about as long where the page isn't seen. */
export const frame = () => new Promise<void>((done) => {
  const timer = window.setTimeout(done, 100);
  requestAnimationFrame(() => (window.clearTimeout(timer), done()));
});

const pressKey = (canvas: HTMLElement, key: string, shiftKey: boolean) => {
  for (const type of ["keydown", "keyup"]) canvas.dispatchEvent(new KeyboardEvent(type, { key, code: key, shiftKey, bubbles: true, cancelable: true }));
};

/** `show` goes to a place pressed and answers whether it is there. */
export async function editorTakes(control: EngineControl, canvas: HTMLCanvasElement, kind: Kind, kept: Kept[], show: (place: object | null) => Promise<boolean>): Promise<Taken> {
  /** The unseen field the engine is written in through, beside its canvas, once it has the keyboard and takes words. */
  const field = async (): Promise<HTMLInputElement | null> => {
    for (const end = performance.now() + takesMs; ; await frame()) {
      const on = document.activeElement;
      if (on instanceof HTMLInputElement && on.parentElement === canvas.parentElement) return on;
      // The canvas may not be seen yet, and takes no focus till it is.
      if (windowOver() || performance.now() > end) return null;
      if (on !== canvas) canvas.focus({ preventScroll: true });
    }
  };
  // A presentation writes only in an object's text: pressed elsewhere, the keys do nothing there.
  const writes = async () => kind !== "pptx"
    || Boolean(((await control.execute("document.inspect").catch(() => null)) as { selection?: { text?: unknown } } | null)?.selection?.text);
  let there = true;
  let dropped = false;
  for (let given = false; !given || kept.length; given = true) {
    for (let one = kept.shift(); one !== undefined; one = kept.shift()) {
      if (typeof one !== "string" && "place" in one) {
        there = await show(one.place);
        continue;
      }
      if (kind === "xlsx") {
        there = there && (await writeInSheet(control, one));
        dropped ||= !there;
        continue;
      }
      const into = there && (await writes()) ? await field() : null;
      if (!into) {
        dropped = true;
        continue;
      }
      // Keys are heard by the canvas, whichever of the two has the keyboard; words by the field.
      if (typeof one !== "string") pressKey(canvas, one.key, one.shiftKey);
      // A presentation's field keeps what was written through it, and what it is given anew is taken to be in place of that.
      else if (kind === "pptx") await control.execute("text.insert", { text: one });
      else {
        // Put after what it was given before: the word processor takes what has changed in it, not all that is there.
        into.value += one;
        into.dispatchEvent(new InputEvent("input", { data: one, inputType: "insertText", bubbles: true }));
      }
      // Each in a picture of its own, as a person's keys come.
      await frame();
    }
    if (there && !windowOver()) {
      if (await writes()) await field();
      else canvas.focus({ preventScroll: true });
    }
  }
  return { there, dropped };
}
