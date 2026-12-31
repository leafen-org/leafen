/**
 * Follows a press that sizes something — a column, a pane, a picture's side —
 * over the whole window until it ends. Let go, it keeps what the drag came to
 * (`released`). Taken by the browser for itself (`pointercancel`: a finger's
 * press the page or a table scrolls under, sent after its first moves) it was
 * a scroll and never a drag: all is as before the press, and nothing is saved
 * (`givenUp`). Returns what stops following it.
 */
export function followPress({ moved, released, givenUp }: {
  moved(event: PointerEvent): void;
  released(event: PointerEvent): void;
  givenUp(): void;
}): () => void {
  const listening = new AbortController(), options = { signal: listening.signal };
  window.addEventListener("pointermove", moved, options);
  window.addEventListener("pointerup", (event) => { listening.abort(); released(event); }, options);
  window.addEventListener("pointercancel", () => { listening.abort(); givenUp(); }, options);
  return () => listening.abort();
}
