import { NATIVE_ICONS } from "@/nativeIconCatalog.generated";
import groups from "./nativeIconGroups.json";

/** The built-in icons tab's groups, in Notion's order. */
export const NATIVE_ICON_GROUPS = ["people", "nature", "food", "activity", "travel", "objects", "shapes", "symbols"] as const;
export type NativeIconGroup = (typeof NATIVE_ICON_GROUPS)[number];

/**
 * The built-in icons under their groups, in the order Notion's icons tab
 * lists them (read 2026-12-06 from Notion's picker in Chrome at 1440 and on
 * the A90's Chrome at 411: "사용자", "동물과 자연", "음식과 음료", "활동",
 * "여행과 장소", "사물", "화살표와 도형", "기호와 컨트롤", every one of the
 * catalog's icons in one of them). An icon the catalog gains that no group
 * names yet goes at the end of the last, so it is offered still.
 */
export const nativeIconsByGroup: readonly { key: NativeIconGroup; names: readonly string[] }[] = (() => {
  const known = new Set(NATIVE_ICONS.map(([name]) => name));
  const listed = NATIVE_ICON_GROUPS.map((key) => ({ key, names: (groups[key] as string[]).filter((name) => known.has(name)) }));
  const placed = new Set(listed.flatMap(({ names }) => names));
  const rest = NATIVE_ICONS.map(([name]) => name).filter((name) => !placed.has(name));
  if (rest.length) listed[listed.length - 1] = { ...listed[listed.length - 1], names: [...listed[listed.length - 1].names, ...rest] };
  return listed;
})();

/** Every built-in icon in its group's order. */
export const nativeIconsInGroupOrder: readonly string[] = nativeIconsByGroup.flatMap(({ names }) => names);
