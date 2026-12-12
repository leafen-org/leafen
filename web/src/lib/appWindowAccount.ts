import { deviceValue, storeDeviceValue } from "./browserStorage";
import { isPackagedClient } from "./packagedOrigins";

// The desktop and phone apps' window keeps its sign-in with the app, not in
// the page, so as it starts it has none at hand until the app gives it back:
// its first screens ("이 기기에서 리펜을 시작하는 중…", the page's own
// loading words, public/theme-init.js) spoke the device's or the first
// run's language, then the account's once the sign-in came. The window
// keeps the ID of the account it showed last, nothing more of it, and they
// speak that account's language as kept here (i18n languageStorageKey). A
// browser keeps its sign-in in the page and has none of this.

const KEY = "leafen:app-window-account";

/** The account the app's window showed last, "" in a browser or before any. */
export function appWindowAccount(): string {
  return isPackagedClient() ? deviceValue(KEY) ?? "" : "";
}

/** Keeps the account the app's window shows now; none once it shows nobody signed in. */
export function rememberAppWindowAccount(userId: string | undefined): void {
  if (isPackagedClient()) storeDeviceValue(KEY, userId || null);
}
