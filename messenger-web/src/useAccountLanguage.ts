// The messenger speaks the language the person chose for Leafen
// (shared-web accountLanguage.ts): it starts in the one this browser kept,
// reads the account's as it opens, whenever its tab comes back and as
// another tab keeps a new one, and turns to it — its words, the page's
// language and the installed app's name.
import { useEffect, useRef, useState } from "react";
import { followAccountLanguage } from "@leafen/shared-web/accountLanguage";
import { resolvedLanguageForPreference } from "@leafen/shared-web/languages";
import { turnPage } from "@leafen/shared-web/readingSides";

import { useLive } from "./liveBus";
import { messengerLanguage, messengerLanguageOf, readWords } from "./words";

/** The messenger's language for the person, following the account's choice. */
export function useAccountLanguage(userId: string): string {
  const [language, setLanguage] = useState(() => messengerLanguage(userId));
  // Spoken once its words are here, the one chosen last where two are on their way.
  const chosen = useRef(language);
  const speak = useRef((preference: string) => {
    const next = messengerLanguageOf(resolvedLanguageForPreference(preference));
    chosen.current = next;
    void readWords(next).then((read) => read && chosen.current === next && setLanguage(next));
  }).current;
  useEffect(() => followAccountLanguage(userId, speak), [userId, speak]);
  // Chosen in the preferences: spoken at once.
  useLive((event) => {
    if (event.type === "language_chosen") speak(String(event.preference));
  });
  // The page's language, the way it reads (from the right in Arabic) and the
  // installed app's name as the phone apps' (ko "리펜 메신저", short "메신저";
  // otherwise "Leafen Messenger", "Messenger" — vite.config.ts makes both manifests).
  useEffect(() => turnPage(language), [language]);
  return language;
}
