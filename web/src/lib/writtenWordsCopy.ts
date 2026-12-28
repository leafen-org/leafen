import { i18next } from "@/i18n";
import { copyText } from "./copyText";
import { keptChangeWords, keptRowsWords } from "./keptChangeWords";
import { appToastStack } from "./productToast";

/** Copies words a person wrote that couldn't be saved, and says whether it could. */
export async function copyWrittenWords(text: string): Promise<boolean> {
  const copied = await copyText(text);
  appToastStack()?.notify(i18next.t(copied ? "syncStatusBadge:writtenWordsCopied" : "syncStatusBadge:writtenWordsNotCopied"), copied ? "success" : "error");
  return copied;
}

/** The action of a notice that offers such words, which stays until it is answered or closed. */
export function copyWrittenWordsAction(onClick: () => void) {
  return { label: i18next.t("syncStatusBadge:copyRefusedEdits"), autoDismissMs: null, onClick };
}

/**
 * What a person typed in a change kept on this device, by what it is: a
 * title, a row's words, a page's text, a form's. The lines it made are in the
 * page's copy here, and a property's or a view's name is no text of theirs to
 * give back. Several rows' are a table's, a row a line (keptRowsWords).
 */
export function wordsTypedIn(written: unknown): Map<string, string> {
  const words = new Map<string, () => string>();
  keptChangeWords(written, null, words);
  const typed = keptRowsWords(written) ?? [...words].filter(([key]) => !key.startsWith("property:") && !key.startsWith("view:"))
    .map(([key, word]) => [key, word()] as const);
  return new Map([...typed].filter(([, word]) => word.trim()));
}

// Refusals of one turn of the outbox come a round trip apart, each notice in the last one's place: one said the same
// way holds the words of those just before it too, till they are copied.
const REFUSALS_JOIN_MS = 15_000;
const offered = new Map<string, { words: Map<string, string>; at: number }>();

/** Says a refusal that let typed words go, and offers them to copy. */
export function sayWithWrittenWords(message: string, words: ReadonlyMap<string, string>): void {
  const before = offered.get(message);
  const joined = new Map([...(before && Date.now() - before.at < REFUSALS_JOIN_MS ? before.words : []), ...words]);
  offered.set(message, { words: joined, at: Date.now() });
  appToastStack()?.notify(message, "error", copyWrittenWordsAction(() => {
    void copyWrittenWords([...joined.values()].join("\n")).then((copied) => { if (copied) offered.delete(message); });
  }));
}
