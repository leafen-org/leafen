// One thing at a time stands at a view's end: a canvas's or a list's own (its
// details, an item, its threads), or a pane of the messenger's (a profile, a
// group, a file's details). The one opened last is seen. A pane opened over the
// view's own goes back to it (‹), which kept what was written in it, or closes
// both (✕).
import { useLayoutEffect, useRef, useSyncExternalStore } from "react";

import { usePaneOver } from "./paneRoom";

type Side = { close: () => void };
let pane: Side | null = null;
let own: Side | null = null;
const told = new Set<() => void>();
const tell = () => told.forEach((one) => one());
const listen = (one: () => void) => (told.add(one), () => void told.delete(one));

/** Closes the pane over a view's own side, for what is opened there again. */
export const uncover = () => pane?.close();

/** What a canvas or a list has open at its own end ("" for nothing); whether it is seen. */
export function useOwnSide(open: string, close: () => void): boolean {
  const now = useRef(close);
  now.current = close;
  const covered = useSyncExternalStore(listen, () => pane !== null);
  useLayoutEffect(() => {
    if (!open) return;
    uncover();
    const mine = { close: () => now.current() };
    own = mine;
    tell();
    return () => {
      if (own === mine) own = null;
      tell();
    };
  }, [open]);
  return !covered;
}

/** One of the messenger's panes, and what its head has: ‹ back to what it
 * stands over, ✕ to close all there is. on: false where the same is drawn as a
 * view's own. */
export function usePaneHead(close: () => void, on = true): { back?: () => void; close?: () => void } {
  const now = useRef(close);
  now.current = close;
  const over = usePaneOver();
  const under = useSyncExternalStore(listen, () => own);
  useLayoutEffect(() => {
    if (!on) return;
    const mine = { close: () => now.current() };
    pane = mine;
    tell();
    return () => {
      if (pane === mine) pane = null;
      tell();
    };
  }, [on]);
  if (on && over) return { back: close };
  return on && under ? { back: close, close: () => (under.close(), close()) } : { close };
}
