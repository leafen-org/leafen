// The page area (AppShell's main) holding a page's scroll as a child of its
// own, told so by the scroll as it is put in and taken out: the page area
// then lays its children in a column, the scroll taking what the bars over
// it leave (AppShell.module.css). A ":has()" on the page area did it, which
// Chrome worked out again at each element put in anywhere in the page — each
// new line of a long page.
const held = new WeakMap<HTMLElement, number>();

/**
 * A ref for a page's scroll ([data-page-scroll]): marks the page area it
 * stands in, while it does (React 19's ref cleanup). Keep it stable
 * (useCallback): a new one each render takes the mark off and puts it back.
 */
export function holdPageScrollHost(scroll: HTMLElement | null): (() => void) | undefined {
  const host = scroll?.parentElement;
  if (!host?.hasAttribute("data-app-main")) return undefined;
  held.set(host, (held.get(host) ?? 0) + 1);
  host.dataset.pageScrollHost = "true";
  return () => {
    const left = (held.get(host) ?? 1) - 1;
    held.set(host, left);
    if (left <= 0) delete host.dataset.pageScrollHost;
  };
}
