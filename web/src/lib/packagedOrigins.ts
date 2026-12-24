import { isPackagedClient, isPhoneApp } from "../../../shared-web/src/packagedOrigins";

// Whether this page is the packaged client's own and whether it is the phone
// app's is told in one place for every app and shared part
// (shared-web/src/packagedOrigins.ts); what a computer's app has besides is
// the pages' alone.
export { isPackagedClient, isPhoneApp, PACKAGED_ORIGINS } from "../../../shared-web/src/packagedOrigins";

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
