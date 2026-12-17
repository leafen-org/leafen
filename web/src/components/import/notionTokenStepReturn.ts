import type { NotionImportArrival } from "./useNotionImportController";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";

/**
 * The way back to Notion's token step. "Notion 토큰 만들기" opens Notion's
 * token page in a new tab, but a browser that opens every page in the same
 * tab — the Claude app's own —
 * puts it in this one, and the Back that brought the person to Leafen again
 * found the import window gone (a fresh load at the page behind it). So as
 * the link is pressed, this tab's own entry takes the token step's address —
 * the one an agent's link opens the window by (settingsWindowModel's
 * `?source=notion&via=…`), with the page behind it as `from` — and coming
 * back by Back, or by that entry again, opens the window at the same step
 * the same way. A tab that stayed, the page opened beside it, takes its own
 * address back as soon as the person is in it again.
 */
export function keepNotionTokenStepOnTheWayBack(arrival: Exclude<NotionImportArrival, "">): void {
  if (typeof window === "undefined") return;
  const behind = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  const step = pagesAddress(`/settings/import?source=notion&via=${arrival}&from=${encodeURIComponent(behind)}`);
  try {
    window.history.replaceState(window.history.state, "", step);
  } catch {
    return;
  }
  const stop = () => {
    document.removeEventListener("visibilitychange", seen);
    window.removeEventListener("pageshow", back);
    window.removeEventListener("pointerdown", back, true);
    window.removeEventListener("keydown", back, true);
  };
  // Back in this tab while it stayed: its address is its own again, its state as it was.
  const back = () => {
    stop();
    if (`${window.location.pathname}${window.location.search}` !== step) return;
    try {
      window.history.replaceState(window.history.state, "", behind);
    } catch {
      // The step's address stays: it opens the same window on a reload.
    }
  };
  const seen = () => {
    if (document.visibilityState === "visible") back();
  };
  // Armed after this press, so that only a later one, or the tab shown again, counts.
  window.setTimeout(() => {
    document.addEventListener("visibilitychange", seen);
    window.addEventListener("pageshow", back);
    window.addEventListener("pointerdown", back, true);
    window.addEventListener("keydown", back, true);
  }, 0);
}
