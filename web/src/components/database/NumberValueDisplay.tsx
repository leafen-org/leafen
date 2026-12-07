import { useContext, type CSSProperties } from "react";
import type { GraphProperty } from "@/contentGraph";
import { formatNumberValue, numberDisplayForProperty, numberDisplayFraction } from "./numberFormat";
import { NumberCardStyleContext } from "./pageLayoutCardStyle";
import styles from "./NumberValueDisplay.module.css";

// A ring on a 14 unit square: its track 2 thick round a line of radius 6, or 3 thick round one of 5.5 in a large
// layout card, the line filling clockwise from the top, as Notion's (seen 2026-12-06 at 1440 dpr 2: a table cell and
// a small card 2, a large card 3, on the page and in the builder alike, each line turned a quarter back).
const RINGS = {
  thin: { radius: 6, width: 2, track: "M 7 0 A 7 7 0 1 1 7 14 A 7 7 0 1 1 7 0 M 7 2 A 5 5 0 1 0 7 12 A 5 5 0 1 0 7 2 Z" },
  thick: { radius: 5.5, width: 3, track: "M 7 0 A 7 7 0 1 1 7 14 A 7 7 0 1 1 7 0 M 7 3 A 4 4 0 1 0 7 11 A 4 4 0 1 0 7 3 Z" },
};

/**
 * A number property's value as the property shows it, as Notion's table
 * does (seen 2026-09-30): the number alone; the number with a bar filling the
 * rest of the cell to its share of "divide by"; or the number with a small
 * ring at the end. The bar and ring take the property's color.
 */
export function NumberValueDisplay({ value, property }: {
  value: unknown;
  property: Pick<GraphProperty, "config">;
}) {
  const display = numberDisplayForProperty(property);
  const ring = RINGS[useContext(NumberCardStyleContext) === "large" ? "thick" : "thin"];
  const ringLength = 2 * Math.PI * ring.radius;
  const text = formatNumberValue(value, display.format, display.decimals);
  if (display.kind === "number") return <span data-number-text>{text}</span>;
  const empty = value == null || value === "";
  const fraction = numberDisplayFraction(value, display.divideBy);
  const color = { "--number-display-color": `var(--c-accent-${display.color})` } as CSSProperties;
  return (
    <span className={styles.display} data-number-display={display.kind} style={color}>
      {display.showValue && <span className={styles.value}>{text}</span>}
      {!empty && display.kind === "bar" && (
        <span className={styles.bar} role="presentation">
          <span className={styles.barFill} style={{ width: `${fraction * 100}%` }} />
        </span>
      )}
      {!empty && display.kind === "ring" && (
        <svg className={styles.ring} width={21} height={21} viewBox="0 0 14 14" aria-hidden="true">
          <path className={styles.ringTrack} d={ring.track} />
          <circle className={styles.ringFill} cx={7} cy={7} r={ring.radius} fill="none" strokeWidth={ring.width} strokeLinecap="round"
            strokeDasharray={ringLength} strokeDashoffset={ringLength * (1 - fraction)} transform="rotate(-90 7 7)" />
        </svg>
      )}
    </span>
  );
}
