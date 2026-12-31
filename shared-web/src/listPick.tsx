// A list to pick one from, on a service's screens: the browser's own list — its
// keys, a phone's wheel and what a screen reader says of it stay — with the
// service's mark in place of the browser's arrow, which is another in each
// browser, at another place. Every service's lists are this one: a list
// written on its own fails the build (scripts/check-web-app-boundaries.mjs).
import { createElement, type ComponentProps, type ReactNode } from "react";
import "./listPick.css";

/** What holds the two: an element of its own name, as a screen's looks of the words beside a list (`label > span`) aren't the list's. */
const WHOLE = "leafen-list-pick";

/** `className` is the whole's, its mark too; anything else is the list's own. */
export function ListPick({ className, mark, ...list }: ComponentProps<"select"> & { mark: ReactNode }) {
  return createElement(WHOLE, { className: className ? `${WHOLE} ${className}` : WHOLE }, <select {...list} />, mark);
}

/** The same for a screen drawn without React: `mark` is its drawing, as markup. */
export function drawnListPick(mark: string): { whole: HTMLElement; list: HTMLSelectElement } {
  const whole = Object.assign(document.createElement(WHOLE), { className: WHOLE, innerHTML: mark });
  const list = document.createElement("select");
  whole.prepend(list);
  return { whole, list };
}
