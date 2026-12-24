// Tooltips, one layer for the whole drive: a small dark label under what the
// pointer rests on, or the keyboard comes to, a moment later — over it where
// the element asks (a row's quick buttons) or there is no room below. It says
// the element's data-tip; else its title, which it takes over so the browser's
// own doesn't show too; else the name of a button that shows only an icon;
// else the whole of a text cut short there. A key that does the same is
// written in the words (tipWith).
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { cutTextAt } from "@leafen/shared-web/overflowTitles";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { shownKey } from "../files/fileMenu";
import { t } from "../i18n";

type Shown = { text: string; box: DOMRect; above: boolean; titled: boolean };

/** How long the pointer rests before the tip comes. */
const WAIT = 300;

const TIPPED = "[data-tip], [title], button[aria-label], a[aria-label], [role=button][aria-label]";

/** A tip's words with the keys that do the same: "목록 레이아웃(⌥V 다음 L)". */
export const tipWith = (label: string, keys: string) => t("tip.withKeys", { label, keys: shownKey(keys) });

/** What a button that shows only an icon says where keys do the same: its name to a screen reader and its tip alike, the keys in both. */
export const keyed = (label: string, keys: string) => {
  const said = tipWith(label, keys);
  return { "aria-label": said, "data-tip": said };
};

/** What a tip on this element would say, or null for none. */
function tipOf(element: HTMLElement): string | null {
  const title = element.getAttribute("title");
  if (title) {
    element.dataset.tip = title;
    element.removeAttribute("title");
  }
  if (element.dataset.tip !== undefined) return element.dataset.tip || null;
  const label = element.getAttribute("aria-label");
  // A control with words says them already; one with only an icon says its name.
  return label && !element.textContent?.trim() ? label : null;
}

/** The nearest element, from this one out, that has a tip. */
function tippedFrom(target: EventTarget | null): HTMLElement | null {
  let at = target instanceof Element ? target.closest<HTMLElement>(TIPPED) : null;
  while (at && (at.closest(".tip, [aria-hidden=true]") || tipOf(at) === null)) at = at.parentElement?.closest<HTMLElement>(TIPPED) ?? null;
  return at;
}

export function Tips() {
  const [shown, setShown] = useState<Shown | null>(null);
  const tip = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let timer = 0;
    let on: HTMLElement | null = null;
    const hide = () => {
      window.clearTimeout(timer);
      on = null;
      setShown(null);
    };
    const soon = (element: HTMLElement | null) => {
      if (element === on) return;
      hide();
      if (!element) return;
      on = element;
      timer = window.setTimeout(() => {
        if (!on?.isConnected) return;
        const said = tipOf(on), short = said ? null : cutTextAt(on), element = short?.element ?? on, text = said ?? short?.text;
        if (text) setShown({ text, box: element.getBoundingClientRect(), above: element.dataset.tipPlace === "above", titled: element.dataset.tipTitled !== undefined });
      }, WAIT);
    };
    const over = (event: PointerEvent) => event.pointerType === "mouse" && soon(tippedFrom(event.target) ?? (event.target instanceof HTMLElement ? event.target : null));
    const out = (event: PointerEvent) => on && !(event.relatedTarget instanceof Node && on.contains(event.relatedTarget)) && hide();
    // The keyboard shows the tip of what it comes to itself, not of what that is in.
    const focus = (event: FocusEvent) => {
      const target = event.target instanceof HTMLElement && event.target.matches(":focus-visible") ? event.target : null;
      soon(target && target.matches(TIPPED) && tipOf(target) !== null ? target : null);
    };
    const key = (event: KeyboardEvent) => event.key === "Escape" && hide();
    document.addEventListener("pointerover", over);
    document.addEventListener("pointerout", out);
    document.addEventListener("focusin", focus);
    document.addEventListener("focusout", hide);
    document.addEventListener("pointerdown", hide, true);
    document.addEventListener("keydown", key, true);
    document.addEventListener("scroll", hide, true);
    window.addEventListener("blur", hide);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("pointerover", over);
      document.removeEventListener("pointerout", out);
      document.removeEventListener("focusin", focus);
      document.removeEventListener("focusout", hide);
      document.removeEventListener("pointerdown", hide, true);
      document.removeEventListener("keydown", key, true);
      document.removeEventListener("scroll", hide, true);
      window.removeEventListener("blur", hide);
    };
  }, []);
  // Centred on the element and kept inside the window; 1px under it, or 4px over it.
  useLayoutEffect(() => {
    const box = tip.current;
    if (!shown || !box) return;
    const { width, height } = box.getBoundingClientRect();
    const under = shown.box.bottom + 1;
    const over = shown.box.top - 4 - height;
    const top = shown.above ? (over >= 0 ? over : under) : under + height <= window.innerHeight ? under : over;
    const { start, end } = sidesOf(shown.box);
    box.style.insetInlineStart = `${Math.max(0, Math.min((start + end) / 2 - width / 2, window.innerWidth - width))}px`;
    box.style.top = `${top}px`;
    box.style.visibility = "visible";
  }, [shown]);
  if (!shown) return null;
  return createPortal(
    <div ref={tip} className={`tip${shown.above ? " over" : ""}${shown.titled ? " titled" : ""}`} role="tooltip" aria-hidden>
      {shown.text}
    </div>,
    document.body,
  );
}
