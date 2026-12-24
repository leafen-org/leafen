// A part of the details pane the pane was opened for is brought to the pane's top, or as near as the pane goes, and kept
// there while what stands around it is still being read and grows — until the person moves the pane themselves.

const theirs = ["wheel", "touchstart", "pointerdown", "keydown"] as const;

/** Brings a part of the pane into sight; what it answers lets go of it. */
export function broughtIntoSight(part: HTMLElement): () => void {
  const watch = new ResizeObserver(() => part.scrollIntoView({ block: "start" }));
  const letGo = () => {
    watch.disconnect();
    theirs.forEach((kind) => window.removeEventListener(kind, letGo, true));
  };
  // Each part around it is told of as it is first watched, too: that brings it there as the pane is first drawn.
  for (const beside of part.parentElement?.children ?? []) watch.observe(beside);
  theirs.forEach((kind) => window.addEventListener(kind, letGo, { capture: true, passive: true }));
  return letGo;
}
