import zones from "./zonePoints.json";
import { mercator, unitedStatesCamera, type MapCamera, type MapViewport } from "./mapViewModel";

/** The place window's width over a table cell. */
export const PLACE_PICKER_WIDTH = 240;
/**
 * Its width once its map is made larger (the map's corner button): room to
 * find a street, the window's margins bounding it on a narrow screen.
 */
export const PLACE_PICKER_LARGE_WIDTH = 600;

// A city's scale: about 30 km across a cell's 232px map, its districts in sight.
const ZONE_ZOOM = 10;

const zonePoints: Record<string, readonly number[] | undefined> = zones.points;

/** The device's time zone as the browser names it, or "" where it names none. */
function deviceTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone ?? "";
  } catch {
    return "";
  }
}

/**
 * Where a place's map opens with no point yet: over the city of the device's
 * time zone (the IANA time zone database's, zonePoints.json), which needs no
 * location permission and sends nothing anywhere — a person in Seoul starts
 * at Seoul, not across the Pacific. A zone with no city (UTC) opens on the
 * United States mainland.
 */
export function emptyPlaceCamera(viewport: MapViewport, zone = deviceTimeZone()): MapCamera {
  const point = zonePoints[zone];
  return point && point.length === 2 ? { ...mercator(point[0], point[1]), zoom: ZONE_ZOOM } : unitedStatesCamera(viewport);
}
