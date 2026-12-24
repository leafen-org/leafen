// The right button's menu over an engine's document, drawn as the menu bar's (Lines.tsx): it opens where the
// button was pressed, and by ⌘⇧\, Shift+F10 or the Menu key where the person is.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { fromStart } from "@leafen/shared-web/readingSides";
import type { Kind } from "../../engine";
import { t } from "../../i18n";
import { onMac, pressed } from "../keys";
import { Lines } from "../Lines";
import type { Do, Here, Line, Page } from "../types";
import { linesAt } from "./lines";
import { pictures } from "./pictures";
import { placeAt, placeNow, type Control, type Press } from "./place";

type Open = { x: number; y: number; lines: Line[]; tab: boolean };

export function useContextMenu({ control, kind, here, page, onDo, again }: {
  control: Control | null; kind: Kind | null; here: Here; page: Page; onDo: (act: Do) => void; again: () => void;
}): ReactNode {
  const [open, setOpen] = useState<Open | null>(null);
  const box = useRef<HTMLDivElement>(null);
  const look = useRef(again);
  look.current = again;
  useEffect(() => {
    if (!control || !kind) return;
    // A right press handed on to the engine, where the menu is its own.
    let handing = false;
    let turn = 0;
    const isCanvas = (target: EventTarget | null): target is HTMLCanvasElement => target instanceof HTMLCanvasElement && Boolean(target.closest(".office-stage"));
    const right = (event: PointerEvent) => event.button === 2 || (onMac && event.button === 0 && event.ctrlKey);
    const hand = ({ canvas, x, y, pointer }: Press) => {
      handing = true;
      for (const [type, buttons] of [["pointerdown", 2], ["pointerup", 0]] as const) {
        canvas.dispatchEvent(new PointerEvent(type, { pointerId: pointer, pointerType: "mouse", isPrimary: true, clientX: x, clientY: y, button: 2, buttons, bubbles: true, cancelable: true }));
      }
      handing = false;
    };
    const show = async (press: Press) => {
      const mine = ++turn;
      const place = await placeAt[kind](control, press).catch(() => null);
      look.current();
      if (mine !== turn || !place) return;
      if (place === "engine") return hand(press);
      setOpen({ x: press.x, y: press.y, lines: linesAt(kind, place), tab: place.in === "tab" });
    };
    const down = (event: PointerEvent) => {
      if (handing || !isCanvas(event.target) || !right(event)) return;
      setOpen(null);
      // The spreadsheet takes the press itself (place.ts); from the others it is kept.
      if (kind === "xlsx" && event.button === 2) return;
      event.preventDefault();
      event.stopImmediatePropagation();
    };
    const up = (event: PointerEvent) => {
      if (handing || !isCanvas(event.target) || !right(event)) return;
      const press: Press = { canvas: event.target, x: event.clientX, y: event.clientY, pointer: event.pointerId, time: performance.now() };
      if (kind !== "xlsx" || event.button !== 2) event.stopImmediatePropagation();
      // A press with Control on a Mac is the right button's.
      if (kind === "xlsx" && event.button !== 2) hand(press);
      void show(press);
    };
    const key = (event: KeyboardEvent) => {
      const own = pressed("Mod+Shift+\\", event) || (event.key === "F10" && event.shiftKey) || event.key === "ContextMenu";
      if (!own || !(event.target instanceof Element) || !event.target.closest(".office-stage")) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      void placeNow(kind, control).then(async (place) => {
        if (!place) return;
        const canvas = document.querySelector<HTMLCanvasElement>(".office-stage canvas:not([hidden])")?.getBoundingClientRect();
        const seen = (await control.uiInspect()) as { window: [number, number]; caret?: { x: number; y: number; h: number } | null };
        const scale = (canvas?.width ?? 0) / seen.window[0];
        const { caret } = seen;
        const at = caret
          ? { x: (canvas?.left ?? 0) + caret.x * scale, y: (canvas?.top ?? 0) + (caret.y + caret.h) * scale }
          : { x: window.innerWidth / 2 - 160, y: window.innerHeight / 3 };
        setOpen({ ...at, lines: linesAt(kind, place), tab: false });
      }, () => undefined);
    };
    const names = [["pointerdown", down], ["pointerup", up], ["keydown", key]] as const;
    for (const [name, act] of names) window.addEventListener(name, act as EventListener, true);
    return () => {
      turn = -1;
      for (const [name, act] of names) window.removeEventListener(name, act as EventListener, true);
    };
  }, [control, kind]);
  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => !box.current?.contains(event.target as Node) && setOpen(null);
    window.addEventListener("pointerdown", away, true);
    return () => window.removeEventListener("pointerdown", away, true);
  }, [open]);
  if (!open) return null;
  return (
    <div ref={box} className={`context-menu ${kind ?? ""}`} onContextMenu={(event) => event.preventDefault()}>
      <Lines key={`${open.x},${open.y}`} lines={open.lines} here={here} page={page} at={{ start: fromStart(open.x), top: open.y }} label={t("context.menu")} pictures={open.tab ? undefined : pictures} quiet
        onClose={() => setOpen(null)} onDo={(act) => (setOpen(null), onDo(act))} />
    </div>
  );
}
