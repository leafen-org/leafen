import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { initI18n } from "@/i18n";
import { serviceIconUrl } from "../../../../shared-web/src/serviceIcons";
import { asksBeforeClosing, NO_TAB_STATE, type TabState } from "../../../../shared-web/src/tabState";
import { keepTabs, restoreTabs } from "@/lib/windowTabs/kept";
import { openAddress, type OpenFrom } from "@/lib/windowTabs/opening";
import { isStartTab, openPlace, shownTab, showTab, START_PLACE, tabSays, type WindowTab, type WindowTabs } from "@/lib/windowTabs/tabs";
import { TabStrip, type WindowButtons } from "./TabStrip";
import { useTrialOverlays } from "./trialOverlays";
import css from "./trial.module.css";
import "@/app/typography.css";
import "@/app/globals.css";
import "@/app/grounds.css";
import "@/app/contrast.css";

// The app window's tabs tried by themselves, without the app: `npm run dev`
// in web/ and /window-tabs-trial.html. The places are made up, and the buttons
// under the row say what a page would. The build doesn't take this page.

const KEPT = "leafen:window-tabs-trial";
const places: { name: string; address: string; icon: string }[] = [
  { name: "Projects", address: "https://leafen.test/p/projects", icon: serviceIconUrl("pages", 48) },
  { name: "Meeting notes", address: "https://leafen.test/p/meeting-notes", icon: serviceIconUrl("pages", 48) },
  { name: "launch-spring", address: "https://leafen.test/messenger/client/T1/C1", icon: serviceIconUrl("messenger", 48) },
  { name: "My Drive", address: "https://leafen.test/drive/my-drive", icon: serviceIconUrl("drive", 48) },
  { name: "2027 budget", address: "https://leafen.test/office/spreadsheets/d/budget/edit", icon: serviceIconUrl("office", 48) },
  { name: "An installed app", address: "https://leafen.test/a/installed/", icon: "/favicon.ico" },
];

function started(): WindowTabs {
  try {
    return restoreTabs(JSON.parse(localStorage.getItem(KEPT) ?? "null"));
  } catch {
    return restoreTabs(null);
  }
}

function Page({ tab, open, say }: { tab: WindowTab; open(place: typeof places[number], again: boolean): void; say(state: TabState): void }) {
  const { state } = tab;
  const put = (changed: Partial<TabState>) => say({ ...state, ...changed });
  return (
    <main className={css.page}>
      <h1>{isStartTab(tab) ? "Start screen" : tab.name}</h1>
      <div className={css.places}>
        {places.map((place) => <button key={place.address} type="button" onClick={(event) => open(place, event.metaKey || event.ctrlKey)}><img src={place.icon} alt="" />{place.name}</button>)}
      </div>
      {isStartTab(tab) ? null : (
        <div className={css.says}>
          <button type="button" onClick={() => put({ unread: state.unread ? 0 : 3 })}>unread</button>
          <button type="button" onClick={() => put({ saving: !state.saving })}>saving</button>
          <button type="button" onClick={() => put({ callSince: state.callSince ? 0 : Date.now() - 252_000 })}>call</button>
          <button type="button" onClick={() => put({ uploading: !state.uploading })}>upload</button>
          <code>{tab.address} · asks: {asksBeforeClosing(state) ?? "nothing"}</code>
        </div>
      )}
      <textarea placeholder="Typed here" />
    </main>
  );
}

function Trial() {
  const [tabs, setTabs] = useState(started);
  const [buttons, setButtons] = useState<WindowButtons>("start");
  const [offline, setOffline] = useState(false);
  const [said, setSaid] = useState("");
  useEffect(() => localStorage.setItem(KEPT, JSON.stringify(keepTabs(tabs))), [tabs]);
  const tab = shownTab(tabs);
  const [overlays, over] = useTrialOverlays(tabs, (id) => setTabs((now) => showTab(now, id)));
  const many = () => setTabs((now) => Array.from({ length: 18 }, (_, n) => n).reduce((all, n) => {
    const place = places[n % places.length];
    return openPlace(all, `${place.address}-${all.tabs.length}`, { name: `${place.name} ${all.tabs.length}`, icon: place.icon });
  }, now));
  // Opened as a link in the tab's page, as a notice, or once more on purpose: opening.ts says where each goes.
  const open = (address: string, from: OpenFrom, known: { name?: string; icon?: string } = {}, again = false) => {
    const opening = openAddress(tabs, address, { from, again, servers: ["https://leafen.test"], here: tab.address === START_PLACE ? "https://leafen.test/" : tab.address, ...known });
    setSaid(`${address} → ${opening.goes}`);
    if (opening.tabs !== tabs) setTabs(opening.tabs);
  };
  return (
    <div className={css.window}>
      <TabStrip tabs={tabs} change={setTabs} openOnWeb={(one) => console.info("on the web:", one.address)} buttons={buttons}
        keys={buttons === "start" ? { close: "⌘W", reopen: "⇧⌃⌘T" } : {}} offline={offline} overlays={overlays} />
      {over}
      <Page key={tab.id} tab={tab} open={({ address, name, icon }, again) => open(address, "tab", { name, icon }, again)} say={(state) => setTabs(tabSays(tabs, tab.id, { state }))} />
      <footer className={css.foot}>
        <button type="button" onClick={() => open(places[2].address, "app", { name: places[2].name, icon: places[2].icon })}>a notice: launch-spring</button>
        <button type="button" onClick={() => open("https://example.com/", "tab")}>a site outside</button>
        <button type="button" onClick={() => open("/auth/oidc/start", "tab")}>a sign-in elsewhere</button>
        <code>{said}</code>
        <button type="button" onClick={() => setButtons(buttons === "start" ? "end" : "start")}>window buttons: {buttons}</button>
        <button type="button" onClick={() => document.documentElement.setAttribute("data-theme", document.documentElement.dataset.theme === "dark" ? "light" : "dark")}>light or dark</button>
        <button type="button" onClick={many}>18 more</button>
        <button type="button" onClick={() => setOffline(!offline)}>offline</button>
        <button type="button" onClick={() => setTabs(tabs.tabs.reduce((all, one) => tabSays(all, one.id, { state: NO_TAB_STATE }), tabs))}>nothing said</button>
      </footer>
    </div>
  );
}

const root = document.getElementById("root");
if (root) void initI18n().then(() => createRoot(root).render(<StrictMode><Trial /></StrictMode>));
