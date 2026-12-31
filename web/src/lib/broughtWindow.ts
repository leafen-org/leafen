// The window that shows everything an import brought in turned off (the
// import's own screens) opens from what is pressed on a page too. The page
// knows only that there is one: whoever draws it says so here.

type OpenBroughtWindow = (bringInId: string) => void;
let opens: OpenBroughtWindow | null = null;

/** Says how the window of an import opens; answers how to take that back. */
export function registerBroughtWindow(open: OpenBroughtWindow): () => void {
  opens = open;
  return () => { if (opens === open) opens = null; };
}

/** Opens the window of an import, where something draws one. */
export function broughtWindow(bringInId: string): (() => void) | null {
  const open = opens;
  return open && bringInId ? () => open(bringInId) : null;
}
