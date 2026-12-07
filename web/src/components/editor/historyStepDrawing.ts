/**
 * A history step's text changes are drawn with its blocks' change, after it,
 * not before. A step takes its texts back first and its blocks after (the
 * Undo owner's order: the server takes a removed block's text with it), and
 * the page drew each as it came: an Undo of 3,000 pasted lines drew every
 * line emptied — each line's view asking where it stands, counting the lines
 * before it — and only then drew them gone (⌘Z 1.7 s to its first paint at
 * CPU ×2). Held meanwhile (the binding's deferProjection), the texts are
 * drawn where the step lands (the controller's sync): its blocks first, the
 * lines that stay then taking their words.
 */
export function historyStepDrawing(binding: () => { flushDeferred(): void } | null) {
  let held = false;
  return {
    /** Whether a step's texts wait to be drawn. */
    holds: () => held,
    /** Takes a step (applied, not only asked about), its texts held till it lands; one that lands nowhere draws them as it ends. */
    step<T>(apply: boolean, run: () => T): T {
      held = apply;
      try { return run(); } finally { if (held) { held = false; binding()?.flushDeferred(); } }
    },
    /** Where the step lands: whether its texts were held, the hold ending — its blocks are drawn first. */
    land() {
      const was = held;
      held = false;
      return was;
    },
  };
}
