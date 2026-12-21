// A window opened over the screen takes the focus as it opens, as Slack's
// do, and gives it back where it was as it closes: for those drawn on a
// window's ground of their own (.m-modal-back) rather than through Over
// (Confirm.tsx), which does the same for its own. Watched in one place, so
// every such window, now and later, keeps to it.
const opened = new Map<Element, HTMLElement | null>();

function took(back: Element) {
  if (opened.has(back) || back.classList.contains("m-modal-front")) return;
  const before = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
  opened.set(back, before);
  // After what it holds has taken the focus by itself (a field's autofocus), on the next frame.
  requestAnimationFrame(() => {
    const shown = back.querySelector<HTMLElement>("[role=dialog], [role=alertdialog]");
    if (!shown || !back.isConnected || shown.contains(document.activeElement)) return;
    if (!shown.hasAttribute("tabindex")) shown.tabIndex = -1;
    shown.focus({ preventScroll: true });
  });
}

function gone(back: Element) {
  const before = opened.get(back);
  opened.delete(back);
  // Given back only where nothing else has taken it (the page has it).
  requestAnimationFrame(() => {
    if (before?.isConnected && (document.activeElement === document.body || document.activeElement === null)) before.focus({ preventScroll: true });
  });
}

/** Starts watching the screens for windows opening and closing. */
export function followDialogFocus(): void {
  const each = (nodes: NodeList, act: (back: Element) => void) => {
    for (const node of nodes) {
      if (!(node instanceof Element)) continue;
      if (node.classList.contains("m-modal-back")) act(node);
      for (const inner of node.querySelectorAll(".m-modal-back")) act(inner);
    }
  };
  new MutationObserver((records) => {
    for (const record of records) {
      each(record.removedNodes, gone);
      each(record.addedNodes, took);
    }
  }).observe(document.body, { childList: true, subtree: true });
}
