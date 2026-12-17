// The office speaks the language the person chose for Leafen
// (shared-web accountLanguage.ts), as the drive does.
import { useEffect, useState } from "react";
import { followAccountLanguage } from "@leafen/shared-web/accountLanguage";
import { currentLanguagePreference, resolvedLanguageForPreference } from "@leafen/shared-web/languages";

/** The screens' language for the person, following the account's choice. */
export function useAccountLanguage(userId: string): string {
  const [preference, setPreference] = useState(() => currentLanguagePreference(userId));
  useEffect(() => {
    setPreference(currentLanguagePreference(userId));
    return followAccountLanguage(userId, setPreference);
  }, [userId]);
  return resolvedLanguageForPreference(preference);
}
