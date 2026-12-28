import { useEffect } from "react";
import {
  cacheLanguagePreference, i18next, isSelectableLanguagePreference, languageStorageKey, resolvedLanguageForPreference, switchLanguage,
} from "@/i18n";
import type { Session } from "@/types";
import { createAccountLanguageService } from "./accountLanguageService";
import { hearAccountPreferences, onAccountPreferencesChanged } from "./accountPreferencesEvents";
import { reloadWhenAtRest } from "./reloadAtRest";

/**
 * The account's language changed elsewhere — by the person's agent, on
 * another device or in another tab — moves this open page to it, as
 * choosing it in Settings here does: at once in place, kept for the loads
 * after, and then a reload once that takes nothing from the person, for what
 * a page draws only as it starts (2026-11-29: an agent set its person's
 * language to Hebrew, and their open app stayed in Korean until they
 * reloaded it). One the page reads already, this tab's own choice among
 * them, changes nothing. A page out of sight hears nothing of the server's
 * (useWorkspaceChangeFollow.ts), but another tab here keeping a new one, and
 * in the Leafen app's window a service's tab reading one
 * (hearAccountPreferences): its own tab is called in it at once, as the
 * services' are (shared-web accountLanguage.ts), and so are the window's row
 * of tabs and menu bar, which speak what its own page does.
 */
export function useAccountLanguageFollow(session: Session) {
  useEffect(() => {
    const controller = new AbortController();
    let reading = false;
    let again = false;
    const read = async () => {
      if (reading) {
        again = true;
        return;
      }
      reading = true;
      try {
        const state = await createAccountLanguageService(session).read(controller.signal);
        const preference = state.languagePreference;
        if (controller.signal.aborted || !state.languageOnboardingCompleted || !isSelectableLanguagePreference(preference)) return;
        cacheLanguagePreference(session.user.id, preference!);
        const language = resolvedLanguageForPreference(preference!);
        if (language === i18next.resolvedLanguage) return;
        await switchLanguage(language);
        reloadWhenAtRest({ shown: true, why: "account-language" });
      } catch {
        // Unread, the page stays as it is until the next change or load.
      } finally {
        reading = false;
        if (again && !controller.signal.aborted) {
          again = false;
          void read();
        }
      }
    };
    const stop = onAccountPreferencesChanged(() => void read());
    const stopHearing = hearAccountPreferences();
    const key = languageStorageKey(session.user.id);
    const kept = (event: StorageEvent) => { if (event.key === key && event.newValue) void read(); };
    window.addEventListener("storage", kept);
    return () => {
      controller.abort();
      stop();
      stopHearing();
      window.removeEventListener("storage", kept);
    };
  }, [session]);
}
