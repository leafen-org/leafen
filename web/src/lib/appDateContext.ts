import { i18next } from "@/i18n";
import { displayPreferences } from "./displayPreferences";

/**
 * The person's date format (Settings › Preferences) and Leafen's words for
 * days near today in their language, which every app's context carries
 * (context.dateFormat, context.dateWords): an app writes a day as the person
 * writes days, as Leafen's own screens do. "{{weekday}}" stays in the words
 * for the weekday's name.
 */
export function appDateContext() {
  const word = (key: string) => String(i18next.t(`dateUtils:relative.${key}`, { weekday: "{{weekday}}", copied: true }));
  return {
    dateFormat: displayPreferences().dateMentionFormat,
    dateWords: { today: word("today"), yesterday: word("yesterday"), tomorrow: word("tomorrow"),
      nextWeekday: word("nextWeekday"), lastWeekday: word("lastWeekday") },
  };
}
