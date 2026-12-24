import { useTranslation } from "react-i18next";
import type { UndoHoldPlace, UndoHoldSplit } from "@/undoHoldApi";
import { undoPartWords, undoPlaceName, undoPlaceSaid } from "@/lib/undoSplitWords";
import styles from "./PageSplitBand.module.css";

// Where a held way back's data stays split, in words: what is back where the
// move came from and what is still where it went, side by side — for the
// server's administrators before they choose (AdministratorHeldUndos) and
// for whoever opens a page one let go, or given up, left split (PageSplitBand).

/** A place by its name (undoPlaceName). */
export function useUndoPlaceName() {
  const { t } = useTranslation("topBar");
  return (place: UndoHoldPlace) => undoPlaceName(t, place);
}

/**
 * Both sides of a split, a line each; a side with nothing on it isn't said.
 * Blocks still on the page they went to stand last on it.
 */
export function UndoSplitSides({ split }: { split: UndoHoldSplit }) {
  const { t } = useTranslation("topBar");
  const sides = [
    { at: split.back, parts: split.backParts, side: "back" },
    { at: split.away, parts: split.awayParts, side: "away" },
  ].filter((side) => side.parts.length > 0);
  const last = (side: { side: string; at: UndoHoldPlace }) => side.side === "away" && side.at.kind === "page" && !split.copy;
  return (
    <span className={styles.sides}>
      {sides.map((side) => (
        <span key={side.side} className={styles.side} data-undo-split-side={side.side}>
          {t(last(side) ? "splitBand.sideLast" : "splitBand.side", { ...undoPlaceSaid(t, side.at), parts: undoPartWords(t, side.parts) })}
        </span>
      ))}
    </span>
  );
}
