// The words a new version is said in on every app's screens (newVersion.ts):
// the documents' own — their notice of a new build, its Refresh, and the
// press that puts it away (web/src/locales/<language>/serviceWorker.json,
// toastStack.json) — in this folder's bundles, English the source every
// other language follows.
import { languageRead, wordsFrom } from "./sharedWords";
import en from "./locales/en/newVersion.json";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/newVersion.json", { eager: true }), en);

/** The notice, its press, and the press that puts it away, in a language (the person's, as this browser last read it, by default). */
export function newVersionWords(language?: string): typeof en {
  const word = wordsIn(languageRead(language));
  return { ready: word("ready"), reload: word("reload"), dismiss: word("dismiss") };
}
