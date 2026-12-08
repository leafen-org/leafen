import { type ReactNode, useRef } from "react";
import { createPortal } from "react-dom";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { useViewEntryFocus } from "@/lib/viewEntryFocus";
import css from "./FirstSetup.module.css";
import { FirstRunOffline } from "./FirstRunOffline";

/**
 * A first run's screen over the whole window as a modal layer of its own
 * (2026-10-28: the app it covered still took Tab, a screen reader and a
 * desktop's accessibility tree, and nothing in it had the focus): the app
 * behind is inert, Tab goes round inside, and focus enters as it opens and
 * again when what it shows changes (`view`) and the focus isn't in it — its
 * first control, which is the field where a view asks for one. Escape does
 * what the step's own way past it does ("나중에", or going on once it is
 * done), as a window's Escape closes it (2026-12-03: Escape did nothing on
 * the address and agents steps); a step with no way past it (the language,
 * the name) takes none. Over it a lost connection says "오프라인" as the top
 * bar does (FirstRunOffline): the bar is under it, and the notice at the
 * window's foot stands under every modal window. While it shows, a change
 * on it — every step of the agents step's moving guide — leaves the page
 * under it as painted, the page area stacking on its own (AppShell.module.css).
 */
export function FirstRunLayer({ view, data, onEscape, children }: {
  /** What the screen shows: a new one takes the focus in again. */
  view: string;
  /** Its data-* attributes, as the step's screen names itself. */
  data: Record<`data-${string}`, string>;
  /** The step's way past it, which Escape takes. */
  onEscape?: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useOverlayLayer(true, { kind: "dialog", ref, onEscape });
  useViewEntryFocus(ref, view);
  const layer = (
    <div ref={ref} className={css.screenLayer} role="dialog" aria-modal="true" {...data}>
      {children}
      <FirstRunOffline />
    </div>
  );
  return typeof document === "undefined" ? layer : createPortal(layer, document.body);
}
