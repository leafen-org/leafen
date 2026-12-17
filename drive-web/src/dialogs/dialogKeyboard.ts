// The keyboard while a dialog is over the page: it goes into the dialog —
// to the first field it asks in, its main button, or the dialog itself —,
// goes round within it, and goes back where it was as the dialog closes.
// And the name a screen reader gives the dialog: its title's.
import { useEffect, useId, useRef, type KeyboardEvent } from "react";

const FIELD = ".dialog-title input, .dialog-body input:not([type=checkbox], [type=radio], [type=hidden]), .dialog > input, .dialog textarea, .share-window input:not([type=checkbox], [type=radio], [type=hidden])";

export function useDialogKeyboard() {
  const box = useRef<HTMLDivElement>(null);
  const name = useId();
  const come = (opening: boolean) => {
    const at = box.current;
    if (!at) return;
    const first = [...at.querySelectorAll<HTMLElement>(FIELD)].find((field) => field.offsetParent !== null && !(field as HTMLInputElement).disabled);
    const main = opening ? at.querySelector<HTMLElement>(".dialog-actions .primary:not([disabled])") : null;
    (first ?? main ?? at).focus({ preventScroll: true });
  };
  useEffect(() => {
    const before = document.activeElement;
    if (!box.current?.contains(before)) come(true);
    // What had the keyboard may go, as the dialog shows another of its pages:
    // not to the main button then, which a key held a moment longer would press.
    const stay = () =>
      window.setTimeout(() => {
        const now = document.activeElement;
        if ((now === null || now === document.body) && box.current && !document.querySelector(".menu-layer")) come(false);
      });
    window.addEventListener("focusout", stay);
    return () => {
      window.removeEventListener("focusout", stay);
      window.setTimeout(() => {
        const now = document.activeElement;
        if ((now === null || now === document.body) && before instanceof HTMLElement && before.isConnected) before.focus({ preventScroll: true });
      });
    };
  }, []);
  useEffect(() => {
    const title = box.current?.querySelector(".dialog-title");
    if (title && !title.id) title.id = name;
  });
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key !== "Tab" || !box.current) return;
    const stops = [...box.current.querySelectorAll<HTMLElement>("a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex='0']")].filter(
      (stop) => stop.tabIndex >= 0 && stop.offsetParent !== null,
    );
    const now = document.activeElement;
    const edge = event.shiftKey ? stops[0] : stops[stops.length - 1];
    if (!stops.length || (now !== edge && !(now === box.current && event.shiftKey))) return;
    event.preventDefault();
    (event.shiftKey ? stops[stops.length - 1] : stops[0]).focus();
  };
  return { ref: box, role: "dialog", "aria-modal": true, "aria-labelledby": name, tabIndex: -1, onKeyDown } as const;
}
