// What the reader keeps of a list's views: the view it opens on for them, where
// they set one ("기본 보기로 설정 › 본인용") — else the list's ("다른
// 사용자용"), else its first — and the views they pinned over the rest ("이
// 보기 고정"), kept among their preferences as "list:view". And the view a link
// to it asked for, which its list shows as it opens.
import { broadcast } from "../liveBus";
import { setMyPref, useMyPref } from "../myPrefs";
import type { View } from "./model";

const DEFAULTS = "list_default_views", PINNED = "list_pinned_views";
const all = (kept: string) => kept.split(",").filter(Boolean);
const of = (kept: string, list: string) => all(kept).filter((one) => one.startsWith(`${list}:`)).map((one) => one.slice(list.length + 1));

/** The views set as a default, the reader's and the list's; "" where none was. */
export type Defaults = { mine: string; list: string };

export function useDefaultViews(list: string, views: View[]): Defaults & { opening: View | undefined; set: (view: string) => Promise<boolean> } {
  const kept = useMyPref(DEFAULTS);
  const shared = views.find((one) => one.is_default_view);
  const own = views.find((one) => one.id === of(kept, list)[0]);
  return {
    mine: own?.id ?? "",
    list: shared?.id ?? "",
    opening: own ?? shared ?? views[0],
    set: (view) => setMyPref(DEFAULTS, [...all(kept).filter((one) => !one.startsWith(`${list}:`)), `${list}:${view}`].join(",")),
  };
}

/** The views of a list the reader pinned, in the order they were, and pinning one or not. */
export function usePinnedViews(list: string): { pinned: string[]; pin: (view: string, on: boolean) => Promise<boolean> } {
  const kept = useMyPref(PINNED);
  return {
    pinned: of(kept, list),
    pin: (view, on) => setMyPref(PINNED, [...all(kept).filter((one) => one !== `${list}:${view}`), ...(on ? [`${list}:${view}`] : [])].join(",")),
  };
}

const asked = new Map<string, string>();

/** Says which view a link to a list named: shown as the list opens, or at once where it is open. */
export function askView(list: string, view: string): void {
  asked.set(list, view);
  broadcast({ type: "show_list_view", list, view });
}

/** The view a list was asked to show, once. */
export function takeAskedView(list: string): string {
  const view = asked.get(list) ?? "";
  asked.delete(list);
  return view;
}
