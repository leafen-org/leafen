// Printing what the office's reading module drew (office-web's read.ts), from the button or the keys of the screen it is
// read on: what the screen draws only as it comes near is drawn first, all of it.

/** What a place a file is read in carries to have all of it drawn. */
export type ReadToPrint = HTMLElement & { printRead?: () => Promise<void> };

/** Says that what is to print is being made ready (true), and that it is (false), as it is printed. */
export type Readying = (waits: boolean) => void;

/** The most a print waits for the screen: this many steps, of so many milliseconds each. */
const mostWaited = 10, step = 50;

/**
 * Waits till the screen is drawn without the word that it is made ready, which takes a moment to fade: nothing of the
 * screen is drawn while the print window is up, and the word stood behind that.
 */
async function wordGone(): Promise<void> {
  // What was told is drawn by a task of its own, and the frames after it have it.
  await new Promise((done) => setTimeout(() => requestAnimationFrame(() => requestAnimationFrame(done))));
  const ending = document.getAnimations().filter(({ effect }) => Number.isFinite(effect?.getComputedTiming().endTime));
  await Promise.allSettled(ending.map(({ finished }) => finished));
}

/**
 * Waits as long as a print does at most. In steps: an engine at work on the page may hold all of it longer than that, and
 * one wait would be over as it ends, the screen not drawn once since. A page out of sight isn't drawn at all.
 */
async function longEnough(): Promise<void> {
  for (let waited = 0; waited < mostWaited && !document.hidden; waited += 1) await new Promise((done) => setTimeout(done, step));
}

export async function printRead(root: HTMLElement | null, readying: Readying = () => undefined): Promise<void> {
  readying(true);
  try {
    await (root as ReadToPrint | null)?.printRead?.();
  } finally {
    readying(false);
  }
  await Promise.race([wordGone(), longEnough()]);
  window.print();
}
