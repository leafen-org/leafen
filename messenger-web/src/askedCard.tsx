// A card of the messenger's bot, or another service's, that asks for a press
// which opens something to someone says each line by what it means beside the
// server's sentence (internal/messenger/asked_cards.go): it is drawn here in
// the language the messenger reads in. A card from before says its sentences
// alone, and so does one of a meaning this screen doesn't know
// (askedWords.ts): they are drawn as they came.
import { useEffect, useState, type ReactNode } from "react";

import { askedPieces, readAskedWords, type AskedLine, type AskedWords } from "@leafen/shared-web/askedWords";
import { documentDirectionForLanguage } from "@leafen/shared-web/languages";
import { UserMention } from "./UserMention";
import { messengerLanguage } from "./words";

/** Whether a message is the server's own card, whose lines alone are said by what they mean: the messenger's bot's, or
 * another service's. Anyone else's message reads as its words, whatever more its blocks say. */
export const serversCard = (message: { user: string; bot?: string }): boolean => message.user === "USLACKBOT" || Boolean(message.bot?.startsWith("BACC"));

/** Whether a card's small line says what it means: one whose buttons gave way to who pressed which. */
export const saysAsked = (blocks: unknown): boolean => Array.isArray(blocks)
  && blocks.some((block: { type?: string; elements?: { asked?: AskedLine }[] } | null) => block?.type === "context" && Boolean(block.elements?.some((one) => one.asked)));

// The words of each language read so far.
const read = new Map<string, AskedWords>();

function useAskedWords(): AskedWords | null {
  const language = messengerLanguage();
  const [, came] = useState(0);
  useEffect(() => {
    if (read.has(language)) return undefined;
    let here = true;
    void readAskedWords(language).then((words) => {
      if (words) read.set(language, words);
      if (here && words) came((times) => times + 1);
    });
    return () => { here = false; };
  }, [language]);
  return read.get(language) ?? null;
}

/** A card's line in the screen's language, its names set apart from its words; `sentence` as it came where the screen can't say it. */
export function AskedWordsOf({ line, sentence, bold, names, me }: {
  line: AskedLine; sentence: ReactNode; bold?: ReadonlySet<string>; names: Record<string, string>; me: string;
}): ReactNode {
  const words = useAskedWords();
  const pieces = askedPieces(line, words);
  if (!pieces || !words) return sentence;
  return <span dir={documentDirectionForLanguage(words.language)} data-asked={line.means}>{pieces.map((piece, at) =>
    typeof piece === "string" ? piece
      : piece.user ? <UserMention key={at} id={piece.user} name={names[piece.user] ?? piece.user} me={me} />
        : bold?.has(piece.name) ? <strong key={at}><bdi>{piece.name}</bdi></strong> : <bdi key={at}>{piece.name}</bdi>)}</span>;
}
