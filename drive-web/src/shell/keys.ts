// The drive's keyboard, as the shortcuts dialog lists it: keys on their own (/,
// ⌘/, ⇧⌘S), and pairs pressed one after the other (⌥G then N, ⌥V then D, ^C
// then F, ^T then Q) — the first of a pair waits a moment for the second, which
// then does nothing else.
import { useEffect, useRef } from "react";
import { detailsCover } from "../state";

export const mac = /Mac|iPhone|iPad/.test(navigator.platform);

/**
 * Where keys are the person's typing, or a dialog's or a menu's own, the drive's keys stay out. So they do where the key has
 * already taken what it was pressed on off the page: a folder's line opened in the folder picker, whose dialog is no longer around it.
 */
export function typingIn(target: EventTarget | null): boolean {
  return target instanceof HTMLElement &&
    (!target.isConnected || !!target.closest("input, textarea, select, [contenteditable=''], [contenteditable='true'], [role=dialog], .menu-layer"));
}

/** What the frame's keys ask of the list on the page; `back`, to take the keyboard where it last was in it. */
export type ListCommand = "back" | "up" | "sort" | "more" | "folderMenu" | "items" | "filters";

export function sendList(command: ListCommand): void {
  window.dispatchEvent(new CustomEvent<ListCommand>("drive:list", { detail: command }));
}

/** Does what the frame's keys ask of the list on the page. */
export function useListCommands(on: (command: ListCommand) => void): void {
  const latest = useRef(on);
  latest.current = on;
  useEffect(() => {
    const follow = (event: Event) => latest.current((event as CustomEvent<ListCommand>).detail);
    window.addEventListener("drive:list", follow);
    return () => window.removeEventListener("drive:list", follow);
  }, []);
}

export type AppKeys = {
  shortcuts: () => void;
  search: () => void;
  newMenu: () => void;
  settings: () => void;
  undo: () => void;
  redo: () => void;
  /** ⌥V then D (details), A (activity), E (approvals), L (grid or list). */
  view: (letter: string) => void;
  /** ⌥G then a letter: where the keyboard goes. */
  go: (letter: string) => void;
  /** ^C then a letter: what is made or uploaded. */
  create: (letter: string) => void;
  density: () => void;
  regions: (back: boolean) => void;
  /** Escape in the details pane, which it closes. */
  leaveDetails: () => void;
};

type Pair = "go" | "view" | "create" | "density";
const PAIR_WAIT = 1500;

/** The frame's keys, heard before the list's so a pair's second key is only the pair's. */
export function useAppKeys(keys: AppKeys): void {
  const latest = useRef(keys);
  latest.current = keys;
  useEffect(() => {
    let pair: { name: Pair; until: number } | null = null;
    const onKey = (event: KeyboardEvent) => {
      const keys = latest.current;
      const letter = event.code.startsWith("Key") ? event.code.slice(3) : "";
      if (["Shift", "Control", "Alt", "Meta"].includes(event.key)) return;
      if (pair && Date.now() < pair.until && letter && !event.metaKey) {
        const name = pair.name;
        pair = null;
        event.preventDefault();
        event.stopPropagation();
        if (name === "go") keys.go(letter);
        else if (name === "view") keys.view(letter);
        else if (name === "create") keys.create(letter);
        else if (letter === "Q") keys.density();
        return;
      }
      pair = null;
      const command = mac ? event.metaKey : event.ctrlKey;
      // ⌘F6 steps out of the search box too, as it is the way between the page's parts — not out of a dialog or a menu.
      const inLayer = event.target instanceof Element && event.target.closest("[role=dialog], .menu-layer");
      if (command && event.key === "F6" && !inLayer) {
        event.preventDefault();
        event.stopPropagation();
        return keys.regions(event.shiftKey);
      }
      if (typingIn(event.target)) return;
      if (event.key === "Escape" && event.target instanceof Element && event.target.closest(".details") && !document.querySelector(".scrim, .menu-layer, .picks")) {
        event.preventDefault();
        event.stopPropagation();
        return keys.leaveDetails();
      }
      // ^ is the Control key, apart from ⌘ on a Mac.
      const control = event.ctrlKey && !(mac && event.metaKey);
      const start = (name: Pair) => {
        pair = { name, until: Date.now() + PAIR_WAIT };
      };
      if (event.altKey && !event.metaKey && !event.ctrlKey && (letter === "G" || letter === "V")) {
        event.preventDefault();
        return start(letter === "G" ? "go" : "view");
      }
      if (control && !event.altKey && !event.shiftKey && letter === "C") {
        // Elsewhere ^C is also ⌘C, which copies the picked items: the list hears it too.
        if (mac) event.preventDefault();
        return start("create");
      }
      if (control && !event.altKey && !event.shiftKey && letter === "T") {
        event.preventDefault();
        return start("density");
      }
      const act = (run: () => void) => {
        event.preventDefault();
        event.stopPropagation();
        run();
      };
      if (command && event.code === "Slash") return act(keys.shortcuts);
      // Both go to the search box, which opens to its suggestions.
      if ((event.key === "/" || event.key === "'") && !event.metaKey && !event.ctrlKey && !event.altKey) return act(keys.search);
      if (control && !event.shiftKey && !event.altKey && letter === "N") return act(keys.newMenu);
      if (command && event.shiftKey && !event.altKey && letter === "S") return act(keys.settings);
      if (command && event.shiftKey && !event.altKey && letter === "F") return act(() => sendList("filters"));
      if (control && !event.shiftKey && !event.altKey && letter === "R") return act(() => sendList("sort"));
      if (control && event.shiftKey && !event.altKey && letter === "A") return act(() => sendList("folderMenu"));
      if ((mac && control && !event.shiftKey && !event.altKey && letter === "A") || (event.shiftKey && event.key === "F10")) return act(() => sendList("more"));
      if (command && !event.shiftKey && !event.altKey && letter === "Z") return act(keys.undo);
      if (command && !event.altKey && (letter === "Y" ? !event.shiftKey : event.shiftKey && letter === "Z")) return act(keys.redo);
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);
}

/** The page's parts ⌘F6 steps through: the search box, the places, the list, the details pane — by its title, not the button that closes it. */
export function stepRegion(back: boolean): void {
  const regions = [".header .search input", ".nav", ".main", ".details"]
    .map((selector) => document.querySelector<HTMLElement>(selector))
    // Not the places folded away in a narrow window, nor the page where the details cover it.
    .filter((region): region is HTMLElement => region?.checkVisibility() === true && !(region.matches(".main") && detailsCover() && document.querySelector(".details")));
  if (!regions.length) return;
  const at = regions.findIndex((region) => region.contains(document.activeElement));
  const next = regions[(at + (back ? regions.length - 1 : 1) + (at < 0 && back ? 1 : 0)) % regions.length];
  focusIn(next.querySelector<HTMLElement>(":scope > .details-head .details-title") ?? next);
}

/** Puts the keyboard in a part of the page: its first button or field, or the part itself. */
export function focusIn(region: HTMLElement | null): void {
  if (!region) return;
  const first = region.matches("input, button, .details-title") ? region : region.querySelector<HTMLElement>("button:not([disabled]), input, [tabindex='0'], [role=row][tabindex]");
  if (first) return first.focus();
  if (!region.hasAttribute("tabindex")) region.setAttribute("tabindex", "-1");
  region.focus();
}
