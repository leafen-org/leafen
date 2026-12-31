"use client";

import { useEffect, useMemo, useState } from "react";
import { pageOpenBehindPeeks } from "@/components/editor/nativeTiptapFocus";
import { listenForPageHistoryStep, listenForPageUndo } from "@/components/editor/pageUndo";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { imeComposing } from "./fieldKeyBoundary";
import { modalWindows } from "./modalWindows";
import { FRAME_SURFACE, holdSurface, makeFrameHistoryBy } from "./openSurfaces";
import { ROUTE_CHANGE_EVENT } from "./router";

/**
 * A change made on a screen with no editor of its own: what takes it back
 * and what makes it again, and the key a value typed on in it is known by
 * (valueStepRecorder).
 */
export type SurfaceStep = { back(): void; again(): void; key?: string };

const MOST_STEPS = 100;

/** The steps of one such screen, and what hears its keys while it is listened for. */
function surfaceHistory() {
  let done: SurfaceStep[] = [], undone: SurfaceStep[] = [];
  const record = (step: SurfaceStep) => {
    done.push(step);
    if (done.length > MOST_STEPS) done.shift();
    undone = [];
  };
  /** Whether the history ends with this step, nothing done or undone since. */
  const isLatest = (key: string) => !undone.length && done.at(-1)?.key === key;
  /** A step whose change the server refused leaves the history, or one a notice's button took back (`taken`): the latest, ⌘⇧Z does it again. */
  const drop = (key: string, taken = false) => {
    if (taken && done.at(-1)?.key === key) { undone.push(done.pop()!); return; }
    done = done.filter((step) => step.key !== key);
    undone = undone.filter((step) => step.key !== key);
  };
  const step = (forward: boolean) => {
    const taken = (forward ? undone : done).pop();
    if (!taken) return false;
    (forward ? done : undone).push(taken);
    if (forward) taken.again(); else taken.back();
    return true;
  };
  const keys = (event: KeyboardEvent) => {
    if (event.defaultPrevented || !primaryModifier(event) || event.altKey || imeComposing(event)) return;
    const key = chordLetter(event);
    if (key !== "z" && key !== "y") return;
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target && (target.isContentEditable || target.matches("input:not([type=\"checkbox\"]), textarea, select")
      || target.closest("[role=\"dialog\"], [role=\"alertdialog\"], [role=\"menu\"], [role=\"listbox\"]"))) return;
    if (modalWindows().length || document.querySelector("[data-row-peek-panel], [data-page-peek]") || pageOpenBehindPeeks()) return;
    if (step(event.shiftKey || key === "y")) event.preventDefault();
  };
  /** Hears the screen's keys, and the steps and asks that name it by its key, until what it gives is called. */
  const listen = (pageKey: string) => {
    document.addEventListener("keydown", keys);
    const stops = [
      holdSurface(pageKey),
      listenForPageUndo(pageKey, step, (forward) => (forward ? undone : done).length > 0),
      listenForPageHistoryStep(pageKey, (key, take) => {
        // Refused by the server, what it did stays, and the step is none to do again.
        const taken = (forward: boolean) => void take(forward).then((landed) => { if (!landed) drop(key); }, () => drop(key));
        record({ key, back: () => taken(false), again: () => taken(true) });
        return { drop: (back) => drop(key, back), latest: () => isLatest(key) };
      }),
    ];
    return () => { document.removeEventListener("keydown", keys); for (const stop of stops) stop(); };
  };
  return { record, isLatest, drop, listen };
}

/**
 * The ⌘Z and ⌘⇧Z of a screen that has no page editor to keep its history —
 * "내 작업", People — take back what was changed there (in "내 작업" a task
 * checked off comes back with ⌘Z; in People, an "About" written into a row
 * goes with ⌘Z and comes back with ⌘⇧Z, the cell staying chosen). The screen
 * keeps its steps here and hears the keys pressed on it, or asked of it from
 * a cell (requestPageUndo with the screen's key); a field, menu, window or an
 * open row's peek keeps its own. What is changed of a page from the sidebar
 * or a list while the screen is open — a page sent to the trash, archived,
 * moved, renamed (pageChangeSteps.ts) — is a step of it too, in the order done.
 */
export function useSurfaceUndo(pageKey: string) {
  const [history] = useState(surfaceHistory);
  useEffect(() => history.listen(pageKey), [history, pageKey]);
  return useMemo(() => Object.assign((step: SurfaceStep) => history.record(step), { isLatest: history.isLatest, drop: history.drop }), [history]);
}

// A screen that keeps no history of its own — the home, the library, the
// inbox — has the app's frame keep what is changed of a page there, until
// another screen opens: a page sent to the trash from the sidebar over the
// home comes back with ⌘Z there, and not from the page opened next.
makeFrameHistoryBy(() => {
  const stop = surfaceHistory().listen(FRAME_SURFACE), openedAt = window.location.pathname;
  const left = () => {
    if (window.location.pathname === openedAt) return;
    stop();
    window.removeEventListener(ROUTE_CHANGE_EVENT, left);
    window.removeEventListener("popstate", left);
  };
  window.addEventListener(ROUTE_CHANGE_EVENT, left);
  window.addEventListener("popstate", left);
});
