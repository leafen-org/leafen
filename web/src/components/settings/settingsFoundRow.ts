import { useEffect, type RefObject } from "react";
import { showInScreen } from "@/lib/scrollStartBeforePaint";
import styles from "./SettingsWindow.module.css";

/**
 * A row picked from the settings search, by the section it is in and its
 * title, then the titles of the rows that draw it, shown while it isn't drawn.
 * One a list names by who made it, two of which may read the same (an app), is
 * picked by its `data-settings-row`.
 */
export type FoundSettingsRow = { section: string; titles: string[]; picked: number };

// A row is lit for a moment.
const LIT_MS = 5000;

/**
 * The row a title names in a section as drawn: its name is a row's or a
 * field's heading (`strong`), or a heading of its own. The row is the
 * heading's line and its control together, unless that line sits among
 * other rows (a field in a form), when it is the line alone.
 */
function settingsRowNamed(content: Element, title: string): HTMLElement | null {
  const wanted = title.trim();
  if (!wanted) return null;
  const keyed = content.querySelector<HTMLElement>(`[data-settings-row="${CSS.escape(wanted)}"]`);
  if (keyed) return keyed;
  // Its words, or its own words beside a mark it holds: a row's badge
  // ("패스키" with "권장됨"), a tab's count ("그룹" with its number) — 2026-12-03:
  // neither was lit as found.
  const ownWords = (element: Element) => [...element.childNodes]
    .filter((node) => node.nodeType === Node.TEXT_NODE).map((node) => node.textContent ?? "").join("").trim();
  const named = (element: Element) => element.textContent?.trim() === wanted || ownWords(element) === wanted;
  const candidates = [...content.querySelectorAll<HTMLElement>("h1, h2, h3, h4, legend, div, span, label, button")];
  // Its own words alone, or failing that the innermost element that holds
  // them with a mark or a field beside them (a card's title by its icon, a
  // field's label around its input). A tab comes before a column of the list
  // it shows that has its name (사람's "그룹").
  const heading = [...content.querySelectorAll("strong")].find(named)
    ?? [...content.querySelectorAll('[role="tab"]')].find(named)
    ?? candidates.find((element) => element.childElementCount === 0 && named(element))
    ?? candidates.filter(named).find((element) => ![...element.children].some(named));
  // A part named only by its label (a tab list, a region) is its own row.
  if (!(heading instanceof HTMLElement)) {
    return [...content.querySelectorAll<HTMLElement>('[role="tablist"][aria-label], [role="region"][aria-label]')]
      .find((element) => element.getAttribute("aria-label")?.trim() === wanted) ?? null;
  }
  // A tab is a row of its own.
  const tab = heading.closest<HTMLElement>('[role="tab"]');
  if (tab) return tab;
  // A row's button named as the search names it is that row.
  const owner = heading.parentElement;
  if (heading.tagName === "BUTTON" && owner && owner !== content && owner.firstElementChild?.querySelector("strong")) return owner;
  const line = heading.tagName === "STRONG" ? heading.parentElement : heading;
  if (!line || line === content) return heading;
  const row = line.parentElement;
  const alone = row && row !== content && row.firstElementChild === line
    && [...row.children].every((child) => child === line || !child.querySelector("strong"));
  return alone ? row : line;
}

/**
 * A row picked from the settings search opens in sight and lit for a moment: a row out of sight comes into it with room above or
 * below, one already in sight stays where it is. It waits
 * for the section's reads to draw the row, and once lit stays in sight while
 * the reads above it draw (2026-12-03: 에이전트's "MCP 서버 URL" went 330px
 * down, out of sight), until the person scrolls or acts.
 */
export function useFoundSettingsRow(panelRef: RefObject<HTMLElement | null>, found: FoundSettingsRow | null, section: string) {
  useEffect(() => {
    const panel = panelRef.current;
    if (!panel || !found || found.section !== section) return undefined;
    let lit: HTMLElement | null = null;
    let unlit = 0;
    const reveal = (last = false) => {
      if (lit) {
        if (lit.isConnected) lit.scrollIntoView({ block: "nearest" });
        return;
      }
      const content = panel.querySelector("[data-settings-content]") ?? panel;
      const index = found.titles.findIndex((title) => settingsRowNamed(content, title));
      const row = index < 0 ? null : settingsRowNamed(content, found.titles[index]);
      if (!row) return;
      const tab = row.getAttribute("role") === "tab";
      // A row on a tab not shown is found by its tab, which is chosen: the
      // row is lit once the tab draws it.
      if (tab && row.getAttribute("aria-selected") !== "true") {
        row.click();
        return;
      }
      // A row the shown tab draws once a read answers (the organization's
      // sign-in rule, 2026-12-02) is waited for; its tab is lit only if it
      // doesn't come.
      if (tab && index > 0 && !last) return;
      // A row in a folded part (에이전트's "MCP 주소와 키") unfolds it, as a tab not shown is chosen.
      const fold = row.closest("details");
      if (fold && !fold.open) fold.open = true;
      row.classList.add(styles.foundRow);
      showInScreen(row, "nearest");
      lit = row;
      unlit = window.setTimeout(() => row.classList.remove(styles.foundRow), LIT_MS);
    };
    const observer = new MutationObserver(() => reveal());
    const events = ["wheel", "touchstart", "keydown", "pointerdown"] as const;
    const stop = () => {
      observer.disconnect();
      window.clearTimeout(timer);
      for (const name of events) panel.removeEventListener(name, stop);
    };
    observer.observe(panel, { childList: true, subtree: true });
    const timer = window.setTimeout(() => { reveal(true); stop(); }, 3000);
    for (const name of events) panel.addEventListener(name, stop, { passive: true });
    reveal();
    return () => {
      stop();
      window.clearTimeout(unlit);
      lit?.classList.remove(styles.foundRow);
    };
  }, [found, panelRef, section]);
}
