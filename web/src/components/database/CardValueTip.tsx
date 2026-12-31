import { useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { placeAround, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { mouseBringsTips, useTipPress } from "@/lib/tipTiming";
import type { DbProperty } from "@/lib/types";
import { PropertyGivesAccessLine, usePropertyGivesAccessWords } from "./PropertyAccessMarks";
import styles from "./PropertyDescriptionTip.module.css";

/**
 * A card's value, the property's name in a tip under it while the pointer is
 * on it, and who has what by it where a page rule goes by it. It takes no room
 * of its own. The value's editor open over it (CardValueEditorHost), it shows
 * none: the pointer on the editor isn't on the value. It goes as the app's
 * other tips go (lib/tipTiming.ts): off the value or with a press anywhere.
 */
export function CardValueTip({ property, children }: { property: Pick<DbProperty, "name" | "type" | "givesAccess" | "givesAccessWaits">; children: ReactNode }) {
  const { name } = property, gives = usePropertyGivesAccessWords(property);
  const [anchor, setAnchor] = useState<DOMRect | null>(null);
  const tipRef = useRef<HTMLDivElement>(null), own = useRef<HTMLSpanElement>(null);
  useTipPress(anchor !== null, () => setAnchor(null), () => own.current);
  const place = usePopoverPlacement(tipRef, anchor ? (size, viewport) => placeAround(anchor, size, viewport, { gap: 4 }) : null, [anchor],
    undefined, { kind: "tooltip" });
  return (
    <span ref={own} style={{ display: "contents" }} onMouseEnter={(event) => {
      if (!event.currentTarget.contains(event.target as Node) || !mouseBringsTips(event)) return;
      const value = event.currentTarget.firstElementChild;
      if (value && name.trim()) setAnchor(value.getBoundingClientRect());
    }} onMouseLeave={() => setAnchor(null)}>
      {children}
      {anchor ? createPortal(
        <div ref={tipRef} className={styles.tip} style={popoverPlacementStyle(place)} role="tooltip" data-card-value-tip><strong>{name}</strong>
          <PropertyGivesAccessLine words={gives} /></div>,
        document.body,
      ) : null}
    </span>
  );
}
