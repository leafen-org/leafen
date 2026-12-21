// Alt in an engine's document, on Windows and Linux. Let go of with no key pressed since, it has the engines wait for
// the letters of a ribbon's key tips, as the desktop Word does: the next letters typed were taken for commands, not
// written, where Word for the web leaves Alt to the browser and goes to its ribbon by Alt with a period or the Windows
// key, and Google Docs by none. And they make a character of Alt held with a number, whichever numbers were pressed,
// where Alt+1 goes to the first tab in the app's window. So neither goes to the engine, but the character codes typed
// on the number pad, which are what it is for. Both pages that start an engine (craft-host.js startEngine) have it: the
// office's own and a page's file opened in this package (app.js).
import { takenByEngine } from "./late-keys.js";

const mac = /Mac|iP(?:hone|ad|od)/u.test(navigator.platform);
let watching = false;

/** Keeps them from any engine started in the page from now on. */
export function keepAltFromEngines() {
  if (mac || watching) return;
  watching = true;
  // The keys the engine was told are pressed: one it wasn't, as one the app's window took, isn't let go of either.
  const told = new Set();
  // A character code has begun, which ends as Alt is let go of.
  let coding = false;
  const key = (event) => {
    if (!takenByEngine(event.target)) return;
    if (event.type === "keyup") {
      const ends = event.key === "Alt" && coding;
      if (ends) coding = false;
      else if (!told.delete(event.code)) event.stopImmediatePropagation();
      return;
    }
    const numbered = event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey && /^\d$/u.test(event.key);
    const code = numbered && event.code.startsWith("Numpad");
    if (event.key === "Alt") coding = false;
    if (event.key === "Alt" || (numbered && !code)) return event.stopImmediatePropagation();
    coding ||= code;
    told.add(event.code);
  };
  addEventListener("keydown", key, true);
  addEventListener("keyup", key, true);
}
