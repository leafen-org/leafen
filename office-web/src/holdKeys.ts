/** What is typed, pasted or dropped: a key that would write, not one that moves or a shortcut. */
const writes = (event: Event) =>
  !(event instanceof KeyboardEvent) || (!event.ctrlKey && !event.metaKey && (event.key.length === 1 || ["Enter", "Backspace", "Delete", "Tab"].includes(event.key)));

/**
 * Keeps the keys from the engine — the head's, the dialogs' and the browser's own go on — until the answer is called;
 * `held` hears each that would have written something, which the page then says why it didn't.
 */
export function holdKeys(held?: () => void): () => void {
  const hold = (event: Event) => {
    if (event.target instanceof Element && event.target.closest(".office-head, .dialog, .comments, .versions-page")) return;
    event.stopImmediatePropagation();
    const { ctrlKey, metaKey } = event as KeyboardEvent;
    if (!ctrlKey && !metaKey && event.cancelable) event.preventDefault();
    if (event.type !== "keypress" && writes(event)) held?.();
  };
  const kinds = ["keydown", "keypress", "beforeinput", "compositionstart", "paste", "drop"];
  for (const kind of kinds) window.addEventListener(kind, hold, true);
  return () => {
    for (const kind of kinds) window.removeEventListener(kind, hold, true);
  };
}
