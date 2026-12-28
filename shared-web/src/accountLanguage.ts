// The language the person chose for Leafen, which every service's screens
// speak. A screen starts in the one this browser keeps from the last time it
// read it (languages.ts), else the browser's own; the account's is read as
// the screen opens, whenever its tab comes back, as the server says it was
// saved anywhere (openOnServer.ts), and as another tab of this
// browser keeps a new one — chosen there, or read there — so a tab behind
// others follows a choice at once; and it is kept for the next start. In the
// Leafen app's window the pages are the app's own, and their storage is none
// of this address's: the app tells each tab that they speak another language
// (CHOSEN_IN_APP_EVENT), and hears of each tab the one it read last
// (ACCOUNT_LANGUAGE_MARK). Without
// it a person who reached a service without the pages app — on a new device, in
// the desktop app's window — read it in the browser's language, not the one
// they chose, while its mail and the apps' questions followed the account
// (2026-12-14: an account set to English, its drive in Korean in a Korean
// browser).
import { cacheLanguagePreference, isSelectableLanguagePreference, keepNoLanguageChosen, languageStorageKey } from "./languages";
import { hearServer } from "./openOnServer";
import { fetchSignedIn } from "./signedInRequests";

/** The app's window says to a tab that a language was chosen in the app's own pages (desktop/window_tabs_language.go). */
const CHOSEN_IN_APP_EVENT = "leafen:language-chosen";
/**
 * On the page's root, the language it read last as the account's, for the app's window (desktop/window_tabs_language.go):
 * a language picked is spoken at once, and the account's only once the server has it.
 */
const ACCOUNT_LANGUAGE_MARK = "data-leafen-account-language";

type AccountLanguage = { languagePreference?: string; languageOnboardingCompleted?: boolean };

/**
 * Follows the person's chosen language: `chose` hears the preference once it
 * is read and kept, and again when it changed meanwhile. Answers the way to
 * stop following.
 */
export function followAccountLanguage(userId: string, chose: (preference: string) => void): () => void {
  if (!userId) return () => undefined;
  const controller = new AbortController();
  const read = () => {
    void fetchSignedIn("/api/leafen/v1/account/language", { signal: controller.signal })
      .then((response) => (response.ok ? (response.json() as Promise<AccountLanguage>) : null))
      .then((state) => {
        const chosen = state?.languagePreference;
        if (controller.signal.aborted || !state) return;
        if (!state.languageOnboardingCompleted || !isSelectableLanguagePreference(chosen)) return keepNoLanguageChosen(userId);
        cacheLanguagePreference(userId, chosen!);
        document.documentElement.setAttribute(ACCOUNT_LANGUAGE_MARK, chosen!);
        chose(chosen!);
      })
      // Unread, the screens stay in the language they speak.
      .catch(() => undefined);
  };
  read();
  const back = () => document.visibilityState === "visible" && read();
  document.addEventListener("visibilitychange", back);
  // Another tab kept a language other than the one kept before.
  const key = languageStorageKey(userId);
  const kept = (event: StorageEvent) => event.key === key && event.newValue && read();
  window.addEventListener("storage", kept);
  window.addEventListener(CHOSEN_IN_APP_EVENT, read);
  // The page's own first opening, and its coming back into view, read it already.
  const stopHearing = hearServer("account", (why) => { if (why === "changed") read(); });
  return () => {
    controller.abort();
    stopHearing();
    document.removeEventListener("visibilitychange", back);
    window.removeEventListener("storage", kept);
    window.removeEventListener(CHOSEN_IN_APP_EVENT, read);
  };
}
