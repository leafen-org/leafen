// Asking for a snippet of a box's words (SnippetCreate.tsx): ⇧⌘Enter in it,
// or its + menu's 텍스트 코드조각 — a box that sends files, written in.
import type { Conversation } from "./Frame";
import { broadcast } from "./liveBus";
import type { SentFile, ShownFile } from "./sendFiles";

/** Whether a key in a box asks for a snippet of it (⇧⌘Enter, ⇧Ctrl+Enter elsewhere). */
export const snippetKey = (event: KeyboardEvent) => event.key === "Enter" && event.shiftKey && (event.metaKey || event.ctrlKey) && !event.altKey;

/** A box's words lent to a snippet: putting them back unless it is made, where the box writes, and how it sends files there. */
export type SnippetAsk = {
  text: string;
  back: () => void;
  current?: Conversation;
  thread: boolean;
  // The thread it writes in, where it does.
  threadTs?: string;
  send: (text: string, blocks: string | undefined, files: SentFile[], shown: ShownFile[]) => Promise<string | null>;
};

/** Opens the snippet window with a box's words. */
export function openSnippet(asked: SnippetAsk) {
  broadcast({ type: "open_snippet", asked });
}
