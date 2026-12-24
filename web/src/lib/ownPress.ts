// When the person last pressed Leafen's own page — a pointer or a key —, not
// a frame in it: a press in an app's screen, or in a site embedded in a
// page, is told to that frame alone.

let at = Number.NEGATIVE_INFINITY;

if (typeof window !== "undefined") {
  const own = (event: Event) => {
    if (event.isTrusted) at = performance.now();
  };
  // Seen first, before anything in Leafen's page can stop it.
  window.addEventListener("pointerdown", own, true);
  window.addEventListener("keydown", own, true);
}

/** How long ago that was, in ms. */
export const sinceOwnPress = () => performance.now() - at;
