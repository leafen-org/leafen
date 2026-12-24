// The words the server's lines are said in on these screens (shared-web
// askedWords.ts), fetched with the first screen that shows one.
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { readAskedWords, type AskedWords } from "../../../shared-web/src/askedWords";

/** The words in the screen's language, null until they are read: a line reads as the server's sentence then. */
export function useAskedWords(): AskedWords | null {
  const { i18n } = useTranslation();
  const language = i18n.language;
  const [words, setWords] = useState<AskedWords | null>(null);
  useEffect(() => {
    let live = true;
    void readAskedWords(language).then((read) => { if (live) setWords(read); });
    return () => { live = false; };
  }, [language]);
  return words?.language === language ? words : null;
}
