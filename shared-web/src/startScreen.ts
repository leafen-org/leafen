// The one way a service leads back to the server's start screen — the root,
// where its services are chosen —: a line "시작 화면" in the service's own
// menu, the one that holds its line to the server's management page
// (serverAdministrator.ts), for everyone. A browser's tab alone shows it:
// the Leafen app's window has its own way back to the services in its title
// bar (appWindow.ts), and the phone app draws a service in a frame of its
// own page (packagedOrigins.ts). It goes in the same tab; services link to no other
// service from it. A server with no service beside the pages has no start
// screen to choose from, so the pages show it only where another answers.
import { inAppWindow } from "./appWindow";

/** The server's start screen. */
export const START_SCREEN_PATH = "/";

/**
 * Whether a service's menu shows the start screen's line here. A service
 * beside the pages passes nothing: it answers beside them, so the server has
 * more than one.
 */
export function showsStartScreenLine(servicesBesidePages = true): boolean {
  return servicesBesidePages && !inAppWindow() && window.self === window.top;
}
