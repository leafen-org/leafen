import { isPackagedClient } from "./packagedOrigins";

/**
 * Opens a page outside Leafen in the device's browser. The app hands it to
 * the system (desktop/local_browser.go's OpenOutside): a phone's window opens
 * no window of its own, and the runtime's browser call opens nothing there.
 * A browser's page opens it in a new tab, as an older app does when it can't.
 */
export async function openOutsidePage(address: string): Promise<void> {
  if (isPackagedClient()) {
    try {
      const { Call } = await import("@wailsio/runtime");
      await Call.ByName("main.LocalBrowser.OpenOutside", address);
      return;
    } catch {
      // An app before OpenOutside: the page's own way below.
    }
  }
  window.open(address, "_blank", "noopener,noreferrer");
}
