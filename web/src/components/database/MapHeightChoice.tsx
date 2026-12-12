"use client";

import { chartHeightPixels } from "./chartViewModel";
import layoutStyles from "./databaseSheet";
import { databaseViewLabels } from "./databaseViewLabels";
import { MenuSelect } from "./MenuSelect";

export const MAP_HEIGHTS = ["small", "medium", "large", "extra_large"] as const;
export type MapHeight = (typeof MAP_HEIGHTS)[number];

/**
 * A map view's height: the one chosen, else the one a new map starts at —
 * large on its database's own page, medium in a page's text.
 */
export function mapHeightOf(value: unknown, ownPage: boolean): MapHeight {
  return MAP_HEIGHTS.find((height) => height === value) ?? (ownPage ? "large" : "medium");
}

/** How high a map draws at each height, the steps a chart's heights take: 300, 400, 600 and 800. */
export function mapHeightPixels(height: MapHeight) {
  return chartHeightPixels(height);
}

export function mapHeightLabel(height: MapHeight) {
  const labels = databaseViewLabels();
  return height === "small" ? labels.small : height === "large" ? labels.large
    : height === "extra_large" ? labels.extraLarge : labels.mapHeightMedium;
}

/**
 * A map's "높이" row in its settings: the chosen height and a chevron, its
 * four heights opening in a short list right under the row at its end.
 */
export function MapHeightChoice({ value, disabled, onChange }: {
  value: MapHeight; disabled: boolean; onChange(height: MapHeight): void;
}) {
  const label = databaseViewLabels().mapHeight;
  return (
    <label className={`${layoutStyles.layoutRow} ${layoutStyles.layoutChoiceRow}`} data-view-setting="mapHeight" data-map-height-choices>
      <span>{label}</span>
      <MenuSelect ariaLabel={label} rowChoice className={layoutStyles.layoutChoice} buttonClassName={layoutStyles.layoutChoiceButton}
        value={value} options={MAP_HEIGHTS.map((height) => ({ value: height, label: mapHeightLabel(height) }))}
        onChange={(height) => onChange(mapHeightOf(height, false))} disabled={disabled} />
    </label>
  );
}
