// An app just installed, or updated, is compiled behind the install's answer
// (internal/platform/ready_apps.go), and what its screen asks first waits for
// that: moments, or long seconds on a small server. The screen can only say
// that it waits, so why is said at its foot (footSaid.ts), once it has waited a
// moment, until its first answer.
import { sayAtFoot, sayNoMore } from "./footSaid";
import { element } from "./parts";
import { wordsIn } from "./words";

/** How long the first answer is waited for before a word is said of it. */
const MOMENT_MS = 1_000;
/** How long after a screen opened what it asks first may still wait for that: later, it waits for the app's own work. */
const LATELY_MS = 60_000;

/** Runs what a screen asks, saying meanwhile that the app is being made ready where it is. */
export type Readied = <T>(asked: Promise<T>) => Promise<T>;

/** For the screen of an app that is being made ready, or isn't (`readying`). */
export function whileReadying(readying: boolean | undefined, language: () => string): Readied {
  if (!readying) return (asked) => asked;
  let timer = 0, over = false;
  const opened = performance.now();
  const line = element("p", undefined, "readying-said");
  line.setAttribute("role", "status");
  const answered = () => {
    over = true;
    window.clearTimeout(timer);
    sayNoMore(line);
  };
  return (asked) => {
    if (!timer && performance.now() - opened > LATELY_MS) return asked;
    if (!over && !timer) timer = window.setTimeout(() => {
      // A line is read out as it is written in its place, not as it comes with it.
      sayAtFoot(line);
      line.textContent = wordsIn(language(), "main").readying;
    }, MOMENT_MS);
    return asked.finally(answered);
  };
}
