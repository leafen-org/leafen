// A sentence with something drawn in it — a name in bold, a link, a button —
// is one line of words with a {value} for each, and each language sets them in
// its own order: "Everyone in {where} loses the folder {folder}" has the folder
// first in half the languages. So each place is marked as itself and what is
// drawn follows its mark. Cutting the line at one mark for all of them set a
// folder's name where its channel's belonged.
import { Fragment, type ReactNode } from "react";

/** A sentence's words with those it sets between ** drawn bold ("Someone you hid **mentioned you** in this message."). */
export function boldWords(text: string): ReactNode {
  return text.split(/(\*\*[^*]+\*\*)/).map((piece, at) => (at % 2 ? <strong key={at}>{piece.slice(2, -2)}</strong> : piece));
}

const MARK = /\u0000(\d+)\u0000/;

/**
 * A sentence with each of `places` drawn where its words have it: `say` fills
 * the line's values with what it is given. `words` draws the words between
 * them, as they are when left out.
 */
export function sentencePlaces<Place extends string>(
  places: Record<Place, ReactNode>, say: (values: Record<Place, string>) => string, words: (text: string) => ReactNode = (text) => text,
): ReactNode[] {
  const names = Object.keys(places) as Place[];
  const values = Object.fromEntries(names.map((name, at) => [name, `\u0000${at}\u0000`])) as Record<Place, string>;
  return say(values).split(MARK).map((piece, at) => {
    if (at % 2) return <Fragment key={at}>{places[names[Number(piece)]!]}</Fragment>;
    return piece && <Fragment key={at}>{words(piece)}</Fragment>;
  });
}
