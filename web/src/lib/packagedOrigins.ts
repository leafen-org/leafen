// The origins of the packaged client's own page (Wails' asset server): a
// custom scheme on macOS and iOS, a reserved local host name on Windows and
// Android.
export const PACKAGED_ORIGINS = ["wails://localhost", "http://wails.localhost", "https://wails.localhost"];

/**
 * Whether this page is the packaged client's own — the one mark the web
 * reads for "this is Leafen's own app window" (packagedClient.ts passes it on).
 */
export function isPackagedClient(): boolean {
  return typeof window !== "undefined" && PACKAGED_ORIGINS.includes(window.location.origin);
}

/**
 * Whether this page is Leafen's phone app — an iPhone's, an iPad's or an
 * Android device's — the one mark the web reads for it: the packaged page on
 * such a device (an iPad's names itself a Mac, one that takes touches). The
 * phone app follows its device (its language, its keyboards) and shows
 * nothing that only fits a computer: no install, no keys a phone's keyboard
 * lacks, no "this computer" Leafen runs on. Known as the page starts, so a
 * first screen draws as the phone's at once.
 */
export function isPhoneApp(): boolean {
  if (!isPackagedClient() || typeof navigator === "undefined") return false;
  const agent = navigator.userAgent;
  return /Android|iPhone|iPad|iPod/u.test(agent) || (/Macintosh/u.test(agent) && navigator.maxTouchPoints > 1);
}

/** Whether this page is the desktop app's own, on a computer: packaged, not the phone app. */
export function isComputerApp(): boolean {
  return isPackagedClient() && !isPhoneApp();
}

/**
 * Whether this page is the Mac or Windows app's window, which opens the
 * server's services in itself beside its start screen, its title bar naming
 * the one shown (desktop/service_window.go): the start
 * screen is at its root and the pages at their own addresses, as in a
 * browser's tab. The command search's window (quickSearchWindow.ts marks it)
 * shows its search alone.
 */
export function servicesInAppWindow(): boolean {
  return isComputerApp() && document.documentElement.dataset.quickSearchWindow === undefined;
}
