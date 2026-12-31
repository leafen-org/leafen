import { type MouseEvent, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import type { GraphProperty } from "@/contentGraph";
import { placeAround, placeBeside, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { propertyGiving, type PropertyGiving } from "@/lib/propertyAccess";
import { mouseBringsTips, useTipPress } from "@/lib/tipTiming";
import { PropertyGivesAccessLine, usePropertyGivesAccessWords } from "./PropertyAccessMarks";
import { propertyDescription } from "./propertyDescription";
import styles from "./PropertyDescriptionTip.module.css";
import { ownWords } from "@/lib/textDirection";

const TIP_GAP = 6;

/**
 * A described property's name and description in a dark tip while the
 * pointer is over where it is named: above a table column's head, left of
 * a database page's property. A database page's names every property so,
 * its name alone where it has no description, half a second after the
 * pointer comes.
 * It goes, and its wait with it, as the app's other tips go
 * (lib/tipTiming.ts): off its name or with a press anywhere. A rollup whose
 * rolled-up property changed type names, under its name, what to do about it
 * (`warning`), and one a page rule goes by who has what by it.
 */
export function usePropertyDescriptionTip(
  property: { name: string; type?: GraphProperty["type"]; config?: unknown } & PropertyGiving,
  placement: "above" | "left",
  { nameAlone = false, delay = 0, warning = "" }: { nameAlone?: boolean; delay?: number; warning?: string } = {},
) {
  const description = propertyDescription(property);
  const gives = usePropertyGivesAccessWords({ ...propertyGiving(property), name: property.name, type: property.type ?? "rich_text" });
  const tipped = Boolean(description) || Boolean(warning) || Boolean(gives) || nameAlone;
  const [anchor, setAnchor] = useState<DOMRect | null>(null);
  const [pointed, setPointed] = useState(false);
  const timer = useRef(0), control = useRef<HTMLElement | null>(null);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const show = (event: MouseEvent<HTMLElement>) => {
    if (!mouseBringsTips(event)) return;
    const target = event.currentTarget;
    window.clearTimeout(timer.current);
    control.current = target;
    setPointed(true);
    if (!delay) setAnchor(target.getBoundingClientRect());
    else timer.current = window.setTimeout(() => { if (target.isConnected) setAnchor(target.getBoundingClientRect()); }, delay);
  };
  const hide = () => { window.clearTimeout(timer.current); setPointed(false); setAnchor(null); };
  useTipPress(pointed, hide, () => control.current);
  // The tip reads the name whole, so a name cut short gets no title as well (overflowTitles.ts).
  const handlers = tipped ? { onMouseEnter: show, onMouseLeave: hide, "data-own-tip": "" } : {};
  const tipRef = useRef<HTMLDivElement>(null);
  // Above, or left and level with its middle, where the window has room;
  // else on the other side.
  const place = usePopoverPlacement(tipRef, tipped && anchor ? (size, viewport) => placement === "above"
    ? placeAround(anchor, size, viewport, { prefer: "above", gap: TIP_GAP })
    : placeBeside(anchor, size, viewport, { prefer: "left", gap: TIP_GAP, offsetTop: (anchor.height - size.height) / 2 })
  : null, [anchor, placement], undefined, { kind: "tooltip" });
  const tip = tipped && anchor && typeof document !== "undefined" ? createPortal(
    <div ref={tipRef} className={styles.tip} data-placement={placement} style={popoverPlacementStyle(place)} role="tooltip"
      data-property-description-tip={description ? "" : undefined} data-property-name-tip={description || warning || gives ? undefined : ""}>
      <strong {...ownWords()}>{property.name}</strong>
      {warning ? <span data-property-warning-tip="">{warning}</span> : null}
      {description ? <span>{description}</span> : null}
      <PropertyGivesAccessLine words={gives} />
    </div>,
    document.body,
  ) : null;
  // What the name says of itself beside its words, for who doesn't point at it.
  return { description, said: [warning, description, gives].filter(Boolean).join(" ") || undefined, handlers, tip };
}
