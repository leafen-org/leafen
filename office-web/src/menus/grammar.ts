// Tools › Spelling and grammar › Show grammar suggestions, as the original's:
// the word processor's grammar underlines (its own Options' "Mark grammar
// errors as you type"). The engine keeps the setting in this browser, where
// the menu reads it: asking the engine for it would lay the document out again.
import type { Do } from "./types";

const kept = "wordcraft/config.toml";

/** Whether the engine underlines grammar: on unless its kept settings say off, as it starts. */
export function grammarShown(): boolean {
  try {
    return !/^\s*markGrammar\s*=\s*false\b/mu.test(window.localStorage.getItem(kept) ?? "");
  } catch {
    return true;
  }
}

export const showGrammar: Do = (doing) => doing.run("file.options", { markGrammar: !grammarShown() });
