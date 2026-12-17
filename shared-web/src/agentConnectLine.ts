// The words of a service's line that connects an AI agent (agentConnect.ts),
// in the person's language: this folder's own (locales/<language>/
// agentConnect.json), English the source every other language follows.
import { languageRead, wordsFrom } from "./sharedWords";
import en from "./locales/en/agentConnect.json";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/agentConnect.json", { eager: true }), en);

/** The line's words, in the person's language. */
export function agentConnectLine(language?: string): string {
  return wordsIn(languageRead(language))("line");
}
