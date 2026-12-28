/**
 * The screens that take the whole window from the page area (PageNoAccess.tsx's
 * WholeWindowScreen): what floats over a page, as a phone's search and new
 * page do (PhoneFoot.tsx), doesn't stand while one is up.
 */
const standing = new Set<object>();
const watching = new Set<() => void>();

function changed() {
  for (const tell of watching) tell();
}

/** Takes the whole window until the returned call. */
export function takeWholeWindow(): () => void {
  const owner = {};
  standing.add(owner);
  changed();
  return () => { if (standing.delete(owner)) changed(); };
}

export const wholeWindowTaken = () => standing.size > 0;

export function watchWholeWindow(tell: () => void): () => void {
  watching.add(tell);
  return () => { watching.delete(tell); };
}
