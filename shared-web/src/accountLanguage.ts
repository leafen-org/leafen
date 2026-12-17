// The language the person chose for Leafen, which every service's screens
// speak. A screen starts in the one this browser keeps from the last time it
// read it (languages.ts), else the browser's own; the account's is read as
// the screen opens, whenever its tab comes back, and as another tab of this
// browser keeps a new one — chosen there, or read there — so a tab behind
// others follows a choice at once, as Slack's do; and it is kept for the next
// start. Without it a person who reached a service without the pages app — on
// a new device, in the desktop app's window — read it in the browser's
// language, not the one they chose, while its mail and the apps' questions
// followed the account (2026-12-14: an account set to English, its drive in
// Korean in a Korean browser).
import { cacheLanguagePreference, isSelectableLanguagePreference, languageStorageKey } from "./languages";
import { fetchSignedIn } from "./signedInRequests";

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
        if (controller.signal.aborted || !state?.languageOnboardingCompleted || !isSelectableLanguagePreference(chosen)) return;
        cacheLanguagePreference(userId, chosen!);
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
  return () => {
    controller.abort();
    document.removeEventListener("visibilitychange", back);
    window.removeEventListener("storage", kept);
  };
}
