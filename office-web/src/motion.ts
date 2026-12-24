// The office's ways in and out: a dialog, a toast, the home's drawer and the toolbar's row under
// More come in by their class's animation in motion.css, and on their way out what React has
// taken away stays a moment as a still copy that plays the way out, then goes. One place for
// every one the office has or gets; with reduced motion asked for, nothing moves (motion.css)
// and nothing stays.

/** How long after it comes a toast goes: seven seconds once it is in (motion.css). */
export const toastFor = 7250;

const leaves = ".scrim, .toast, .drawer, .tool-more";

/** Watches the page for a dialog, toast, drawer or More row taken away, to play its way out. */
export function watchLeaving(root: HTMLElement = document.body): () => void {
  const still = window.matchMedia("(prefers-reduced-motion: reduce)");
  const watcher = new MutationObserver((records) => {
    if (still.matches) return;
    for (const record of records) {
      if (!record.target.isConnected) continue;
      for (const node of record.removedNodes) {
        if (node instanceof HTMLElement && node.matches(leaves) && !node.classList.contains("leaving")) leave(node, record.target, record.nextSibling);
      }
    }
  });
  watcher.observe(root, { childList: true, subtree: true });
  return () => watcher.disconnect();
}

function leave(gone: HTMLElement, parent: Node, next: Node | null) {
  const copy = gone.cloneNode(true) as HTMLElement;
  // A copy keeps the attributes but not what was typed or ticked since, so that is carried over.
  const fields = gone.querySelectorAll<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>("input, textarea, select");
  copy.querySelectorAll<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>("input, textarea, select").forEach((field, at) => {
    const was = fields[at];
    // A file chosen can't be put in another box: the copy goes without it.
    if (!was || was.type === "file") return;
    field.value = was.value;
    if (field instanceof HTMLInputElement && was instanceof HTMLInputElement) field.checked = was.checked;
  });
  copy.classList.add("leaving");
  copy.setAttribute("aria-hidden", "true");
  copy.inert = true;
  parent.insertBefore(copy, next?.parentNode === parent ? next : null);
  // It goes when its own way out and its children's are done; a copy whose way out never ends
  // (a spinner inside, say) goes after the longest way out there is.
  const own = copy.getAnimations({ subtree: true }).filter(({ effect }) => {
    const target = effect instanceof KeyframeEffect ? effect.target : null;
    return target === copy || target?.parentElement === copy;
  });
  const fallback = window.setTimeout(() => copy.remove(), 400);
  void Promise.all(own.map((animation) => animation.finished)).then(
    () => (window.clearTimeout(fallback), copy.remove()),
    () => undefined,
  );
}
