import { desktopBackgroundAvailable } from "./desktopBackground";
import { isQuickSearchWindow } from "./quickSearchWindow";

/**
 * Whether this page is a Mac or Windows app window's, whose service chooser
 * (components/serviceChooser) is the app's start screen: it names this
 * computer's server, and the app's preferences open over it. The command
 * search's window keeps its search, and a phone's app its pages.
 */
export function appWindowHere(): boolean {
  return desktopBackgroundAvailable() && !isQuickSearchWindow();
}
