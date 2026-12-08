import { useEffect, useId, useRef, useState, type PointerEvent } from "react";
import { createPortal } from "react-dom";
import { databaseStarterLabel as label, type DatabaseStarterTemplate } from "@/lib/databaseStarterCatalog";
import { popoverPlacementStyle, usePopoverPlacement, type PopoverRect } from "@/lib/popoverPlacement";
import { readsRightToLeft } from "@/lib/readingDirection";
import { tipRequest } from "@/lib/tipPlacement";
import { fadeTipOut, useTipPress } from "@/lib/tipTiming";
import tipStyles from "@/components/IconTipButton.module.css";
import { StarterSketch } from "./DatabaseStarterPreview";
import styles from "./DatabaseStarterGallery.module.css";

/**
 * A suggested template's dark tip in the "새 데이터베이스" panel, as Notion's
 * (seen 2026-11-28 in Chrome at 1440, dark, dpr 2, in two tabs, the task
 * tracker's, projects', docs hub's and meeting notes'): while the pointer is
 * on the suggestion's row, a 246px tip stands 6px before the row, centred on
 * it, holding the template's sketch (the add window's card's, in a 230×100
 * box on the template's card colour) over its one line. It comes with no
 * wait — 33 to 44 ms from the pointer coming to its drawing, its drawing
 * alone — moves to the next suggestion as the pointer does, and goes as the
 * pointer leaves for any other row or out of the panel, presses, or a key
 * goes down (a search typed takes the rows away), as the dark tips do
 * (lib/tipTiming.ts). A finger's tap shows none. Its rows lit by the keys
 * show none: Notion's panel offers its AI field there, whose keys light no
 * row, so a lit row's tip was never seen.
 */
export function useStarterTip() {
  const [shown, setShown] = useState<{ template: DatabaseStarterTemplate; anchor: PopoverRect } | null>(null);
  const tipRef = useRef<HTMLDivElement>(null), id = useId();
  const hide = () => { fadeTipOut(tipRef.current, { copy: true }); setShown(null); };
  const row = useRef<HTMLElement | null>(null);
  useTipPress(shown !== null, hide, () => row.current);
  useEffect(() => {
    if (!shown) return;
    const key = () => { fadeTipOut(tipRef.current, { copy: true }); setShown(null); };
    document.addEventListener("keydown", key, true);
    return () => document.removeEventListener("keydown", key, true);
  }, [shown]);
  const place = usePopoverPlacement(tipRef, shown ? () => tipRequest(shown.anchor, readsRightToLeft() ? "right" : "left", 6) : null,
    [shown], undefined, false);
  const rowProps = (template: DatabaseStarterTemplate) => ({
    "aria-describedby": shown?.template.key === template.key ? id : undefined,
    onPointerEnter: (event: PointerEvent<HTMLElement>) => {
      if (event.pointerType === "touch") return;
      row.current = event.currentTarget;
      setShown({ template, anchor: event.currentTarget.getBoundingClientRect() });
    },
    onPointerLeave: hide,
  });
  const tip = shown && typeof document !== "undefined" ? createPortal(
    <div ref={tipRef} id={id} role="tooltip" className={`${tipStyles.tip} ${styles.starterTip}`} data-tone={shown.template.tone}
      data-starter-tip={shown.template.key} style={popoverPlacementStyle(place)}>
      <StarterSketch template={shown.template} />
      <p>{label(shown.template.description)}</p>
    </div>, document.body) : null;
  return { rowProps, tip };
}
