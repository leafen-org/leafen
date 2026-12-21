import { appOf } from "./apps";
import { isStartTab, type WindowTab } from "./tabs";

/** The app a tab is of, on its server; "" for a start screen. */
const placeOf = (tab: WindowTab) => (isStartTab(tab) ? "" : new URL(tab.address).origin + appOf(tab.address));

const plain = (words: string) => words.normalize("NFC").toLocaleLowerCase().trim();

/**
 * The open tabs whose name holds the words, an app's of one server together in
 * the order the row first shows that app.
 */
export function tabsByApp(tabs: readonly WindowTab[], words: string, startName: string): WindowTab[] {
  const asked = plain(words);
  const groups = new Map<string, WindowTab[]>();
  for (const tab of tabs) {
    if (asked && !plain(isStartTab(tab) ? startName : tab.name).includes(asked)) continue;
    const app = placeOf(tab), group = groups.get(app);
    if (group) group.push(tab);
    else groups.set(app, [tab]);
  }
  return [...groups.values()].flat();
}
