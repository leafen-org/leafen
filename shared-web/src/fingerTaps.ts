// A service's screens under a finger, from their first file (main.tsx;
// scripts/check-web-app-boundaries.mjs sees that they do):
//
// - An iPhone's and an iPad's page keeps its size as a field is written in
//   (appleTouch.ts).
// - What a pointer's resting would show — a card's tools, a line's time — shows
//   where the last tap was, once it has pressed: the build gives a touch
//   screen those rules by this mark, data-tapped, in place of :hover, for
//   which iOS would take the tap itself
//   (shared-web/build/hoverOnHoverDevices.mjs).
import { holdAppleScale } from "./appleTouch";

const TAPPED = "data-tapped";
const touch = window.matchMedia("(hover: none)");
let tapped: Element[] = [];

/** Has the mark on what was tapped and all it is in, and nothing else. */
function mark(at: Element | null): void {
  const now: Element[] = [];
  for (let one = at; one && one !== document.body; one = one.parentElement) now.push(one);
  const on = new Set(now);
  for (const one of tapped) if (!on.has(one)) one.removeAttribute(TAPPED);
  for (const one of now) if (!one.hasAttribute(TAPPED)) one.setAttribute(TAPPED, "");
  tapped = now;
}

holdAppleScale();
// Heard first, whoever stops the press on its way, and marked after all it does.
window.addEventListener("click", (event) => {
  if (!touch.matches) return;
  const at = event.target instanceof Element ? event.target : null;
  setTimeout(() => mark(at?.isConnected ? at : null));
}, { capture: true, passive: true });
