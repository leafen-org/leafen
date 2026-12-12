import { yieldToPress } from "./afterPress";

const SLICE_MS = 5;
// Items sorted at once in a run, and items moved between looks at the clock.
const RUN = 1_024;
const STEPS_BETWEEN_LOOKS = 512;

/**
 * `items` in the order `compare` gives, the same as a stable sort puts them
 * (Array.prototype.sort): runs of a few hundred sorted at once, then merged
 * two by two, the earlier first where they tie — in slices of about
 * `sliceMs` that give the main thread back between them, so a list of
 * 100,000 pages is put in order without holding the tab. Null when `signal`
 * aborted first.
 */
export async function sortedInSlices<T>(items: readonly T[], compare: (left: T, right: T) => number,
  { signal, sliceMs = SLICE_MS }: { signal?: AbortSignal; sliceMs?: number } = {}): Promise<T[] | null> {
  let sliceStart = performance.now();
  // Whether to go on: the main thread given back first once the slice is spent.
  const goOn = async () => {
    if (performance.now() - sliceStart >= sliceMs) {
      await yieldToPress();
      sliceStart = performance.now();
    }
    return !signal?.aborted;
  };
  if (signal?.aborted) return null;
  let from = items.slice();
  for (let start = 0; start < from.length; start += RUN) {
    const run = from.slice(start, start + RUN).sort(compare);
    for (let at = 0; at < run.length; at += 1) from[start + at] = run[at];
    if (!await goOn()) return null;
  }
  let into = new Array<T>(from.length);
  for (let width = RUN; width < from.length; width *= 2) {
    for (let start = 0; start < from.length; start += width * 2) {
      const middle = Math.min(start + width, from.length), end = Math.min(start + width * 2, from.length);
      let left = start, right = middle, at = start, steps = 0;
      while (at < end) {
        // The left run's item first where they tie, as a stable sort keeps them.
        into[at++] = right >= end || (left < middle && compare(from[left], from[right]) <= 0) ? from[left++] : from[right++];
        if ((steps += 1) >= STEPS_BETWEEN_LOOKS) {
          steps = 0;
          if (!await goOn()) return null;
        }
      }
    }
    [from, into] = [into, from];
  }
  return from;
}
