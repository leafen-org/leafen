import { useEffect, useRef, type RefObject } from "react";
import type { Carry } from "./gridCarry";

// What a press on a place of the start screen comes to, decided here once for
// the grid and the hidden apps' window: a press let go where it began opens
// the place (the cell's own link or button does), one pulled away carries it,
// the mouse's right button — or the keys' menu key — opens its menu, and a
// finger held still opens the same menu, which a pull then puts away to carry
// the place. A finger that moves before that scrolls the screen: nothing here
// holds it back, and no place opens or moves by it.

/** How far a press goes before it carries the place; under it, it is still a press. */
const PULLED = 7;
/** How long a finger is held still for the menu. */
const HELD_MS = 450;
/** A finger that moved this far before that scrolls. */
const SLIPPED = 10;

export type PlaceMenuAt = { x: number; y: number; pressed: true } | null;

export type PlacePress = {
  /** Carries the place pressed, from where it was pressed; null for one that stays where it is. */
  carry(id: string, cell: HTMLElement, start: { clientX: number; clientY: number }): Carry | null;
  /** It was let go where it lands. */
  landed(id: string, to: number): void;
  /** Opens the place's menu: at the pointer, or by its icon for a finger and the keys (null). */
  menu(id: string, cell: HTMLElement, at: PlaceMenuAt): void;
  /** Puts an open menu away, the finger that opened it now pulling the place. */
  closeMenu(): void;
};

type Press = { id: string; cell: HTMLElement; pointer: number; touch: boolean; x: number; y: number; held: boolean; carry: Carry | null; timer: number };

/** Follows the presses on the places in `root`, each cell named by its place (data-start-place). */
export function usePlacePress(root: RefObject<HTMLElement | null>, handlers: PlacePress) {
  const latest = useRef(handlers);
  latest.current = handlers;
  useEffect(() => {
    const element = root.current;
    if (!element) return undefined;
    let press: Press | null = null;
    const cellOf = (target: EventTarget | null) => {
      const cell = target instanceof Element ? target.closest<HTMLElement>("[data-start-place]") : null;
      return cell && element.contains(cell) ? cell : null;
    };
    const point = (from: Press) => ({ clientX: from.x, clientY: from.y });

    // The click a carry or a held finger ends in is no press of the place. It
    // comes with no press of its own before it: a new press ends the wait for it.
    const dropClick = () => {
      const swallow = (click: Event) => {
        click.preventDefault();
        click.stopPropagation();
        stop();
      };
      const stop = () => {
        window.clearTimeout(timer);
        window.removeEventListener("click", swallow, true);
        window.removeEventListener("pointerdown", stop, true);
      };
      const timer = window.setTimeout(stop, 300);
      window.addEventListener("click", swallow, true);
      window.addEventListener("pointerdown", stop, true);
    };
    const end = () => {
      if (!press) return;
      window.clearTimeout(press.timer);
      press = null;
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up, true);
      window.removeEventListener("pointercancel", lost);
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("blur", lost);
    };
    const hold = () => {
      if (!press || press.carry) return;
      press.held = true;
      navigator.vibrate?.(8);
      latest.current.menu(press.id, press.cell, null);
    };

    const down = (event: PointerEvent) => {
      const cell = cellOf(event.target);
      if (!cell || event.button !== 0 || !event.isPrimary || event.ctrlKey || event.metaKey || press) return;
      press = { id: cell.dataset.startPlace ?? "", cell, pointer: event.pointerId, touch: event.pointerType === "touch", x: event.clientX, y: event.clientY,
        held: false, carry: null, timer: 0 };
      if (press.touch) press.timer = window.setTimeout(hold, HELD_MS);
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up, true);
      window.addEventListener("pointercancel", lost);
      window.addEventListener("keydown", key, true);
      window.addEventListener("blur", lost);
    };
    const move = (event: PointerEvent) => {
      if (!press || event.pointerId !== press.pointer) return;
      if (press.carry) {
        press.carry.move(event);
        return;
      }
      const moved = Math.hypot(event.clientX - press.x, event.clientY - press.y);
      if (press.touch && !press.held) {
        if (moved > SLIPPED) end();
        return;
      }
      if (moved < PULLED) return;
      if (press.held) latest.current.closeMenu();
      press.carry = latest.current.carry(press.id, press.cell, point(press));
      if (!press.carry) {
        end();
        return;
      }
      press.carry.move(event);
    };
    const up = (event: PointerEvent) => {
      if (!press || event.pointerId !== press.pointer) return;
      const { id, carry, held } = press;
      end();
      if (carry || held) dropClick();
      const landing = carry?.drop();
      if (landing) latest.current.landed(id, landing.to);
    };
    const lost = () => {
      press?.carry?.cancel();
      end();
    };
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || !press?.carry) return;
      event.preventDefault();
      event.stopPropagation();
      dropClick();
      lost();
    };
    // The finger that holds a place, or carries it, doesn't scroll the screen; any other does.
    const touchMove = (event: TouchEvent) => { if (press && (press.held || press.carry)) event.preventDefault(); };
    const touchEnd = (event: TouchEvent) => { if (press?.held && event.cancelable) event.preventDefault(); };
    const menu = (event: MouseEvent) => {
      const cell = cellOf(event.target);
      if (!cell) return;
      event.preventDefault();
      // A finger held on Android says so by this too, some moments after the timer here.
      if (press?.touch) {
        if (!press.held) {
          window.clearTimeout(press.timer);
          hold();
        }
        return;
      }
      const byPointer = event.button === 2 || event.ctrlKey;
      latest.current.menu(cell.dataset.startPlace ?? "", cell, byPointer ? { x: event.clientX, y: event.clientY, pressed: true } : null);
    };
    // A link or a picture pulled is the place's own carry, never the browser's.
    const noDrag = (event: DragEvent) => event.preventDefault();

    element.addEventListener("pointerdown", down);
    element.addEventListener("contextmenu", menu);
    element.addEventListener("dragstart", noDrag);
    element.addEventListener("touchmove", touchMove, { passive: false });
    element.addEventListener("touchend", touchEnd, { passive: false });
    return () => {
      lost();
      element.removeEventListener("pointerdown", down);
      element.removeEventListener("contextmenu", menu);
      element.removeEventListener("dragstart", noDrag);
      element.removeEventListener("touchmove", touchMove);
      element.removeEventListener("touchend", touchEnd);
    };
  }, [root]);
}
