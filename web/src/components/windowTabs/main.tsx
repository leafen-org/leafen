import { StrictMode, type ComponentType } from "react";
import { createRoot } from "react-dom/client";
import i18next from "i18next";
import { initReactI18next } from "react-i18next";
import { currentLanguagePreference, documentDirectionForLanguage, resolvedLanguageForPreference } from "@/i18n/languages";
import { appWindowAccount } from "@/lib/appWindowAccount";
import { followContrastChanges, applyContrast, getContrastPref } from "@/lib/contrast";
import { keepPlaceInUse } from "@/lib/placeInUse";
import { activeProfileId } from "@/lib/profileRegistry";
import { applyTheme, followThemeChanges, getThemePref } from "@/lib/theme";
import { windowRow } from "@/lib/windowTabs/row";
import { windowSide, type WindowSide } from "@/lib/windowTabs/windowSide";
import { givePressesHeldBack } from "@/lib/windowTabs/pressHeldBack";
import { isServicePlace } from "../../../../shared-web/src/commonSignIn";
import { AllTabsWindow } from "./AllTabsWindow";
import { FailedTab } from "./FailedTab";
import { WindowTabs } from "./WindowTabs";
import "@/app/typography.css";
import "@/app/globals.css";
import "@/app/grounds.css";
import "@/app/contrast.css";
import { appOf, isEntrance, shownAtHome } from "@/lib/windowTabs/apps";

// The row of tabs across the top of the app's window, a small page of its own
// (desktop/window_tabs.go): it is there as the window opens and stays while
// the page under it loads again, so it takes nothing of the pages' code but
// its words, its look and what it reads of their storage. Built by itself
// (vite.windowTabs.config.ts).

applyTheme(getThemePref());
followThemeChanges();
applyContrast(getContrastPref());
followContrastChanges();
// The press after one that moved the window is heard as a press (pressHeldBack.ts).
givePressesHeldBack();

type Words = { default: Record<string, unknown> };
const words = import.meta.glob<Words>("../../locales/*/windowTabs.json");
const loaded = new Map<string, Promise<unknown>>();

/** Reads the row's words in a language, English where it has none yet. */
function read(language: string): Promise<unknown> {
  const load = words[`../../locales/${language}/windowTabs.json`];
  const known = loaded.get(language);
  if (known || !load) return known ?? Promise.resolve();
  const reading = load().then((file) => i18next.addResourceBundle(language, "windowTabs", file.default));
  loaded.set(language, reading);
  return reading;
}

/** Speaks the language the pages do, for the account the window is on. */
async function speak(): Promise<void> {
  const language = resolvedLanguageForPreference(currentLanguagePreference(appWindowAccount()));
  await Promise.all([read("en"), read(language)]);
  if (i18next.language !== language) await i18next.changeLanguage(language);
  document.documentElement.lang = language;
  document.documentElement.dir = documentDirectionForLanguage(language);
}

// The same page is the small window of every tab (window_tabs_all.go), and what a tab shows whose server doesn't answer
// (window_tab_hears.go tabFailed).
const APART: Record<string, ComponentType<{ side: WindowSide }> | undefined> = { "?all": AllTabsWindow, "?failed": FailedTab };

async function start(root: HTMLElement) {
  await i18next.use(initReactI18next).init({ lng: "en", fallbackLng: "en", ns: ["windowTabs"], defaultNS: "windowTabs", resources: {}, interpolation: { escapeValue: false } });
  const Apart = APART[window.location.search];
  if (Apart) {
    await speak();
    window.addEventListener("storage", () => void speak());
    createRoot(root).render(<StrictMode><Apart side={windowSide} /></StrictMode>);
    return;
  }
  const [said] = await Promise.all([windowSide.start(), speak()]);
  window.addEventListener("storage", () => void speak());
  const row = windowRow(windowSide, said, { isService: (address) => isServicePlace(new URL(address).pathname), active: () => activeProfileId(), appOf, isEntrance, shownAtHome });
  // Where the person is, for the command search's window (lib/placeInUse.ts): kept as a tab is shown, as its page goes to
  // another account or workspace, and as the server the window is on changes, which its storage tells. Kept as it changes
  // alone: a page on its way to another account has said so ahead of the row (lib/windowTab.ts goesToPlace).
  let kept = "";
  const keepPlace = () => {
    const place = row.inUse(), now = JSON.stringify(place);
    if (now !== kept && place.user) keepPlaceInUse(place);
    kept = now;
  };
  row.follow(keepPlace);
  window.addEventListener("storage", keepPlace);
  createRoot(root).render(<StrictMode><WindowTabs row={row} start={said} side={windowSide} /></StrictMode>);
}

const root = document.getElementById("root");
if (root) void start(root);
